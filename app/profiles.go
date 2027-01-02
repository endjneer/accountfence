package main

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// Profile is a Claude account with its configuration and its work folders.
type Profile struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Email   string   `json:"email"`
	Color   string   `json:"color"`
	Folders []string `json:"folders"`
	// Default: uses ~/.claude, which is the account that was already there before the app.
	Default bool `json:"default,omitempty"`
	// GitHub: gh login separate from that of the other profiles.
	GitHub bool `json:"github,omitempty"`
	// Org: the organization of the login. The same email can have a plan of its own and one of a company.
	Org string `json:"org,omitempty"`

	created []string // the folders apply had to create, as they were typed
}

type Registry struct {
	Format   int       `json:"format,omitempty"`
	Profiles []Profile `json:"profiles"`
	Language string    `json:"language,omitempty"` // "" follows the system, "it", "en"
	Theme    string    `json:"theme,omitempty"`    // window theme: "" follows the system, "light", "dark"
}

// registryFormat goes up when a version adds to the registry something the previous ones would lose.
const registryFormat = 1

// oldRegistry is the registry as written up to version 0.6: same content, Italian names. It is
// read once and saved in the current form at the next change.
type oldRegistry struct {
	Profili []struct {
		ID          string   `json:"id"`
		Nome        string   `json:"nome"`
		Email       string   `json:"email"`
		Colore      string   `json:"colore"`
		Cartelle    []string `json:"cartelle"`
		Predefinito bool     `json:"predefinito"`
		GitHub      bool     `json:"github"`
	} `json:"profili"`
	Lingua  string `json:"lingua"`
	Aspetto string `json:"aspetto"`
}

func (o oldRegistry) convert() Registry {
	r := Registry{Language: o.Lingua, Theme: map[string]string{"chiaro": "light", "scuro": "dark"}[o.Aspetto]}
	for _, p := range o.Profili {
		r.Profiles = append(r.Profiles, Profile{p.ID, p.Nome, p.Email, p.Colore, p.Cartelle, p.Predefinito, p.GitHub, "", nil})
	}
	return r
}

// Environment gathers the base paths, so the tests can use fake ones.
type Environment struct {
	Home string // the user's home
	Conf string // registry and generated settings: read-only for Claude
	Data string // one Claude configuration folder per profile
}

func newEnvironment() (Environment, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Environment{}, err
	}
	if h, err := filepath.EvalSymlinks(home); err == nil {
		home = realName(h)
	}
	if withSudo(home) {
		return Environment{}, errf("use AccountFence without sudo: its files would become root's, and nothing would work any more")
	}
	if runtime.GOOS == "windows" {
		base := os.Getenv("LOCALAPPDATA")
		if base == "" {
			base = filepath.Join(home, "AppData", "Local")
		}
		base = filepath.Join(base, "AccountFence")
		return Environment{home, filepath.Join(base, "conf"), filepath.Join(base, "profili")}, nil
	}
	return Environment{home,
		filepath.Join(home, ".config", "accountfence"),
		filepath.Join(home, ".local", "share", "accountfence", "profili")}, nil
}

func (a Environment) registryPath() string { return filepath.Join(a.Conf, "profili.json") }

