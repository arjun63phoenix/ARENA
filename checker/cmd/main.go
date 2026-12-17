package main

import (
	"arena/checker"
	"encoding/json"
	"io"
	"log"
	"os"
)

func main() {
	var e checker.Experiment
	d := json.NewDecoder(os.Stdin)
	d.DisallowUnknownFields()
	if err := d.Decode(&e); err != nil {
		log.Fatal(err)
	}
	if d.Decode(new(any)) != io.EOF {
		log.Fatal("unexpected trailing data")
	}
	e.Check()
	if err := json.NewEncoder(os.Stdout).Encode(e); err != nil {
		log.Fatal(err)
	}
	if e.Verdict != "PASS" {
		os.Exit(1)
	}
}
