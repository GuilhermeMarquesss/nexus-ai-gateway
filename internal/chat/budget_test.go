package chat

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/GuilhermeMarquesss/nexus-ai-gateway/internal/auth"
)

func TestAccountIsolation(t *testing.T) {
	var calls atomic.Int32
	g := mock(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("forwarded key")
		}
		calls.Add(1)
		io.WriteString(w, first+final)
	})
	d, err := auth.ReadClients(strings.NewReader(fmt.Sprintf("one %x %d\ntwo %x %d", sha256.Sum256([]byte("private")), auth.Reservation, sha256.Sum256([]byte("other")), auth.Reservation)))
	if err != nil {
		t.Fatal(err)
	}
	g.clients = d
	balance := func(key string) auth.Balance {
		t.Helper()
		r := httptest.NewRequest("GET", "/v1/usage", nil)
		r.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		g.ServeHTTP(w, r)
		var b auth.Balance
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &b) != nil {
			t.Fatal("balance unavailable")
		}
		return b
	}
	w := httptest.NewRecorder()
	g.ServeHTTP(w, httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(valid)))
	if w.Code != 401 || w.Header().Get("WWW-Authenticate") != "Bearer" {
		t.Fatal("missing challenge")
	}
	if call(t.Context(), g, "{").Code != 400 || balance("private").Available != auth.Reservation {
		t.Fatal("validation charged")
	}
	w = call(t.Context(), g, streaming(false))
	if w.Code != 200 || strings.Contains(w.Body.String(), "usage") || balance("private").Used != 5 {
		t.Fatal("hidden usage not reconciled")
	}
	if call(t.Context(), g, valid).Code != 429 || calls.Load() != 1 {
		t.Fatal("insufficient balance forwarded")
	}
	if b := balance("other"); b.Available != auth.Reservation || b.Used != 0 {
		t.Fatal("cross-client charge")
	}
}

func TestInterruptedStreamRetainsReservation(t *testing.T) {
	g := mock(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, first) })
	call(t.Context(), g, streaming(false))
	for _, a := range g.clients {
		b := a.Snapshot()
		if b.Unknown != auth.Reservation || b.Reserved != 0 || b.Used != 0 {
			t.Fatal(b)
		}
	}
}
