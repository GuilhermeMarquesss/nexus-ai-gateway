package chat

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/GuilhermeMarquesss/nexus-ai-gateway/internal/auth"
	"github.com/GuilhermeMarquesss/nexus-ai-gateway/internal/breaker"
)

func TestFallbackPolicy(t *testing.T) {
	const base = "endpoint: http://ollama:11434\ntimeout: 2m\nmodels:\n  a: demo\n  b: other\n  copy: demo\nfallbacks:\n"
	if _, err := parseConfig(strings.NewReader(base + "  a: b")); err != nil {
		t.Fatal(err)
	}
	for _, policy := range []string{"a: a", "a: copy", "a: unknown", "missing: b", "a: b\n  b: a", "a: b\n  b: copy", "a: http://example.org", "a: b\n  a: copy"} {
		if _, err := parseConfig(strings.NewReader(base + "  " + policy)); err == nil {
			t.Errorf("accepted %q", policy)
		}
	}
}

func TestFallbackAdmission(t *testing.T) {
	var primary, backup atomic.Int32
	native := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		primary.Add(1)
		w.WriteHeader(503)
	}))
	defer native.Close()
	compatible := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in request
		if r.Header.Get("Authorization") != "" || json.NewDecoder(r.Body).Decode(&in) != nil || in.Model != "alternative" {
			t.Error("invalid backup request")
		}
		if backup.Add(1) > 1 {
			w.WriteHeader(503)
			return
		}
		io.WriteString(w, strings.Replace(compatibleResponse, "{", `{"usage":{"prompt_tokens":3,"completion_tokens":2},`, 1))
	}))
	defer compatible.Close()
	g := testGateway(t, config{Timeout: 3 * time.Second, Endpoint: native.URL, CompatibleEndpoint: compatible.URL, Models: map[string]string{"local": "demo", "restricted": "demo"}, CompatibleModels: map[string]string{"backup": "alternative"}, Fallbacks: map[string]string{"local": "backup"}})
	for range 3 {
		if call(t.Context(), g, valid).Code != 502 || backup.Load() != 0 {
			t.Fatal("replayed inference")
		}
	}
	if call(t.Context(), g, strings.Replace(valid, "local", "restricted", 1)).Code != 503 {
		t.Fatal("bypassed policy")
	}
	w := call(t.Context(), g, valid)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"model":"local"`) || primary.Load() != 3 || backup.Load() != 1 {
		t.Fatal("fallback not selected")
	}
	for _, a := range g.clients {
		if b := a.Snapshot(); b.Used != 5 || b.Unknown != 3*auth.Reservation || b.Reserved != 0 {
			t.Fatal(b)
		}
	}
	for range 3 {
		if call(t.Context(), g, valid).Code != 502 {
			t.Fatal("unexpected backup status")
		}
	}
	for _, a := range g.clients {
		before := a.Snapshot()
		if call(t.Context(), g, valid).Code != 503 || a.Snapshot() != before || primary.Load() != 3 || backup.Load() != 4 {
			t.Fatal("unavailable routes consumed budget or sent request")
		}
	}
}

func TestBrokenStreamIsNeverReplayed(t *testing.T) {
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in request
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			t.Error("invalid request")
		}
		calls.Add(1)
		io.WriteString(w, first)
		if in.Model == "backup" {
			io.WriteString(w, final)
		}
	}))
	defer s.Close()
	g := testGateway(t, config{Timeout: 3 * time.Second, Endpoint: s.URL, Models: map[string]string{"local": "primary", "other": "backup"}, Fallbacks: map[string]string{"local": "other"}})
	for i := 1; i <= 4; i++ {
		w := call(t.Context(), g, streaming(true))
		if int(calls.Load()) != i || strings.Contains(w.Body.String(), "[DONE]") != (i == 4) || strings.Contains(w.Body.String(), "provider_error") != (i < 4) {
			t.Fatal("invalid stream routing")
		}
	}
}

func TestCircuitClassification(t *testing.T) {
	g := mock(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(400) })
	for range 5 {
		if call(t.Context(), g, valid).Code != 502 {
			t.Fatal("request rejection tripped circuit")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if outcome(ctx, errProvider) != breaker.Canceled || outcome(t.Context(), errDownstream) != breaker.Canceled || outcome(t.Context(), errProvider) != breaker.Failure || outcome(t.Context(), nil) != breaker.Success {
		t.Fatal("incorrect circuit outcome")
	}
}
