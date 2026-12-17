package main

import (
	"arena/checker"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"gopkg.in/yaml.v3"
	"io"
	"log"
	"os"
	"os/exec"
	"regexp"
	"sync"
	"time"
)

type fault struct {
	At     int64  `yaml:"at_ms" json:"at_ms"`
	Action string `yaml:"action" json:"action"`
	Node   int    `yaml:"node" json:"node"`
	Amount int    `yaml:"amount" json:"amount"`
}

type scenario struct {
	Duration int64   `yaml:"duration_ms"`
	Faults   []fault `yaml:"faults"`
}

var namePattern = regexp.MustCompile("^[a-z0-9_-]{1,40}$")

func readScenario(name string) (scenario, error) {
	var s scenario
	bad := errors.New("invalid scenario")
	if !namePattern.MatchString(name) {
		return s, bad
	}
	f, err := os.Open("controller/scenarios/" + name + ".yaml")
	if err != nil {
		return s, bad
	}
	defer f.Close()
	d := yaml.NewDecoder(f)
	d.KnownFields(true)
	if d.Decode(&s) != nil || d.Decode(new(any)) != io.EOF || s.Duration < 1000 || s.Duration > 60000 {
		return s, bad
	}
	var last int64
	for _, f := range s.Faults {
		if f.At < last || f.At >= s.Duration || f.Node < 0 || f.Node >= 3 || f.Amount < 0 {
			return s, bad
		}
		last = f.At
		switch f.Action {
		case "kill_leader", "heal", "pause", "partition":
			if f.Amount != 0 {
				return s, bad
			}
		case "delay":
			if f.Amount > 5000 {
				return s, bad
			}
		case "drop":
			if f.Amount > 100 {
				return s, bad
			}
		default:
			return s, bad
		}
	}
	return s, nil
}

type status struct {
	sample
	ID       string  `json:"id"`
	Scenario string  `json:"scenario"`
	Running  bool    `json:"running"`
	Verdict  string  `json:"verdict"`
	Risk     float64 `json:"risk"`
	Shed     bool    `json:"shed"`
	Alert    string  `json:"alert"`
}

type lab struct {
	cluster
	sync.Mutex
	status
	result *checker.Experiment
}

func encode(v any) json.RawMessage {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return data
}

func event(id, kind, msg string) {
	log.Println(id, kind, msg)
	if os.Getenv("MQTT") != "1" {
		return
	}
	payload := encode(map[string]string{"id": id, "kind": kind, "message": msg})
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "mosquitto_pub", "-h", "127.0.0.1", "-t", "arena/events", "-m", string(payload))
		cmd.Env = []string{"HOME=" + os.Getenv("HOME"), "LD_LIBRARY_PATH=" + os.Getenv("LD_LIBRARY_PATH")}
		if err := cmd.Run(); err != nil {
			log.Printf("MQTT: %v", err)
		}
	}()
}

func (l *lab) record(ms float64) bool {
	l.Lock()
	defer l.Unlock()
	l.Latency = ms
	return l.Shed
}

func (l *lab) sampleNow() sample {
	s := l.poll()
	l.Lock()
	defer l.Unlock()
	s.Latency = l.Latency
	return s
}

func (l *lab) run(id, name string, plan scenario) {
	event(id, "start", name)
	start := time.Now()
	end := start.Add(time.Duration(plan.Duration) * time.Millisecond)
	e := checker.Experiment{ID: id, Scenario: name, Started: start.UTC().Format(time.RFC3339Nano)}
	var samples []sample
	var faults []fault
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		e.Operations = checker.Workload(id, start, end, l.send, l.record)
	}()
	go func() {
		defer wg.Done()
		last := -1
		for time.Now().Before(end) {
			s := l.sampleNow()
			s.At = time.Since(start).Milliseconds()
			samples = append(samples, s)
			if s.Leader >= 0 && s.Term != last {
				event(id, "election", fmt.Sprintf("leader %d term %d", s.Leader, s.Term))
				last = s.Term
			}
			time.Sleep(100 * time.Millisecond)
		}
	}()
	for _, f := range plan.Faults {
		time.Sleep(time.Until(start.Add(time.Duration(f.At) * time.Millisecond)))
		if f.Action == "kill_leader" {
			f.Node = l.poll().Leader
			if f.Node < 0 {
				e.Error = "no leader to kill"
				break
			}
		}
		f.At = time.Since(start).Milliseconds()
		if err := l.inject(f); err != nil {
			e.Error = err.Error()
			break
		}
		faults = append(faults, f)
		event(id, "fault", string(encode(f)))
	}
	wg.Wait()
	if err := l.inject(fault{Action: "heal"}); err != nil {
		e.Error += " final heal: " + err.Error()
	}
	e.Duration = time.Since(start).Milliseconds()
	e.Samples = encode(samples)
	e.Faults = encode(faults)
	e.Check()
	l.Lock()
	l.result = &e
	l.Running = false
	l.Verdict = e.Verdict
	l.Unlock()
	event(id, "finish", e.Verdict)
}
