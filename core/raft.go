package main

import (
	"arena/internal/wire"
	"maps"
	"math/rand/v2"
	"net/http"
	"os"
	"sync"
	"time"
)

type node struct {
	sync.Mutex
	durable
	dir                     string
	file, lock              *os.File
	records, base, baseTerm int
	state                   snapshot
	id                      int
	peers                   []string
	token, role             string
	deadline                time.Time
	votes, knownCommit      int
	next, match             []int
	chaos                   wire.Chaos
	client                  *http.Client
}

type vote struct {
	From     int `json:"from"`
	Term     int `json:"term"`
	Index    int `json:"index"`
	LastTerm int `json:"last_term"`
}

type appendRPC struct {
	vote
	Commit   int       `json:"commit"`
	Entries  []entry   `json:"entries"`
	Snapshot *snapshot `json:"snapshot"`
}

type reply struct {
	Term int  `json:"term"`
	OK   bool `json:"ok"`
}

func (n *node) last() int { return n.base + len(n.Log) }

func (n *node) term(i int) int {
	if i == n.base {
		return n.baseTerm
	}
	return n.Log[i-n.base-1].Term
}

func (n *node) reset() {
	n.deadline = time.Now().Add(time.Duration(370+rand.IntN(320)) * time.Millisecond)
}

func (n *node) observe(term int) {
	if term > n.Term {
		n.Term = term
		n.Vote = -1
		n.role = "follower"
		n.save(false)
	}
}

func (n *node) request(v vote) reply {
	n.observe(v.Term)
	tip := n.term(n.last())
	fresh := v.LastTerm > tip || v.LastTerm == tip && v.Index >= n.last()
	ok := v.Term == n.Term && fresh && (n.Vote == -1 || n.Vote == v.From)
	if ok {
		n.Vote = v.From
		n.reset()
		n.save(false)
	}
	return reply{n.Term, ok}
}

func (n *node) receive(a appendRPC) reply {
	n.observe(a.Term)
	bad := reply{n.Term, false}
	good := reply{n.Term, true}
	if a.Term < n.Term {
		return bad
	}
	n.role = "follower"
	n.reset()
	n.knownCommit = a.Commit
	if s := a.Snapshot; s != nil {
		if s.Index <= n.Commit {
			return good
		}
		if s.Index <= n.last() && n.term(s.Index) == s.Term {
			n.Log = n.Log[s.Index-n.base:]
		} else {
			n.Log = nil
		}
		n.state = *s
		n.base = s.Index
		n.baseTerm = s.Term
		n.Commit = s.Index
		n.save(true)
		return good
	}
	if a.Index < n.base || a.Index > n.last() || n.term(a.Index) != a.LastTerm {
		return bad
	}
	changed := false
	for j, e := range a.Entries {
		i := a.Index + j + 1
		if i <= n.last() && n.term(i) == e.Term {
			continue
		}
		if i <= n.Commit {
			return bad
		}
		n.Log = append(n.Log[:i-n.base-1], a.Entries[j:]...)
		changed = true
		break
	}
	if c := min(a.Commit, a.Index+len(a.Entries)); c > n.Commit {
		n.Commit = c
		n.apply()
		changed = true
	}
	if changed {
		n.save(false)
	}
	return good
}

func (n *node) elect() {
	n.Lock()
	defer n.Unlock()
	if n.chaos.Paused || n.role == "leader" || time.Now().Before(n.deadline) {
		return
	}
	n.reset()
	n.role = "candidate"
	n.Term++
	n.Vote = n.id
	n.votes = 1
	n.save(false)
	v := vote{n.id, n.Term, n.last(), n.term(n.last())}
	n.promote()
	for i, url := range n.peers {
		if i == n.id {
			continue
		}
		go func() {
			var r reply
			if wire.Call(n.client, url+"/vote", n.token, v, &r) != nil {
				return
			}
			n.Lock()
			defer n.Unlock()
			if n.chaos.Paused {
				return
			}
			n.observe(r.Term)
			if n.role == "candidate" && v.Term == n.Term && r.OK {
				n.votes++
				n.promote()
			}
		}()
	}
}

func (n *node) promote() {
	if n.votes <= len(n.peers)/2 {
		return
	}
	n.role = "leader"
	n.knownCommit = 0
	for i := range n.peers {
		n.next[i] = n.last() + 1
		n.match[i] = 0
	}
	n.Log = append(n.Log, entry{Term: n.Term})
	n.save(false)
	n.advance()
}

func (n *node) advance() {
	for j := n.last(); j > n.Commit && n.term(j) == n.Term; j-- {
		count := 1
		for i, m := range n.match {
			if i != n.id && m >= j {
				count++
			}
		}
		if count > len(n.peers)/2 {
			n.Commit = j
			n.apply()
			n.save(false)
			return
		}
	}
}

// Exactly one replication loop per peer, so stale replies cannot regress next.
func (n *node) replicate(i int) {
	n.Lock()
	if n.role != "leader" || n.chaos.Paused {
		n.Unlock()
		return
	}
	prev := n.next[i] - 1
	a := appendRPC{vote: vote{From: n.id, Term: n.Term}, Commit: n.Commit}
	if prev < n.base {
		s := n.state
		s.KV = maps.Clone(s.KV)
		s.Seen = maps.Clone(s.Seen)
		a.Snapshot = &s
		prev = s.Index
	} else {
		a.Entries = append([]entry(nil), n.Log[prev-n.base:min(prev-n.base+256, len(n.Log))]...)
	}
	a.Index = prev
	a.LastTerm = n.term(prev)
	n.Unlock()
	var r reply
	if wire.Call(n.client, n.peers[i]+"/append", n.token, a, &r) != nil {
		return
	}
	n.Lock()
	defer n.Unlock()
	if n.chaos.Paused {
		return
	}
	n.observe(r.Term)
	if n.role != "leader" || a.Term != n.Term {
		return
	}
	if !r.OK {
		n.next[i] = max(1, n.next[i]-1)
		return
	}
	n.match[i] = prev + len(a.Entries)
	n.next[i] = n.match[i] + 1
	n.advance()
}
