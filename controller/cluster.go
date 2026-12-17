package main

import (
	"arena/internal/wire"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

var peers = []string{"http://127.0.0.1:7100", "http://127.0.0.1:7101", "http://127.0.0.1:7102"}
var admin = wire.Client(350 * time.Millisecond)
var kv = wire.Client(time.Second)

type cluster struct {
	mu              sync.Mutex
	bin, dir, token string
	procs           [3]*exec.Cmd
	done            [3]chan struct{} // closed once the child is reaped
}

// Linux sends Pdeathsig when the creating thread exits, so every child is
// started from one locked thread that lives as long as the controller.
var spawns = make(chan func())

func init() {
	go func() {
		runtime.LockOSThread()
		for f := range spawns {
			f()
		}
	}()
}

func spawn(cmd *exec.Cmd) error {
	err := make(chan error)
	spawns <- func() { err <- cmd.Start() }
	return <-err
}

func (c *cluster) start(i int) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.procs[i] != nil {
		return nil
	}
	id := strconv.Itoa(i)
	cmd := exec.Command(c.bin, "-id", id, "-peers", strings.Join(peers, ","), "-dir", filepath.Join(c.dir, id))
	cmd.Env = []string{"ARENA_TOKEN=" + c.token}
	cmd.Stderr = os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	if err := spawn(cmd); err != nil {
		return err
	}
	done := make(chan struct{})
	c.procs[i], c.done[i] = cmd, done
	go func() {
		err := cmd.Wait()
		close(done) // before locking: kill waits on this while holding mu
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.procs[i] == cmd {
			c.procs[i] = nil
			log.Printf("node %d stopped: %v", i, err)
		}
	}()
	return nil
}

func (c *cluster) kill(i int) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	p := c.procs[i]
	if p == nil {
		return errors.New("already stopped")
	}
	if err := p.Process.Kill(); err != nil {
		return err
	}
	<-c.done[i] // the node's file lock is released once it is reaped
	c.procs[i] = nil
	return nil
}

type member struct {
	wire.Status
	Up bool `json:"up"`
}

type sample struct {
	At      int64     `json:"at_ms"`
	Nodes   [3]member `json:"nodes"`
	Leader  int       `json:"leader"`
	Term    int       `json:"term"`
	Latency float64   `json:"latency_ms"`
}

func (c *cluster) poll() sample {
	s := sample{Leader: -1}
	var wg sync.WaitGroup
	for i, p := range peers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m := &s.Nodes[i]
			m.ID = i
			m.Up = wire.Call(admin, p+"/status", c.token, nil, &m.Status) == nil
		}()
	}
	wg.Wait()
	for _, m := range s.Nodes {
		if m.Up && !m.Paused && m.Role == "leader" && m.Term > s.Term {
			s.Leader = m.ID
			s.Term = m.Term
		}
	}
	if s.Leader < 0 {
		for _, m := range s.Nodes {
			s.Term = max(s.Term, m.Term)
		}
	}
	return s
}

func (c *cluster) send(cmd wire.Command) (wire.Result, bool) {
	var r wire.Result
	i := c.poll().Leader
	if i < 0 {
		return r, false
	}
	err := wire.Call(kv, peers[i]+"/kv", c.token, cmd, &r)
	return r, err == nil
}

func (c *cluster) filter(i int, f wire.Chaos) error {
	return wire.Call(admin, peers[i]+"/chaos", c.token, f, &struct{}{})
}

func (c *cluster) heal(i int) error {
	if err := c.start(i); err != nil {
		return err
	}
	var err error
	for range 400 { // up to 10 s or more on slow machines
		err = c.filter(i, wire.Chaos{})
		if err == nil {
			return nil
		}
		time.Sleep(25 * time.Millisecond)
	}
	return fmt.Errorf("heal node %d: %w", i, err)
}

func (c *cluster) inject(f fault) error {
	switch f.Action {
	case "kill_leader":
		return c.kill(f.Node)
	case "heal":
		var errs []error
		for i := range peers {
			errs = append(errs, c.heal(i))
		}
		return errors.Join(errs...)
	case "partition":
		for i, m := range c.poll().Nodes {
			if !m.Up {
				continue
			}
			blocked := []int{f.Node}
			if i == f.Node {
				blocked = []int{(i + 1) % 3, (i + 2) % 3}
			}
			if err := c.filter(i, wire.Chaos{Blocked: blocked}); err != nil {
				return err
			}
		}
		return nil
	case "drop":
		return c.filter(f.Node, wire.Chaos{Drop: f.Amount})
	case "delay":
		return c.filter(f.Node, wire.Chaos{Delay: f.Amount})
	case "pause":
		return c.filter(f.Node, wire.Chaos{Paused: true})
	}
	return errors.New("unknown action")
}
