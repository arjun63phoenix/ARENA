package wire

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDeviceScope(t *testing.T) {
	h := Auth("op", http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), "dev")
	check := func(token, method, path string, want int) {
		t.Helper()
		r := httptest.NewRequest(method, path, nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("%s %s %s: got %d, want %d", token, method, path, w.Code, want)
		}
	}
	check("op", "POST", "/heal", 200)
	check("dev", "GET", "/status", 200)
	check("dev", "POST", "/run", 200)
	check("dev", "POST", "/heal", 401)
	check("dev", "GET", "/result", 401)
	check("bad", "GET", "/status", 401)
}
