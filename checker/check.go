package checker

import (
	"arena/internal/wire"
	"encoding/json"
	"fmt"
	"sort"
)

type Operation struct {
	Start   int64        `json:"start"`
	Finish  int64        `json:"finish"`
	Command wire.Command `json:"command"`
	Result  wire.Result  `json:"result"`
	Known   bool         `json:"known"`
}

type History struct {
	Operations []Operation `json:"operations"`
	Verdict    string      `json:"verdict"`
	Offending  []Operation `json:"offending"`
	Error      string      `json:"error"`
}

type Experiment struct {
	ID       string          `json:"id"`
	Scenario string          `json:"scenario"`
	Started  string          `json:"started"`
	Duration int64           `json:"duration_ms"`
	Faults   json.RawMessage `json:"faults"`
	Samples  json.RawMessage `json:"samples"`
	History
}

func step(v string, o Operation) (string, bool) {
	c := o.Command
	ok := true
	switch c.Op {
	case "write":
		v = c.Value
	case "cas":
		ok = v == c.Expect
		if ok {
			v = c.Value
		}
	}
	return v, !o.Known || o.Result == (wire.Result{OK: ok, Value: v})
}

// All candidates must start by the earliest remaining response.
// Unknown calls have no response edge and can be omitted at the end.
func search(ops []Operation) string {
	sort.Slice(ops, func(i, j int) bool { return ops[i].Start < ops[j].Start })
	used := make([]byte, (len(ops)+7)/8)
	type state struct{ mask, value string }
	dead := map[state]bool{}
	budget := 100000
	var visit func(string) string
	visit = func(value string) string {
		budget--
		if budget < 0 {
			return "INCONCLUSIVE"
		}
		key := state{string(used), value}
		if dead[key] {
			return "FAIL"
		}
		var end int64 = -1
		for i, o := range ops {
			if end >= 0 && o.Start > end {
				break
			}
			if used[i/8]&(1<<(i%8)) == 0 && o.Known && (end < 0 || o.Finish < end) {
				end = o.Finish
			}
		}
		if end < 0 {
			return "PASS"
		}
		for i, o := range ops {
			if o.Start > end {
				break
			}
			bit := byte(1 << (i % 8))
			if used[i/8]&bit != 0 {
				continue
			}
			next, ok := step(value, o)
			if !ok {
				continue
			}
			used[i/8] |= bit
			answer := visit(next)
			used[i/8] &^= bit
			if answer != "FAIL" {
				return answer
			}
		}
		dead[key] = true
		return "FAIL"
	}
	return visit("")
}

func (h *History) Check() {
	h.Verdict = "INCONCLUSIVE"
	h.Offending = nil
	if h.Error != "" {
		h.Verdict = "ERROR"
		return
	}
	keys := map[string][]Operation{}
	ids := map[string]bool{}
	known := 0
	for _, o := range h.Operations {
		c := o.Command
		if c.Key == "" || c.ID == "" || ids[c.ID] || o.Start < 0 || o.Finish < o.Start || (c.Op != "read" && c.Op != "write" && c.Op != "cas") {
			h.Error = fmt.Sprintf("invalid operation or repeated logical ID %q", c.ID)
			h.Verdict = "ERROR"
			return
		}
		ids[c.ID] = true
		if o.Known {
			known++
		}
		keys[c.Key] = append(keys[c.Key], o)
	}
	if known == 0 {
		return
	}
	h.Verdict = "PASS"
	for _, ops := range keys {
		if len(ops) > 5000 {
			h.Verdict = "INCONCLUSIVE"
			continue
		}
		if verdict := search(ops); verdict == "FAIL" {
			// Keep the failing key's shortest failing response prefix, including pending invocations.
			h.Verdict = "FAIL"
			h.Offending = witness(ops)
			return
		} else if verdict != "PASS" {
			h.Verdict = verdict
		}
	}
}

func witness(ops []Operation) []Operation {
	ends := []int64{}
	for _, o := range ops {
		if o.Known {
			ends = append(ends, o.Finish)
		}
	}
	sort.Slice(ends, func(i, j int) bool { return ends[i] < ends[j] })
	best := ops
	for lo, hi := 0, len(ends)-1; lo < hi; {
		mid := (lo + hi) / 2
		var prefix []Operation
		for _, o := range ops {
			if o.Start <= ends[mid] {
				o.Known = o.Known && o.Finish <= ends[mid]
				prefix = append(prefix, o)
			}
		}
		if search(prefix) == "FAIL" {
			best = prefix
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	return best
}
