package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// FuzzSetKey: whatever the file, setKey must not crash; if it accepts the file, a valid JSON
// stays valid, setting the same value again changes nothing more, and removing the key removes it.
func FuzzSetKey(f *testing.F) {
	for _, s := range []string{"", "{}", "\ufeff{ }", `{"a": 1}`, `{"a": 1,}`, "{\n  // nota\n  \"a\": [1, {\"b\": \"}\"}], /* x */ \"c\": null\n}",
		`{"claudeCode.claudeProcessWrapper": "/x"}`, `{"a":1,"claudeCode.claudeProcessWrapper":"/x"}`, `{"a"`, `[1]`, `{"a":}`, `{"a":"\`,
		`{"a":1,"claudeCode.claudeProcessWrapper":"/bin/x",`, `{"claudeCode.claudeProcessWrapper":1,"a":2,"claudeCode.claudeProcessWrapper":3}`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		with, err := setKey(s, vscodeKey, "/bin/x")
		if err != nil {
			return
		}
		// A valid JSON file stays valid and only that key changes.
		var before, after map[string]any
		if json.Unmarshal([]byte(s), &before) == nil && before != nil {
			if err := json.Unmarshal([]byte(with), &after); err != nil {
				t.Fatalf("JSON broken: %q -> %q: %v", s, with, err)
			}
			before[vscodeKey] = "/bin/x"
			if !reflect.DeepEqual(before, after) {
				t.Fatalf("other keys changed: %q -> %q", s, with)
			}
		}
		if !strings.Contains(with, `"/bin/x"`) {
			t.Fatalf("value not written: %q -> %q", s, with)
		}
		if again, err := setKey(with, vscodeKey, "/bin/x"); err != nil || again != with {
			t.Fatalf("not stable: %q -> %q -> %q (%v)", s, with, again, err)
		}
		without, err := setKey(with, vscodeKey, "")
		if err != nil {
			t.Fatalf("cannot be removed: %q -> %q: %v", s, with, err)
		}
		if again, err := setKey(without, vscodeKey, ""); err != nil || again != without {
			t.Fatalf("removing twice changes it: %q -> %q -> %q (%v)", with, without, again, err)
		}
	})
}
