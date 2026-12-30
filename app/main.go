// AccountFence: più account Claude Code sullo stesso computer, indipendenti fra loro.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"runtime"
	"strings"
)

var versione = "sviluppo"

const aiuto = `AccountFence %s: più account Claude Code sullo stesso computer.

  accountfence                           apre la finestra
  accountfence elenco                    profili, account e cartelle
  accountfence aggiungi --nome N --email E --cartella C [--cartella C2]
                          [--colore #rrggbb] [--github] [--presente]
  accountfence login PROFILO             collega l'account del profilo
  accountfence apri PROFILO [argomenti]  avvia Claude nella cartella attuale
  accountfence togli PROFILO             toglie il profilo dall'elenco, senza cancellare i dati
  accountfence vscode collega|scollega   fa passare dai profili anche l'estensione di VS Code
  accountfence verifica                  controlla che gli account siano separati

  --presente  usa l'account già collegato in ~/.claude, con la sua cronologia
  --github    login di gh separato per questo profilo
`

type elenco []string

func (e *elenco) String() string     { return strings.Join(*e, ",") }
func (e *elenco) Set(s string) error { *e = append(*e, s); return nil }

func main() {
	args := os.Args[1:]
	if avviatoDaVSCode(os.Args[0]) {
		a, err := nuovoAmbiente()
		n := 1
		if err == nil {
			n, err = a.daVSCode(args)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "AccountFence:", err)
		}
		os.Exit(n)
	}
	pausa := len(args) > 1 && args[0] == "--pausa"
	if pausa {
		args = args[1:]
	}
	n, err := principale(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, "⛔", err)
	}
	// Una finestra aperta dall'app si chiuderebbe prima di poter leggere il messaggio.
	if pausa && (err != nil || n != 0 || args[0] == "login") {
		fmt.Print("\nPremi Invio per chiudere.")
		bufio.NewReader(os.Stdin).ReadString('\n')
	}
	os.Exit(n)
}

func principale(args []string) (int, error) {
	a, err := nuovoAmbiente()
	if err != nil {
		return 1, err
	}
	cmd := ""
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	serve := func() (string, error) {
		if len(args) == 0 {
			return "", fmt.Errorf("manca il nome del profilo: accountfence %s PROFILO", cmd)
		}
		return args[0], nil
	}
	switch cmd {
	case "", "finestra":
		if err := finestra(a, len(args) == 0 || args[0] != "--senza-browser"); err != nil {
			return 1, err
		}
	case "elenco":
		r, err := a.carica()
		if err != nil {
			return 1, err
		}
		for _, p := range r.Profili {
			stato := "da collegare"
			if e := a.emailCollegata(p); strings.EqualFold(e, p.Email) {
				stato = "collegato"
			} else if e != "" {
				stato = "ACCOUNT SBAGLIATO: " + e
			}
			fmt.Printf("%s (%s)  %s  [%s]\n", p.Nome, p.ID, p.Email, stato)
			for _, c := range p.Cartelle {
				fmt.Println("    " + c)
			}
		}
	case "aggiungi":
		var p Profilo
		var c elenco
		f := flag.NewFlagSet("aggiungi", flag.ContinueOnError)
		f.StringVar(&p.Nome, "nome", "", "nome del profilo")
		f.StringVar(&p.Email, "email", "", "email dell'account Claude")
		f.StringVar(&p.Colore, "colore", "", "colore, come #3b82f6")
		f.BoolVar(&p.GitHub, "github", false, "login di gh separato")
		f.BoolVar(&p.Predefinito, "presente", false, "usa l'account già in ~/.claude")
		f.Var(&c, "cartella", "cartella di lavoro (ripetibile)")
		if err := f.Parse(args); err != nil {
			return 2, nil
		}
		p.Cartelle = c
		p, err := a.imposta(p)
		if err != nil {
			return 1, err
		}
		fmt.Printf("Creato. Adesso: accountfence login %s\n", p.ID)
	case "togli":
		id, err := serve()
		if err != nil {
			return 1, err
		}
		if err := a.togli(id); err != nil {
			return 1, err
		}
		fmt.Println("Tolto dall'elenco. I file restano, ma le sue cartelle non sono più nascoste agli altri profili.")
	case "login":
		id, err := serve()
		if err != nil {
			return 1, err
		}
		return a.login(id)
	case "apri":
		indice := -1
		if len(args) > 1 && args[0] == "--indice" {
			if _, err := fmt.Sscan(args[1], &indice); err != nil || indice < 0 {
				return 1, fmt.Errorf("indice non valido: %s", args[1])
			}
			args = args[2:]
		}
		id, err := serve()
		if err != nil {
			return 1, err
		}
		return a.avvia(id, indice, args[1:])
	case "guardia", "filtro":
		if cmd == "guardia" {
			err = a.guardia(runtime.GOOS != "windows")
		} else {
			err = a.filtro(os.Stdin)
		}
		if err != nil {
			return 2, err // negli hook di Claude Code l'uscita 2 blocca
		}
	case "stato":
		fmt.Println(a.stato())
	case "vscode":
		if len(args) != 1 || args[0] != "collega" && args[0] != "scollega" {
			return 2, fmt.Errorf("uso: accountfence vscode collega|scollega")
		}
		file, err := a.vscode(args[0] == "collega")
		for _, f := range file {
			fmt.Println("Modificato", f)
		}
		if err != nil {
			return 1, err
		}
		fmt.Println("Fatto. In VS Code esegui \"Developer: Reload Window\".")
	case "verifica":
		return a.verifica()
	case "versione", "--version":
		fmt.Println(versione)
	default:
		fmt.Printf(aiuto, versione)
		if cmd != "aiuto" && cmd != "--help" && cmd != "-h" {
			return 2, nil
		}
	}
	return 0, nil
}
