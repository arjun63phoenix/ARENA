package main

import (
	"arena/internal/wire"
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"io"
	"log"
	"os"
	"path/filepath"
	"syscall"
)

type entry struct {
	Term    int          `json:"term"`
	Command wire.Command `json:"command"`
}

type receipt struct {
	Command wire.Command `json:"command"`
	Result  wire.Result  `json:"result"`
}

type snapshot struct {
	Index int                `json:"index"`
	Term  int                `json:"term"`
	KV    map[string]string  `json:"kv"`
	Seen  map[string]receipt `json:"seen"`
}

// Each WAL record replaces the bounded suffix after the last snapshot.
// The first record of each generation also carries that snapshot.
type durable struct {
	Term, Vote, Commit int
	Log                []entry
	Base               *snapshot `json:",omitempty"`
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func (n *node) load(dir string) {
	must(os.MkdirAll(dir, 0700))
	n.dir = dir
	lock, err := os.OpenFile(filepath.Join(dir, "lock"), os.O_CREATE|os.O_RDWR, 0600)
	must(err)
	n.lock = lock
	must(syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB))
	n.state = snapshot{KV: map[string]string{}, Seen: map[string]receipt{}}
	n.Vote = -1
	f, err := os.OpenFile(filepath.Join(dir, "wal"), os.O_RDWR|os.O_CREATE, 0600)
	must(err)
	n.file = f
	var end int64
	for {
		var header [8]byte
		_, err = io.ReadFull(f, header[:])
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			break
		}
		must(err)
		size := binary.BigEndian.Uint32(header[:])
		if size > 128<<20 {
			log.Fatal("invalid WAL record length")
		}
		b := make([]byte, size)
		_, err = io.ReadFull(f, b)
		if err == io.ErrUnexpectedEOF || err == io.EOF {
			break
		}
		must(err)
		if crc32.ChecksumIEEE(b) != binary.BigEndian.Uint32(header[4:]) {
			log.Fatal("WAL checksum mismatch")
		}
		var d durable
		must(json.Unmarshal(b, &d))
		if d.Base != nil {
			n.state = *d.Base
			d.Base = nil
		}
		n.durable = d
		n.records++
		end += int64(size) + 8
	}
	must(f.Truncate(end))
	_, err = f.Seek(end, 0)
	must(err)
	n.base = n.state.Index
	n.baseTerm = n.state.Term
	if n.Commit < n.base || n.Commit > n.last() {
		log.Fatal("invalid commit boundary")
	}
	n.apply()
	n.save(true)
}

func (n *node) save(compact bool) {
	compact = compact || n.Commit-n.base >= 64 || n.records >= 256
	f := n.file
	if compact {
		n.Log = n.Log[n.Commit-n.base:]
		n.base, n.baseTerm = n.state.Index, n.state.Term
		n.Base = &n.state
		var err error
		f, err = os.OpenFile(filepath.Join(n.dir, "next"), os.O_RDWR|os.O_TRUNC|os.O_CREATE, 0600)
		must(err)
	}
	b, err := json.Marshal(n.durable)
	must(err)
	n.Base = nil
	if len(b) > 128<<20 {
		log.Fatal("lab WAL limit exceeded")
	}
	var header [8]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(b)))
	binary.BigEndian.PutUint32(header[4:], crc32.ChecksumIEEE(b))
	_, err = f.Write(header[:])
	must(err)
	_, err = f.Write(b)
	must(err)
	must(f.Sync())
	n.records++
	if compact {
		must(os.Rename(f.Name(), filepath.Join(n.dir, "wal")))
		dir, err := os.Open(n.dir)
		must(err)
		must(dir.Sync())
		must(dir.Close())
		must(n.file.Close())
		n.file = f
		n.records = 1
	}
}

func (n *node) apply() {
	for n.state.Index < n.Commit {
		e := n.Log[n.state.Index-n.base]
		n.state.Index++
		n.state.Term = e.Term
		c := e.Command
		if _, seen := n.state.Seen[c.ID]; seen || c.ID == "" {
			continue
		}
		v := n.state.KV[c.Key]
		ok := c.Op != "cas" || v == c.Expect
		if ok && c.Op != "read" {
			v = c.Value
			n.state.KV[c.Key] = v
		}
		n.state.Seen[c.ID] = receipt{c, wire.Result{OK: ok, Value: v}}
	}
}
