package main

import (
	"fmt"
	"os"
	"runtime"
	"strings"
)

// check tests the separation profile by profile, by actually entering the sandbox.
func (a Environment) check() (int, error) {
	r, err := a.load()
	if err != nil {
		return 1, err
	}
	if len(r.Profiles) == 0 {
		return 1, errf("there are no profiles yet")
	}
	if err := checkSandbox(); err != nil {
		return 1, err
	}
	failures := 0
	report := func(ok bool, good, bad string) {
		if ok {
			fmt.Println("  ✓", good)
		} else {
			fmt.Println("  ✗", bad)
			failures++
		}
	}
	for _, p := range r.Profiles {
		fmt.Println(p.Name)
		e := a.actualEmail(r, p)
		report(strings.EqualFold(e, p.Email), tr("account: %s", p.Email), accountMessage(p, e))
		// A registry edited by hand can have a profile without folders.
		if runtime.GOOS == "windows" || len(p.Folders) == 0 {
			continue
		}
		reads := func(f string) bool {
			c, err := a.command(r, p, []string{"ls", "-A", f})
			if err != nil {
				return false
			}
			out, err := c.Output()
			return err == nil && len(out) > 0
		}
		c, err := a.command(r, p, []string{"test", "-w", p.Folders[0]})
		report(err == nil && c.Run() == nil, tr("works in %s", p.Folders[0]), tr("cannot write in %s", p.Folders[0]))
		for _, v := range append(a.forbidden(r, p), a.otherConfigs(p)...) {
			i, err := os.Stat(v)
			if err != nil {
				continue
			}
			if !i.IsDir() {
				c, err := a.command(r, p, []string{"cat", v})
				if err == nil {
					out, _ := c.Output()
					report(len(out) == 0, tr("cannot see %s", v), tr("CAN READ %s", v))
				}
				continue
			}
			report(!reads(v), tr("cannot see %s", v), tr("CAN READ %s", v))
		}
	}
	if runtime.GOOS == "windows" {
		fmt.Println(tr("\nOn Windows files are kept apart by rules and checks, not by a sandbox: see the README."))
	}
	if failures > 0 {
		return 1, errf("problems found: %d", failures)
	}
	fmt.Println(tr("\nAll good."))
	return 0, nil
}
