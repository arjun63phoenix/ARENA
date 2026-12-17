package main

import (
	"arena/internal/wire"
	"flag"
	"log"
	"math/rand/v2"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

var validID = regexp.MustCompile("^[a-zA-Z0-9_-]{1,96}$")

func valid(c wire.Command) bool {
	return validID.MatchString(c.ID) && validID.MatchString(c.Key) && len(c.Value) <= 256 && len(c.Expect) <= 256 && (c.Op == "read" || c.Op == "write" || c.Op == "cas")
}

func (n *node) kv(w http.ResponseWriter, r *http.Request) {
	var c wire.Command
	if !wire.Decode(w, r, &c) {
		return
	}
	if !valid(c) {
		wire.Error(w, 400, "invalid command")
		return
	}
	n.Lock()
	if n.chaos.Paused || n.role != "leader" || n.last()-n.Commit >= 256 {
		n.Unlock()
		wire.Error(w, 503, "leader unavailable")
		return
	}
	if _, ok := n.state.Seen[c.ID]; !ok {
		n.Log = append(n.Log, entry{n.Term, c})
		n.save(false)
		n.advance()
	}
	term := n.Term
	deadline := time.Now().Add(850 * time.Millisecond)
	for {
		receipt, ok := n.state.Seen[c.ID]
		active := n.role == "leader" && term == n.Term && !n.chaos.Paused
		n.Unlock()
		if ok {
			if receipt.Command != c {
				wire.Error(w, 409, "request ID conflict")
				return
			}
			if brokenReads && c.Op == "read" {
				receipt.Result.Value = "impossible"
			}
			wire.JSON(w, receipt.Result)
			return
		}
		if !active || time.Now().After(deadline) {
			wire.Error(w, 503, "outcome unknown")
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-time.After(5 * time.Millisecond):
		}
		n.Lock()
	}
}

func (n *node) peer(id int) bool { return id >= 0 && id < len(n.peers) && id != n.id }

func (n *node) rpc(w http.ResponseWriter, r *http.Request) {
	var a appendRPC
	if r.URL.Path == "/vote" {
		if !wire.Decode(w, r, &a.vote) {
			return
		}
	} else if !wire.Decode(w, r, &a) {
		return
	}
	if !n.peer(a.From) || a.Term < 1 || a.Index < 0 || a.LastTerm < 0 || a.LastTerm > a.Term || a.Commit < 0 || len(a.Entries) > 512 {
		wire.Error(w, 400, "invalid RPC")
		return
	}
	if s := a.Snapshot; s != nil && (s.Index != a.Index || s.Term != a.LastTerm || s.KV == nil || s.Seen == nil || s.Index > a.Commit || len(a.Entries) > 0) {
		wire.Error(w, 400, "invalid snapshot")
		return
	}
	last := a.LastTerm
	for _, e := range a.Entries {
		if e.Term < last || e.Term > a.Term || e.Term < 1 || e.Command != (wire.Command{}) && !valid(e.Command) {
			wire.Error(w, 400, "invalid entry")
			return
		}
		last = e.Term
	}
	n.Lock()
	f := n.chaos
	n.Unlock()
	if slices.Contains(f.Blocked, a.From) || rand.IntN(100) < f.Drop {
		wire.Error(w, 503, "dropped")
		return
	}
	time.Sleep(time.Duration(f.Delay) * time.Millisecond)
	n.Lock()
	if n.chaos.Paused {
		n.Unlock()
		wire.Error(w, 503, "paused")
		return
	}
	var result reply
	if r.URL.Path == "/vote" {
		result = n.request(a.vote)
	} else {
		result = n.receive(a)
	}
	n.Unlock()
	wire.JSON(w, result)
}

func (n *node) routes() *http.ServeMux {
	m := http.NewServeMux()
	m.HandleFunc("POST /kv", n.kv)
	m.HandleFunc("POST /append", n.rpc)
	m.HandleFunc("POST /vote", n.rpc)
	m.HandleFunc("GET /status", func(w http.ResponseWriter, r *http.Request) {
		n.Lock()
		s := wire.Status{ID: n.id, Term: n.Term, Role: n.role, Commit: n.Commit, Lag: max(n.knownCommit-n.Commit, 0), Paused: n.chaos.Paused}
		n.Unlock()
		wire.JSON(w, s)
	})
	m.HandleFunc("POST /chaos", func(w http.ResponseWriter, r *http.Request) {
		var f wire.Chaos
		if !wire.Decode(w, r, &f) {
			return
		}
		if f.Delay < 0 || f.Delay > 5000 || f.Drop < 0 || f.Drop > 100 {
			wire.Error(w, 400, "invalid fault")
			return
		}
		for _, i := range f.Blocked {
			if !n.peer(i) {
				wire.Error(w, 400, "invalid peer")
				return
			}
		}
		n.Lock()
		n.chaos = f
		n.Unlock()
		wire.JSON(w, struct{}{})
	})
	return m
}

func main() {
	id := flag.Int("id", 0, "member index")
	dir := flag.String("dir", "data", "private member storage")
	peers := flag.String("peers", "http://127.0.0.1:7100", "ordered HTTP endpoints")
	flag.Parse()
	n := &node{id: *id, peers: strings.Split(*peers, ","), token: wire.Token("ARENA_TOKEN"), role: "follower", client: wire.Client(280 * time.Millisecond)}
	if n.id < 0 || n.id >= len(n.peers) {
		log.Fatal("invalid node id")
	}
	var addr string
	for i, p := range n.peers {
		u, err := url.Parse(p)
		if err != nil || u.Hostname() == "" || u.Port() == "" || u.Scheme != "http" || u.User != nil || p != "http://"+u.Host || slices.Contains(n.peers[:i], p) {
			log.Fatal("invalid peer URL")
		}
		if i == n.id {
			addr = u.Host
		}
	}
	n.load(*dir)
	n.reset()
	n.match = make([]int, len(n.peers))
	n.next = make([]int, len(n.peers))
	for i := range n.peers {
		if i != n.id {
			go func() {
				for range time.Tick(45 * time.Millisecond) {
					n.replicate(i)
				}
			}()
		}
	}
	go func() {
		for range time.Tick(20 * time.Millisecond) {
			n.elect()
		}
	}()
	wire.Serve(addr, n.token, n.routes())
}
