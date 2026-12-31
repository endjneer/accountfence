package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
	"unicode"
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
}

type Registry struct {
	Profiles []Profile `json:"profiles"`
	Language string    `json:"language,omitempty"` // "" follows the system, "it", "en"
	Theme    string    `json:"theme,omitempty"`    // window theme: "" follows the system, "light", "dark"
}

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
		r.Profiles = append(r.Profiles, Profile{p.ID, p.Nome, p.Email, p.Colore, p.Cartelle, p.Predefinito, p.GitHub})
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
	b, err := os.ReadFile(a.registryPath())
	if errors.Is(err, os.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	var old oldRegistry
	if err := json.Unmarshal(b, &r); err != nil {
		return r, errf("%s cannot be read: %w", a.registryPath(), err)
	}
	if r.Profiles == nil && json.Unmarshal(b, &old) == nil && (old.Profili != nil || old.Lingua != "" || old.Aspetto != "") {
		r = old.convert()
	}
	return r, nil
}

func (a Environment) save(r Registry) error { return writeJSON(a.registryPath(), r) }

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
	return os.Rename(tmp.Name(), path)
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
	if p.Default {
		return filepath.Join(a.Home, ".claude.json")
	}
	return filepath.Join(a.Data, p.ID, ".claude.json")
}

func (a Environment) signedInEmail(p Profile) string {
	var d struct {
		OauthAccount struct {
			EmailAddress string `json:"emailAddress"`
		} `json:"oauthAccount"`
	}
	b, err := os.ReadFile(a.accountFile(p))
	if err != nil || json.Unmarshal(b, &d) != nil {
		return ""
	}
	return d.OauthAccount.EmailAddress
}

var (
	reEmail   = regexp.MustCompile(`^[^\s@"'<>]+@[^\s@"'<>]+\.[^\s@"'<>]+$`)
	reColor   = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	reNonSlug = regexp.MustCompile(`[^a-z0-9]+`)
)

func (a Environment) newID(r Registry, name string) string {
	base := strings.Trim(reNonSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if base == "" {
		base = "profilo"
	}
	id := base
	for n := 2; ; n++ {
		_, err := r.find(id)
		// The folder of a removed profile stays on disk: it must not be reused for another account.
		_, errDir := os.Stat(filepath.Join(a.Data, id))
		if err != nil && errDir != nil {
			return id
		}
		id = fmt.Sprintf("%s-%d", base, n)
	}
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
	p = strings.TrimSpace(p)
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		p = filepath.Join(a.Home, p[1:])
	}
	if !filepath.IsAbs(p) {
		return "", errf("%q: a full path is needed", p)
	}
	return filepath.Clean(p), nil
}

// checkFolder resolves the folder (creating it if missing) and rejects those that would make the
// separation ambiguous.
func (a Environment) checkFolder(r Registry, id, folder string) (string, error) {
	c, err := a.expand(folder)
	if err != nil {
		return "", err
	}
	if err := a.folderFree(r, id, c); err != nil {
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
	return actual, a.folderFree(r, id, actual)
}

func (a Environment) folderFree(r Registry, id, c string) error {
	if inside(a.Home, c) {
		return errf("%s is too broad: choose a folder with projects", c)
	}
	for _, x := range []string{a.Conf, filepath.Dir(a.Data), filepath.Join(a.Home, ".claude"), filepath.Join(a.Home, ".local"), filepath.Join(a.Home, "Library")} {
		if overlap(c, x) {
			return errf("%s is reserved", c)
		}
	}
	for _, p := range r.Profiles {
		if p.ID == id {
			continue
		}
		for _, x := range p.Folders {
			if overlap(c, x) {
				return errf("%s overlaps with %s, which belongs to %s", c, x, p.Name)
			}
		}
	}
	return nil
}

// setProfile creates (empty id) or changes a profile and returns it.
func (a Environment) setProfile(p Profile) (Profile, error) {
	err := a.update(func(r *Registry) (err error) {
		p, err = a.apply(r, p)
		return err
	})
	return p, err
}

// apply makes the change of setProfile to r, without saving.
func (a Environment) apply(r *Registry, p Profile) (Profile, error) {
	var err error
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
		p.ID, p.Default = r.Profiles[pos].ID, r.Profiles[pos].Default
	} else {
		p.ID = a.newID(*r, p.Name)
	}
	for i, x := range r.Profiles {
		if i == pos {
			continue
		}
		if strings.EqualFold(x.Name, p.Name) || strings.EqualFold(x.ID, p.Name) {
			return p, errf("there is already a profile %q", x.Name)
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
		v, err := a.checkFolder(*r, p.ID, c)
		if err != nil {
			return p, err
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

// setProfiles creates the profiles of the setup guide: all or none. On error it tells which
// profile must be fixed.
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
					if !x.Default {
						_ = os.Remove(a.configDir(x)) // succeeds only if it is still empty
					}
				}
				index = i
				return err // the registry is not saved
			}
			created = append(created, p)
		}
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
		// Even if no profile uses it, ~/.claude still belongs to another account.
		for _, x := range []string{filepath.Join(a.Home, ".claude"), filepath.Join(a.Home, ".claude.json")} {
			v = append(v, x)
			// Those who keep the configuration among their dotfiles have a link here: the real file
			// must be hidden too, or it would stay readable from its own path.
			if resolved, err := filepath.EvalSymlinks(x); err == nil && normalize(resolved) != normalize(x) {
				v = append(v, resolved)
			}
		}
	}
	return v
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
	for i, p := range r.Profiles {
		for _, c := range p.Folders {
			if inside(dir, c) {
				return &r.Profiles[i]
			}
		}
	}
	return nil
}
