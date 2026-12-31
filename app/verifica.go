package main

import (
	"fmt"
	"os"
	"runtime"
	"strings"
)

// verifica prova la separazione profilo per profilo, entrando davvero nella sandbox.
func (a Ambiente) verifica() (int, error) {
	r, err := a.carica()
	if err != nil {
		return 1, err
	}
	if len(r.Profili) == 0 {
		return 1, errf("non c'è ancora nessun profilo")
	}
	if err := provaSandbox(); err != nil {
		return 1, err
	}
	ko := 0
	esito := func(ok bool, bene, male string) {
		if ok {
			fmt.Println("  ✓", bene)
		} else {
			fmt.Println("  ✗", male)
			ko++
		}
	}
	for _, p := range r.Profili {
		fmt.Println(p.Nome)
		e := a.emailVera(r, p)
		esito(strings.EqualFold(e, p.Email), tr("account: %s", p.Email), messaggioAccount(p, e))
		// Un registro modificato a mano può avere un profilo senza cartelle.
		if runtime.GOOS == "windows" || len(p.Cartelle) == 0 {
			continue
		}
		legge := func(f string) bool {
			c, err := a.comando(r, p, []string{"ls", "-A", f})
			if err != nil {
				return false
			}
			out, err := c.Output()
			return err == nil && len(out) > 0
		}
		c, err := a.comando(r, p, []string{"test", "-w", p.Cartelle[0]})
		esito(err == nil && c.Run() == nil, tr("lavora in %s", p.Cartelle[0]), tr("non riesce a scrivere in %s", p.Cartelle[0]))
		for _, v := range append(a.vietati(r, p), a.configAltrui(p)...) {
			i, err := os.Stat(v)
			if err != nil {
				continue
			}
			if !i.IsDir() {
				c, err := a.comando(r, p, []string{"cat", v})
				if err == nil {
					out, _ := c.Output()
					esito(len(out) == 0, tr("non vede %s", v), tr("PUÒ LEGGERE %s", v))
				}
				continue
			}
			esito(!legge(v), tr("non vede %s", v), tr("PUÒ LEGGERE %s", v))
		}
	}
	if runtime.GOOS == "windows" {
		fmt.Println(tr("\nSu Windows la separazione dei file si basa su regole e controlli, non su una sandbox: vedi il README."))
	}
	if ko > 0 {
		return 1, errf("%d problemi", ko)
	}
	fmt.Println(tr("\nTutto a posto."))
	return 0, nil
}
