package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScenarios(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(".."); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(wd)
	for _, name := range []string{"demo", "failover", "quorum"} {
		if _, err := readScenario(name); err != nil {
			t.Error(name, err)
		}
	}
	if _, err := readScenario("../demo"); err == nil {
		t.Error("path traversal accepted")
	}
}

func TestKillReapsBeforeReturning(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "node")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexec /bin/sleep 30\n"), 0700); err != nil {
		t.Fatal(err)
	}
	c := &cluster{bin: bin, dir: t.TempDir()}
	for range 3 {
		if err := c.start(0); err != nil {
			t.Fatal(err)
		}
		cmd := c.procs[0]
		if err := c.kill(0); err != nil {
			t.Fatal(err)
		}
		if cmd.ProcessState == nil {
			t.Fatal("child not reaped")
		}
	}
}
