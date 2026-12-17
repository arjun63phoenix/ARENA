package main

import (
	"arena/internal/wire"
	"testing"
)

func open(t *testing.T, dir string) *node {
	n := &node{peers: []string{"a", "b", "c"}, role: "follower"}
	n.load(dir)
	t.Cleanup(func() {
		n.file.Close()
		n.lock.Close()
	})
	return n
}

func TestOneVotePerTerm(t *testing.T) {
	n := open(t, t.TempDir())
	if !n.request(vote{From: 1, Term: 1}).OK || n.request(vote{From: 2, Term: 1}).OK {
		t.Fatal("must grant exactly one vote per term")
	}
}

func TestAppendApplyRecover(t *testing.T) {
	dir := t.TempDir()
	n := open(t, dir)
	write := wire.Command{ID: "1", Key: "k", Op: "write", Value: "a"}
	cas := wire.Command{ID: "2", Key: "k", Op: "cas", Expect: "a", Value: "b"}
	a := appendRPC{vote: vote{From: 1, Term: 1}, Commit: 3,
		Entries: []entry{{1, write}, {1, cas}, {1, write}}}
	if !n.receive(a).OK {
		t.Fatal("append rejected")
	}
	if n.receive(appendRPC{vote: vote{From: 2}}).OK {
		t.Fatal("stale term accepted")
	}
	check := func(n *node) {
		t.Helper()
		if n.state.KV["k"] != "b" || !n.state.Seen["2"].Result.OK || n.Commit != 3 {
			t.Fatalf("bad state: %+v commit %d", n.state, n.Commit)
		}
	}
	check(n) // the repeated write ID must not apply twice
	n.file.Close()
	n.lock.Close()
	check(open(t, dir))
}
