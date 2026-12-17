package checker

import (
	"arena/internal/wire"
	"testing"
)

func TestOrder(t *testing.T) {
	w := Operation{0, 5, wire.Command{ID: "1", Key: "k", Op: "write", Value: "x"}, wire.Result{OK: true, Value: "x"}, true}
	r := Operation{6, 8, wire.Command{ID: "2", Key: "k", Op: "read"}, wire.Result{OK: true}, true}
	check := func(want string) {
		t.Helper()
		h := History{Operations: []Operation{w, r}}
		h.Check()
		if h.Verdict != want || want == "FAIL" && len(h.Offending) != 2 {
			t.Fatalf("%+v", h)
		}
	}
	check("FAIL")
	r.Start = 4
	check("PASS")
	r.Start = 6
	w.Known = false
	check("PASS")
	r.Result.Value = "x"
	check("PASS")
	r.Result.Value = "y"
	check("FAIL")
}
