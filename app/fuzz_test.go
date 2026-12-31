package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// FuzzImpostaChiave: qualunque sia il file, impostaChiave non deve andare in errore fatale; se
// accetta il file, un JSON valido resta tale, rimettere lo stesso valore non cambia più nulla e togliere la chiave la toglie.
func FuzzImpostaChiave(f *testing.F) {
	for _, s := range []string{"", "{}", "\ufeff{ }", `{"a": 1}`, `{"a": 1,}`, "{\n  // nota\n  \"a\": [1, {\"b\": \"}\"}], /* x */ \"c\": null\n}",
		`{"claudeCode.claudeProcessWrapper": "/x"}`, `{"a":1,"claudeCode.claudeProcessWrapper":"/x"}`, `{"a"`, `[1]`, `{"a":}`, `{"a":"\`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		con, err := impostaChiave(s, chiaveVSCode, "/bin/x")
		if err != nil {
			return
		}
		// Un file JSON valido resta valido e cambia solo quella chiave.
		var prima, dopo map[string]any
		if json.Unmarshal([]byte(s), &prima) == nil && prima != nil {
			if err := json.Unmarshal([]byte(con), &dopo); err != nil {
				t.Fatalf("JSON rovinato: %q -> %q: %v", s, con, err)
			}
			prima[chiaveVSCode] = "/bin/x"
			if !reflect.DeepEqual(prima, dopo) {
				t.Fatalf("altre chiavi cambiate: %q -> %q", s, con)
			}
		}
		if !strings.Contains(con, `"/bin/x"`) {
			t.Fatalf("valore non scritto: %q -> %q", s, con)
		}
		if di, err := impostaChiave(con, chiaveVSCode, "/bin/x"); err != nil || di != con {
			t.Fatalf("non stabile: %q -> %q -> %q (%v)", s, con, di, err)
		}
		senza, err := impostaChiave(con, chiaveVSCode, "")
		if err != nil {
			t.Fatalf("non si toglie: %q -> %q: %v", s, con, err)
		}
		if di, err := impostaChiave(senza, chiaveVSCode, ""); err != nil || di != senza {
			t.Fatalf("togliere due volte cambia: %q -> %q -> %q (%v)", con, senza, di, err)
		}
	})
}