func (a Environment) load() (Registry, error) {
	var r Registry
	b, err := readFile(a.registryPath())
	if errors.Is(err, os.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	damaged := func(err error) error {
		if exists(a.registryCopy()) {
			return errf("%s cannot be read: %w. To have your accounts back, copy %s over it", a.registryPath(), err, a.registryCopy())
		}
		return errf("%s cannot be read: %w", a.registryPath(), err)
	}
	var old oldRegistry
	if err := json.Unmarshal(b, &r); err != nil {
		return r, damaged(err)
	}
	if r.Format > registryFormat {
		return r, errf("the list of accounts was written by a newer AccountFence: update this one")
	}
	if r.Profiles == nil && json.Unmarshal(b, &old) == nil && (old.Profili != nil || old.Lingua != "" || old.Aspetto != "") {
		r = old.convert()
	}
	for i := range r.Profiles {
		// Whoever edits the file by hand can leave these out, and the window counts on them.
		p := &r.Profiles[i]
		if !reID.MatchString(p.ID) { // it is the name of a folder: empty, it would be the one of all accounts
			return Registry{}, damaged(errf("%q is not a valid id", p.ID))
		}
		if p.Name == "" {
			p.Name = p.ID
		}
		if p.Folders == nil {
			p.Folders = []string{}
		}
		// Asked all together, several disks that do not respond cost a single wait.
		for _, c := range p.Folders {
			go responds(c)
		}
	}
	return r, nil
}

// registryCopy is for whoever finds the registry damaged: see load.
func (a Environment) registryCopy() string { return a.registryPath() + ".bak" }

func (a Environment) save(r Registry) error {
	r.Format = registryFormat
	if err := writeJSON(a.registryPath(), r); err != nil {
		return err
	}
	return writeJSON(a.registryCopy(), r)
}

// update reads the registry, lets f change it and saves it, without another AccountFence changing
// it in the meantime: the window and the command line can be open together. If f returns an error
// nothing is saved. Those who only read do not wait: the file is always replaced whole.
func (a Environment) update(f func(*Registry) error) error {
	if err := os.MkdirAll(a.Conf, 0o700); err != nil {
		return err
	}
	// The lock is on a separate file, because the registry file is replaced at every change. The
	// system releases it when the file is closed, even if the program is interrupted.
	lock, err := os.OpenFile(filepath.Join(a.Conf, "profili.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()
	for start := time.Now(); !lockFile(lock); time.Sleep(20 * time.Millisecond) {
		if time.Since(start) > lockTimeout {
			return errf("another AccountFence is changing the profiles: try again in a moment")
		}
	}
	r, err := a.load()
	if err != nil {
		return err
	}
	if err := f(&r); err != nil {
		return err
	}
	return a.save(r)
}

// lockTimeout: a change takes a few milliseconds, even when it creates folders.
var lockTimeout = 10 * time.Second

func writeJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(path, append(b, '\n'), 0o600)
}

// writeAtomic replaces the file in one go: an interruption does not leave it half written. A file
// that already exists keeps its permissions.
func writeAtomic(path string, b []byte, perm os.FileMode) error {
	if info, err := os.Stat(path); err == nil {
		perm = info.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // after the Rename it is gone: the error is expected
	_, err = tmp.Write(b)
	if err == nil {
		err = tmp.Chmod(perm)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return patiently(func() error { return os.Rename(tmp.Name(), path) })
}

// patiently tries again for a while. On Windows a file cannot be replaced while another program has it
// open, nor read while it is being replaced: the hooks and the antivirus read all the time.
func patiently(f func() error) error {
	for start := time.Now(); ; time.Sleep(10 * time.Millisecond) {
		if err := f(); err == nil || runtime.GOOS != "windows" || errors.Is(err, os.ErrNotExist) || time.Since(start) > 2*time.Second {
			return err
		}
	}
}

// readFile reads a text. Some Windows programs leave a mark at its start or write it in UTF-16: Claude
// reads those files too.
func readFile(path string) (b []byte, err error) {
	err = patiently(func() error { b, err = os.ReadFile(path); return err })
	b = bytes.TrimPrefix(b, []byte("\ufeff"))
	if t, wide := bytes.CutPrefix(b, []byte("\xff\xfe")); wide {
		units := make([]uint16, len(t)/2)
		for i := range units {
			units[i] = binary.LittleEndian.Uint16(t[2*i:])
		}
		b = []byte(string(utf16.Decode(units)))
	}
	return b, err
}

func (r Registry) find(id string) (int, error) {
	for i, p := range r.Profiles {
		if p.ID == id || strings.EqualFold(p.Name, id) {
			return i, nil
		}
	}
	return -1, errf("there is no profile %q", id)
}

// reorder puts the profiles in the given order. The list must hold each of them once: one added or
// removed in the meantime by another window must not be lost.
func (a Environment) reorder(ids []string) error {
	return a.update(func(r *Registry) error {
		sorted := make([]Profile, 0, len(r.Profiles))
		seen := map[string]bool{}
		for _, id := range ids {
			for _, p := range r.Profiles {
				if p.ID == id && !seen[id] {
					seen[id] = true
					sorted = append(sorted, p)
				}
			}
		}
		if len(sorted) != len(r.Profiles) || len(ids) != len(r.Profiles) {
			return errf("the accounts have changed in the meantime: try again")
		}
		r.Profiles = sorted
		return nil
	})
}

func (a Environment) configDir(p Profile) string {
	if p.Default {
		return filepath.Join(a.Home, ".claude")
	}
	return filepath.Join(a.Data, p.ID)
}

// accountFile is the file where Claude writes the email of the signed-in account.
func (a Environment) accountFile(p Profile) string {
	// The name used by old versions: where it is still there, Claude uses that file.
	if f := filepath.Join(a.configDir(p), ".config.json"); exists(f) {
		return f
	}
	if p.Default {
		return filepath.Join(a.Home, ".claude.json")
	}
	return filepath.Join(a.Data, p.ID, ".claude.json")
}

// login is what Claude writes about the signed-in account: nothing before the login, nor right after it.
type login struct{ EmailAddress, OrganizationUuid, OrganizationName string }

func (a Environment) signedIn(p Profile) login {
	var d struct{ OauthAccount login }
	b, _ := readFile(a.accountFile(p))
	_ = json.Unmarshal(b, &d)
	return d.OauthAccount
}

func (a Environment) signedInEmail(p Profile) string { return a.signedIn(p).EmailAddress }

// signedInAs is the email of the login or, if that is right and the organization is not, the name of the latter.
func (a Environment) signedInAs(p Profile) string {
	v := a.signedIn(p)
	return cmp.Or(p.otherOrg(v), v.EmailAddress)
}

func (p Profile) otherOrg(v login) string {
	if !strings.EqualFold(v.EmailAddress, p.Email) || p.Org == "" || v.OrganizationUuid == "" || v.OrganizationUuid == p.Org {
		return ""
	}
	return cmp.Or(v.OrganizationName, v.OrganizationUuid)
}

// keepOrg remembers the organization of the login. If it is not known yet, it is the next session that does.
func (a Environment) keepOrg(p Profile) error {
	return a.update(func(r *Registry) error {
		i, err := r.find(p.ID)
		if err != nil {
			return err
		}
		r.Profiles[i].Org = ""
		if v := a.signedIn(p); strings.EqualFold(v.EmailAddress, p.Email) {
			r.Profiles[i].Org = v.OrganizationUuid
		}
		return nil
	})
}

var (
	reEmail   = regexp.MustCompile(`^[^\s@"'<>]+@[^\s@"'<>]+\.[^\s@"'<>]+$`)
	reColor   = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	reNonSlug = regexp.MustCompile(`[^a-z0-9]+`)
	reID      = regexp.MustCompile(`^[a-z0-9-]+$`)
)

func (a Environment) newID(r Registry, p Profile) string {
	// The folder of a removed profile stays on disk: it goes back to the same account, and to no other. Whoever
	// removed and added it with the first versions has several: the last one used counts.
	entries, _ := os.ReadDir(a.Data)
	var id string
	var last time.Time
	for _, e := range entries {
		x := Profile{ID: e.Name()}
		if _, err := r.find(x.ID); err == nil || p.Default || !reID.MatchString(x.ID) || !strings.EqualFold(cmp.Or(a.folderOwner(x), a.signedInEmail(x)), p.Email) {
			continue
		}
		if i, err := e.Info(); err == nil && i.ModTime().After(last) {
			id, last = x.ID, i.ModTime()
		}
	}
	if id != "" {
		return id
	}
	base := strings.Trim(reNonSlug.ReplaceAllString(strings.ToLower(p.Name), "-"), "-")
	if base == "" {
		base = "profilo"
	}
	id = base
	for n := 2; ; n++ {
		_, err := r.find(id)
		_, errDir := os.Stat(filepath.Join(a.Data, id))
		if err != nil && errDir != nil {
			return id
		}
		id = fmt.Sprintf("%s-%d", base, n)
	}
}

// ownerFile holds, in the folder of a removed profile, the email of its account. The login in there does not
// tell: after a mistake it is the one of another account, which would find the conversations of this one.
func (a Environment) ownerFile(p Profile) string {
	return filepath.Join(a.configDir(p), "accountfence-owner")
}

func (a Environment) folderOwner(p Profile) string {
	b, _ := os.ReadFile(a.ownerFile(p)) // the first versions did not write it
	return string(b)
}

// normalize makes two paths comparable: on Windows and Mac capitals do not matter.
func normalize(p string) string {
	p = filepath.Clean(p)
	if runtime.GOOS != "linux" {
		p = strings.ToLower(filepath.ToSlash(p))
	}
	return p
}

// inside tells whether child is the same as parent or lies within it.
func inside(child, parent string) bool {
	f, p := normalize(child), normalize(parent)
	return f == p || strings.HasPrefix(f, strings.TrimSuffix(p, "/")+"/")
}

func overlap(a, b string) bool { return inside(a, b) || inside(b, a) }

func (a Environment) expand(p string) (string, error) {
	full := func(p string) string {
		if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
			return filepath.Join(a.Home, p[1:])
		}
		return p
	}
	// A space at the end is an oversight, unless the folder is really called that way. Windows ignores it.
	if v := full(p); runtime.GOOS == "windows" || responds(v) && !exists(v) {
		p = strings.TrimSpace(p)
	}
	p = full(p)
	if !filepath.IsAbs(p) {
		return "", errf("%q: a full path is needed", p)
	}
	return filepath.Clean(p), nil
}

// checkFolder resolves the folder (creating it if missing) and rejects those that would make the
// separation ambiguous.
func (a Environment) checkFolder(r Registry, p Profile, folder string) (string, error) {
	c, err := a.expand(folder)
	if err != nil {
		return "", err
	}
	if err := a.folderFree(r, p, c); err != nil {
		return "", err
	}
	if err := os.MkdirAll(c, 0o755); err != nil {
		return "", err
	}
	actual, err := filepath.EvalSymlinks(c)
	if err != nil {
		return "", err
	}
	actual = realName(actual)
	// The names given by old systems can be in an encoding of their own: the list of accounts would lose it.
	if !utf8.ValidString(actual) {
		return "", errf("%q has characters that cannot be saved in its name: rename it", actual)
	}
	return actual, a.folderFree(r, p, actual)
}

func (a Environment) folderFree(r Registry, p Profile, c string) error {
	if inside(a.Home, c) {
		return errf("%s is too broad: choose a folder with projects", c)
	}
	if runtime.GOOS == "windows" && strings.HasPrefix(c, `\\`) {
		// Claude Code's rules only know drive letters. The folders of WSL look like this too.
		return errf("%s is on a network share: give the share a drive letter in Windows and choose the folder from there. For a folder of WSL, install AccountFence in WSL", c)
	}
	// Hidden from the other accounts, these would keep their Claude from starting.
	for _, x := range systemFolders {
		if n := normalize(c); runtime.GOOS != "windows" && (n == x || n == "/private"+x) {
			return errf("%s is too broad: choose a folder with projects", c)
		}
	}
	claude := []string{filepath.Join(a.Home, ".claude"), filepath.Join(a.Home, ".claude.json")}
	reserved := append(withReal(a.Conf, filepath.Dir(a.Data), filepath.Join(a.Home, ".local")), claude...)
	// On Mac the folders of iCloud, OneDrive and the like are in here, and they do hold projects.
	if l := filepath.Join(a.Home, "Library"); !inside(c, filepath.Join(l, "CloudStorage")) && !inside(c, filepath.Join(l, "Mobile Documents")) {
		reserved = append(reserved, withReal(l)...)
	}
	if !p.Default {
		// Whoever keeps ~/.claude among their dotfiles has a link: those can only go to its account,
		// or it could no longer read its own configuration.
		reserved = append(reserved, withReal(claude...)...)
	}
	for _, x := range reserved {
		if overlap(c, x) {
			return errf("%s is reserved", c)
		}
	}
	for _, y := range r.Profiles {
		if y.ID == p.ID {
			continue
		}
		for _, x := range withReal(y.Folders...) {
			if overlap(c, x) {
				return errf("%s overlaps with %s, which belongs to %s", c, x, y.Name)
			}
		}
	}
	return nil
}

var systemFolders = []string{"/bin", "/boot", "/dev", "/etc", "/lib", "/lib64", "/mnt", "/opt", "/proc", "/run", "/sbin", "/sys", "/tmp", "/usr", "/var",
	"/applications", "/library", "/system", "/volumes"}

// setProfile creates (empty id) or changes a profile and returns it.
func (a Environment) setProfile(p Profile) (Profile, error) {
	err := a.update(func(r *Registry) (err error) {
		p, err = a.apply(r, p)
		return err
	})
	return p, err
}

// undo takes away the folders created for a profile that is not saved: at the next try the user must be told
// again that they were not there. Only those: what was there stays, and so does a folder with something in it.
func (a Environment) undo(p Profile) {
	for i := len(p.created) - 1; i >= 0; i-- {
		if v, err := a.expand(p.created[i]); err == nil {
			if info, err := os.Lstat(v); err == nil && info.IsDir() { // a link that led nowhere is the user's
				_ = os.Remove(v)
			}
		}
	}
}

// apply makes the change of setProfile to r, without saving.
func (a Environment) apply(r *Registry, p Profile) (_ Profile, err error) {
	defer func() {
		if err != nil {
			a.undo(p)
		}
	}()
	p.Name, p.Email = strings.TrimSpace(p.Name), strings.TrimSpace(p.Email)
	// Name and email end up in the terminal (status line, messages): no control characters.
	if p.Name == "" || utf8.RuneCountInString(p.Name) > 40 || strings.ContainsFunc(p.Name, unicode.IsControl) {
		return p, errf("a name is needed, 40 characters at most")
	}
	if !reEmail.MatchString(p.Email) || strings.ContainsFunc(p.Email, unicode.IsControl) {
		return p, errf("the account's email is not valid")
	}
	if !reColor.MatchString(p.Color) {
		p.Color = "#3b82f6"
	}
	pos := -1
	if p.ID != "" {
		if pos, err = r.find(p.ID); err != nil {
			return p, err
		}
		// Changing the configuration folder would detach the history.
		old := r.Profiles[pos]
		if p.ID, p.Default, p.Org = old.ID, old.Default, ""; strings.EqualFold(p.Email, old.Email) {
			p.Org = old.Org
		}
	} else {
		p.ID = a.newID(*r, p)
	}
	for i, x := range r.Profiles {
		if i == pos {
			continue
		}
		if strings.EqualFold(x.Name, p.Name) {
			return p, errf("there is already a profile %q", x.Name)
		}
		// On the command line a profile also answers to its ID, which stays the first nickname it had.
		if strings.EqualFold(x.ID, p.Name) {
			return p, errf("%q was the first nickname of %s and still leads to it: choose another one", p.Name, x.Name)
		}
		// A repeated email is almost always an oversight: two profiles, same account.
		if strings.EqualFold(x.Email, p.Email) {
			return p, errf("%s is already the email of %s", x.Email, x.Name)
		}
		if p.Default && x.Default {
			return p, errf("the account already in ~/.claude belongs to the profile %q", x.Name)
		}
	}
	var folders []string
	for _, c := range p.Folders {
		if strings.TrimSpace(c) == "" {
			continue
		}
		// One it already has stays as it is: its disk may not be connected now, or not answer.
		has := func(v string) bool { return pos >= 0 && slices.Contains(r.Profiles[pos].Folders, v) }
		v := c
		if !has(v) {
			if v, err = a.expand(c); err != nil {
				return p, err
			}
		}
		if !has(v) {
			if !responds(v) { // nobody could change an account while we wait for it
				return p, errf("%s does not answer: maybe its disk is not connected", v)
			}
			if !exists(v) {
				p.created = append(p.created, strings.TrimSpace(c))
			}
			if v, err = a.checkFolder(*r, p, v); err != nil {
				return p, err
			}
		}
		duplicate := false
		for _, x := range folders {
			duplicate = duplicate || normalize(x) == normalize(v)
		}
		if !duplicate {
			folders = append(folders, v)
		}
	}
	if len(folders) == 0 {
		return p, errf("at least one project folder is needed")
	}
	p.Folders = folders
	if err := os.MkdirAll(a.configDir(p), 0o700); err != nil {
		return p, err
	}
	if pos >= 0 {
		r.Profiles[pos] = p
	} else {
		r.Profiles = append(r.Profiles, p)
	}
	return p, nil
}

// setProfiles creates the profiles of the setup guide, all or none, and completes newProfiles with
// what was decided for them. On error it tells which profile must be fixed.
func (a Environment) setProfiles(newProfiles []Profile) (int, error) {
	if len(newProfiles) == 0 {
		return 0, errf("at least one account is needed")
	}
	index := 0
	err := a.update(func(r *Registry) error {
		var created []Profile
		for i, p := range newProfiles {
			p.ID = ""
			p, err := a.apply(r, p)
			if err != nil {
				for _, x := range created {
					a.undo(x)
					if !x.Default {
						_ = os.Remove(a.configDir(x)) // succeeds only if it is still empty
					}
				}
				index = i
				return err // the registry is not saved
			}
			created = append(created, p)
		}
		copy(newProfiles, created)
		return nil
	})
	return index, err
}

// remove deletes the profile from the list. History, login and projects stay on disk.
func (a Environment) remove(id string) error {
	return a.update(func(r *Registry) error {
		i, err := r.find(id)
		if err != nil {
			return err
		}
		if p := r.Profiles[i]; !p.Default {
			a.unlinkHistory(a.configDir(p))
			_ = os.WriteFile(a.ownerFile(p), []byte(p.Email), 0o600) // without it the login tells whose it is
		}
		r.Profiles = append(r.Profiles[:i], r.Profiles[i+1:]...)
		return nil
	})
}

// forbidden lists what the profile must not see: folders and configuration of the other accounts.
// The Data folder is handled separately (see bwrapArgs), because it also holds its own.
func (a Environment) forbidden(r Registry, p Profile) []string {
	var v []string
	for _, x := range r.Profiles {
		if x.ID != p.ID {
			v = append(v, x.Folders...)
		}
	}
	if !p.Default {
		// Even if no profile uses it, ~/.claude still belongs to another account. Last comes where Claude
		// keeps a sign-in to the Console without an API key.
		v = append(v, filepath.Join(a.Home, ".claude"), filepath.Join(a.Home, ".claude.json"), a.consoleDir())
	}
	return v
}

func (a Environment) consoleDir() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(cmp.Or(os.Getenv("APPDATA"), filepath.Join(a.Home, "AppData", "Roaming")), "Anthropic")
	}
	return filepath.Join(cmp.Or(os.Getenv("XDG_CONFIG_HOME"), filepath.Join(a.Home, ".config")), "anthropic")
}

// serverLogs is where Claude keeps what the MCP servers print, for all accounts together.
func (a Environment) serverLogs() string {
	d, err := os.UserCacheDir()
	if err != nil {
		d = filepath.Join(a.Home, ".cache")
	}
	return filepath.Join(d, "claude-cli-nodejs")
}

// tempDir is where Claude keeps the output of the commands and the pasted images. By default all
// accounts share one folder in /tmp; "" leaves it at that.
func (a Environment) tempDir(p Profile) string {
	d := filepath.Join(a.configDir(p), "tmp")
	// One chosen by the user stays; one of ours comes from the session of another account, if this one
	// was opened from there. Claude may also put a socket in it, whose path cannot be long.
	chosen := os.Getenv(tempVar)
	if p.Default || runtime.GOOS == "windows" || chosen != "" && !inside(chosen, a.Data) || len(d) > 80 {
		return ""
	}
	return d
}

const tempVar = "CLAUDE_CODE_TMPDIR"

// hidden is the complete list for those who write the rules of the sandbox: it adds the
// configurations of the other profiles and what the account of ~/.claude leaves elsewhere. Those who
// keep these things, or their projects, somewhere else have a link here: the real path is listed too,
// or everything would stay readable from there.
func (a Environment) hidden(r Registry, p Profile) []string {
	all := append(a.forbidden(r, p), a.otherConfigs(p)...)
	if !p.Default {
		all = append(all, a.serverLogs()) // they can hold anything
		// Older versions of Claude left copies of the file next to it, and a save cut short leaves its own. Only
		// if it is not of now: the sandbox would create again the ones used for a moment.
		entries, _ := os.ReadDir(a.Home)
		for _, e := range entries {
			n := e.Name()
			left := strings.HasPrefix(n, ".claude.json.backup") || strings.HasPrefix(n, ".claude.json.corrupted")
			if i, err := e.Info(); strings.HasPrefix(n, ".claude.json.tmp.") && err == nil {
				left = time.Since(i.ModTime()) > time.Minute
			}
			if left {
				all = append(all, filepath.Join(a.Home, n))
			}
		}
	}
	// A link there is the work of another user of the computer: it could lead to the folders of this account.
	if d := fmt.Sprintf("/tmp/claude-%d", os.Getuid()); a.tempDir(p) != "" {
		if i, err := os.Lstat(d); err != nil || i.Mode()&os.ModeSymlink == 0 {
			all = append(all, d)
		}
	}
	// What the user gave to another account with --settings can hold its keys.
	files, _ := os.ReadDir(a.Conf)
	for _, f := range files {
		if m := reOldSettings.FindStringSubmatch(f.Name()); m != nil && m[1] != p.ID {
			all = append(all, filepath.Join(a.Conf, f.Name()))
		}
	}
	all = withReal(all...)
	return append(all, otherViews(all)...)
}

// otherConfigs lists the configurations of the other profiles, including those removed from the
// list.
func (a Environment) otherConfigs(p Profile) []string {
	var v []string
	entries, _ := os.ReadDir(a.Data)
	for _, e := range entries {
		if p.Default || e.Name() != p.ID {
			v = append(v, filepath.Join(a.Data, e.Name()))
		}
	}
	return v
}

// owner returns the profile a folder belongs to, if any.
func (r Registry) owner(dir string) *Profile {
	actual := realPath(dir)
	for i, p := range r.Profiles {
		for _, c := range p.Folders {
			// The folder may have been moved elsewhere and replaced with a link. On Mac the same name can
			// also be written in two ways, when it has accents.
			if inside(dir, c) || inside(actual, realPath(c)) {
				return &r.Profiles[i]
			}
		}
	}
	return nil
}

// missing lists the folders that are not where they were. Whoever moved one of them must choose it
// again: under the new name it is not hidden from the other accounts.
func (p Profile) missing() []string {
	v := []string{}
	for _, c := range p.Folders {
		if !responds(c) {
			continue
		}
		if _, err := os.Stat(c); errors.Is(err, os.ErrNotExist) {
			v = append(v, c)
		}
	}
	return v
}
