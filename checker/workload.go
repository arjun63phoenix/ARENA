package checker

import (
	"arena/internal/wire"
	"fmt"
	"sort"
	"sync"
	"time"
)

// Retries share one invocation interval, including leader discovery time.
func Workload(id string, start, end time.Time, send func(wire.Command) (wire.Result, bool), record func(float64) bool) []Operation {
	var workers [3][]Operation
	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			previous := ""
			for j := 0; time.Now().Before(end); j++ {
				c := wire.Command{ID: fmt.Sprintf("%s-%d-%d", id, i, j), Key: id + "-register", Op: []string{"write", "read", "cas"}[(j+i)%3]}
				if c.Op != "read" {
					c.Value = c.ID
				}
				if c.Op == "cas" {
					c.Expect = previous
				}
				o := Operation{Start: time.Since(start).Nanoseconds(), Command: c}
				for {
					o.Result, o.Known = send(c)
					if o.Known || time.Now().After(end) {
						break
					}
					time.Sleep(30 * time.Millisecond)
				}
				o.Finish = time.Since(start).Nanoseconds()
				if o.Known {
					previous = o.Result.Value
				}
				workers[i] = append(workers[i], o)
				if record(float64(o.Finish-o.Start) / 1e6) {
					time.Sleep(200 * time.Millisecond)
				} else {
					time.Sleep(35 * time.Millisecond)
				}
			}
		}()
	}
	wg.Wait()
	var ops []Operation
	for _, w := range workers {
		ops = append(ops, w...)
	}
	sort.Slice(ops, func(i, j int) bool { return ops[i].Start < ops[j].Start })
	return ops
}
