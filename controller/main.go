package main

import (
	"arena/internal/wire"
	"crypto/rand"
	"encoding/hex"
	"flag"
	"log"
	"net/http"
	"os"
	"strings"
)

func (l *lab) routes() *http.ServeMux {
	m := http.NewServeMux()
	m.HandleFunc("GET /status", func(w http.ResponseWriter, r *http.Request) {
		s := l.sampleNow()
		l.Lock()
		v := l.status
		l.Unlock()
		v.sample = s
		wire.JSON(w, v)
	})
	m.HandleFunc("GET /result", func(w http.ResponseWriter, r *http.Request) {
		l.Lock()
		e := l.result
		l.Unlock()
		if e == nil {
			wire.Error(w, 409, "no finished experiment")
			return
		}
		wire.JSON(w, e)
	})
	m.HandleFunc("POST /run", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Scenario string `json:"scenario"`
		}
		if !wire.Decode(w, r, &req) {
			return
		}
		plan, err := readScenario(req.Scenario)
		if err != nil {
			wire.Error(w, 400, err.Error())
			return
		}
		var b [12]byte
		if _, err := rand.Read(b[:]); err != nil {
			wire.Error(w, 503, "random source failed")
			return
		}
		id := hex.EncodeToString(b[:])
		l.Lock()
		if l.Running {
			l.Unlock()
			wire.Error(w, 409, "busy")
			return
		}
		l.ID = id
		l.Scenario = req.Scenario
		l.Running = true
		l.Verdict = ""
		l.Latency = 0
		l.Unlock()
		go l.run(id, req.Scenario, plan)
		wire.JSON(w, map[string]string{"id": id})
	})
	m.HandleFunc("POST /heal", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Node *int `json:"node"`
		}
		if !wire.Decode(w, r, &req) {
			return
		}
		if req.Node == nil || *req.Node < 0 || *req.Node >= 3 {
			wire.Error(w, 400, "invalid member")
			return
		}
		if err := l.heal(*req.Node); err != nil {
			wire.Error(w, 503, err.Error())
			return
		}
		wire.JSON(w, struct{}{})
	})
	m.HandleFunc("POST /risk", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Risk *float64 `json:"risk"`
		}
		if !wire.Decode(w, r, &req) {
			return
		}
		if req.Risk == nil || *req.Risk < 0 || *req.Risk > 1 {
			wire.Error(w, 400, "invalid risk")
			return
		}
		l.Lock()
		l.Risk = *req.Risk
		l.Unlock()
		wire.JSON(w, struct{}{})
	})
	m.HandleFunc("POST /shed", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Enabled *bool `json:"enabled"`
		}
		if !wire.Decode(w, r, &req) {
			return
		}
		if req.Enabled == nil {
			wire.Error(w, 400, "missing enabled")
			return
		}
		l.Lock()
		l.Shed = *req.Enabled
		l.Unlock()
		wire.JSON(w, struct{}{})
	})
	m.HandleFunc("POST /alert", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Message string `json:"message"`
		}
		if !wire.Decode(w, r, &req) {
			return
		}
		if len(req.Message) == 0 || len(req.Message) > 240 {
			wire.Error(w, 400, "invalid message")
			return
		}
		l.Lock()
		l.Alert = req.Message
		id := l.ID
		l.Unlock()
		event(id, "alert", req.Message)
		wire.JSON(w, struct{}{})
	})
	return m
}

func main() {
	bin := flag.String("bin", "./bin/raftkv", "node executable")
	dir := flag.String("dir", "data", "node storage root")
	addr := flag.String("addr", "127.0.0.1:7300", "controller listen address")
	nodes := flag.String("peers", strings.Join(peers, ","), "three node URLs")
	flag.Parse()
	if peers = strings.Split(*nodes, ","); len(peers) != 3 {
		log.Fatal("need exactly three peers")
	}
	token := wire.Token("LAB_TOKEN")
	l := &lab{cluster: cluster{bin: *bin, dir: *dir, token: wire.Token("ARENA_TOKEN")}}
	if token == l.token {
		log.Fatal("use independent tokens")
	}
	device := os.Getenv("DEVICE_TOKEN") // optional: GET /status and POST /run only
	if device != "" && (len(device) < 32 || device == token || device == l.token) {
		log.Fatal("DEVICE_TOKEN must be independent and at least 32 characters")
	}
	l.Risk = -1
	if err := l.inject(fault{Action: "heal"}); err != nil {
		log.Fatal(err)
	}
	wire.Serve(*addr, token, l.routes(), device)
}
