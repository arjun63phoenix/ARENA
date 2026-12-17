package wire

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"
	"unicode/utf8"
)

type Command struct {
	ID     string `json:"id"`
	Key    string `json:"key"`
	Op     string `json:"op"`
	Value  string `json:"value"`
	Expect string `json:"expect"`
}

type Result struct {
	OK    bool   `json:"ok"`
	Value string `json:"value"`
}

type Status struct {
	ID     int    `json:"id"`
	Role   string `json:"role"`
	Term   int    `json:"term"`
	Commit int    `json:"commit"`
	Lag    int    `json:"lag"`
	Paused bool   `json:"paused"`
}

type Chaos struct {
	Blocked []int `json:"blocked"`
	Drop    int   `json:"drop"`
	Delay   int   `json:"delay_ms"`
	Paused  bool  `json:"paused"`
}

func Token(name string) string {
	s := os.Getenv(name)
	if len(s) < 32 {
		log.Fatalf("%s requires at least 32 characters", name)
	}
	return s
}

func JSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Print(err)
	}
}

func Error(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	JSON(w, map[string]string{"error": msg})
}

func Decode(w http.ResponseWriter, r *http.Request, v any) bool {
	limit := int64(8192)
	if r.URL.Path == "/append" {
		limit = 32 << 20
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	body = bytes.TrimSpace(body)
	if err != nil || len(body) == 0 || body[0] != '{' || !utf8.Valid(body) {
		Error(w, 400, "expected bounded UTF-8 object")
		return false
	}
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil || d.Decode(new(any)) != io.EOF {
		Error(w, 400, "invalid JSON object")
		return false
	}
	return true
}

// Auth gives token full access. An optional device token may only read
// /status and start runs.
func Auth(token string, mux http.Handler, device ...string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := []byte(r.Header.Get("Authorization"))
		is := func(t string) bool { return t != "" && subtle.ConstantTimeCompare(got, []byte("Bearer "+t)) == 1 }
		route := r.Method + " " + r.URL.Path
		limited := len(device) == 1 && is(device[0]) && (route == "GET /status" || route == "POST /run")
		if !is(token) && !limited {
			Error(w, 401, "unauthorized")
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func Serve(addr, token string, mux *http.ServeMux, device ...string) {
	s := http.Server{Addr: addr, Handler: Auth(token, mux, device...), ReadTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second}
	log.Fatal(s.ListenAndServe())
}

func Client(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("redirect refused") }}
}

func Call(client *http.Client, url, token string, in, out any) error {
	method := "GET"
	var b bytes.Buffer
	if in != nil {
		method = "POST"
		if err := json.NewEncoder(&b).Encode(in); err != nil {
			return err
		}
	}
	req, err := http.NewRequest(method, url, &b)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("%s: %s", url, res.Status)
	}
	return json.NewDecoder(res.Body).Decode(out)
}
