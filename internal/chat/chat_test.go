package chat

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/GuilhermeMarquesss/nexus-ai-gateway/internal/httpx"

	"github.com/GuilhermeMarquesss/nexus-ai-gateway/internal/auth"
)

const valid = `{"model":"local","messages":[{"role":"user","content":"private prompt"}]}`

func TestConfig(t *testing.T) {
	const good = "endpoint: http://127.0.0.1:11434\ntimeout: 2m\nmodels:\n  local: demo:1b\n"
	for _, file := range []string{"../../models.yaml", "../../models.compose.yaml"} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := parseConfig(bytes.NewReader(data)); err != nil {
			t.Fatal(err)
		}
	}
	for _, bad := range []string{good + "  numeric: 123", good + "  flag: false", good + "unknown: true", good + "---\n{}", good + "  local: duplicate", good + "  bad: foo:cloud", good + "  bad: http://example.org", strings.ReplaceAll(good, "2m", "0s"), strings.ReplaceAll(good, "127.0.0.1", "example.org"), strings.ReplaceAll(good, "11434", "11434/path"), strings.ReplaceAll(good, "local: demo:1b", "{}")} {
		if _, err := parseConfig(strings.NewReader(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func testGateway(t *testing.T, c config) *gateway {
	t.Helper()
	d, err := auth.ReadClients(strings.NewReader(fmt.Sprintf("client %x 100000", sha256.Sum256([]byte("private")))))
	if err != nil {
		t.Fatal(err)
	}
	return newGateway(c, d)
}
func mock(t *testing.T, h http.HandlerFunc) *gateway {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	return testGateway(t, config{Endpoint: s.URL, Timeout: 3 * time.Second, Models: map[string]string{"local": "demo:1b"}})
}

func call(ctx context.Context, h http.Handler, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequestWithContext(ctx, "POST", "/v1/chat/completions", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json; charset=utf-8")
	r.Header.Set("Authorization", "Bearer private")

	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestValidation(t *testing.T) {
	g := mock(t, func(http.ResponseWriter, *http.Request) { t.Error("unexpected inference") })
	for _, tc := range []struct {
		body   string
		status int
	}{
		{"{", 400}, {valid + "{}", 400}, {strings.Repeat(" ", maxBody+1), 413},
		{strings.Replace(valid, "local", "other", 1), 404},
		{strings.Replace(valid, "local", "http://localhost", 1), 400},
		{strings.Replace(valid, "user", "tool", 1), 400},
		{strings.Replace(valid, "private prompt", " ", 1), 400},
		{`{"model":"local","messages":[]}`, 400},
		{`{"stream":"true",` + valid[1:], 400},
		{`{"endpoint":"private",` + valid[1:], 400},
	} {
		w := call(t.Context(), g, tc.body)
		var e struct{ Error struct{ Code string } }
		if w.Code != tc.status || json.Unmarshal(w.Body.Bytes(), &e) != nil || e.Error.Code == "" || strings.Contains(w.Body.String(), "private") {
			t.Errorf("invalid response: %d %s", w.Code, w.Body)
		}
	}
	for method, status := range map[string]int{"GET": 405, "POST": 415} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, "/", nil)
		r.Header.Set("Authorization", "Bearer private")
		g.ServeHTTP(w, r)
		if w.Code != status {
			t.Error(w.Code)
		}
	}
}

func TestCompletion(t *testing.T) {
	g := mock(t, func(w http.ResponseWriter, r *http.Request) {
		var in request
		if r.Method != "POST" || r.URL.RequestURI() != "/api/chat" || r.Header.Get("Authorization") != "" || r.Header.Get("X-API-Key") != "" || json.NewDecoder(r.Body).Decode(&in) != nil || in.Model != "demo:1b" || string(in.Stream) != "false" || len(in.Messages) != 1 || in.Messages[0] != (message{"user", "private prompt"}) {
			t.Error("invalid upstream request")
		}
		io.WriteString(w, `{"done":true,"done_reason":"length","message":{"role":"assistant","content":"private answer"}}`)
	})
	var logs bytes.Buffer
	w := call(t.Context(), httpx.AccessLog(slog.New(slog.NewJSONHandler(&logs, nil)), g), valid)
	var out struct {
		ID, Model, Object string
		Created           int64
		Choices           []struct {
			Message message
			Reason  string `json:"finish_reason"`
		}
	}
	id := w.Header().Get("X-Request-ID")
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || out.ID != "chatcmpl-"+id || len(id) != 32 || out.Model != "local" || out.Object != "chat.completion" || out.Created <= 0 || len(out.Choices) != 1 || out.Choices[0].Reason != "length" || out.Choices[0].Message.Content != "private answer" || strings.Contains(logs.String(), "private") || !strings.Contains(logs.String(), id) {
		t.Fatal("invalid completion or access log")
	}
}

func TestProviderFailure(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
	}{{307, ""}, {503, "private"}, {200, "{"}, {200, `{"done":false}`}, {200, strings.Repeat(" ", maxResponse+1)}} {
		var calls atomic.Int32
		g := mock(t, func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.Header().Set("Location", "/redirect")
			w.WriteHeader(tc.status)
			io.WriteString(w, tc.body)
		})
		w := call(t.Context(), g, valid)
		if calls.Load() != 1 || w.Code != 502 || strings.Contains(w.Body.String(), "private") {
			t.Error("retry, redirect or unsafe error")
		}
	}
}

func TestCancellation(t *testing.T) {
	for _, status := range []int{499, 504} {
		started, stopped := make(chan struct{}), make(chan struct{})
		g := mock(t, func(w http.ResponseWriter, r *http.Request) {
			io.Copy(io.Discard, r.Body)
			close(started)
			select {
			case <-r.Context().Done():
				close(stopped)
			case <-time.After(5 * time.Second):
			}
		})
		ctx, cancel := context.WithCancel(t.Context())
		if status == 504 {
			g.Timeout = 500 * time.Millisecond
		}
		done := make(chan int, 1)
		go func() { done <- call(ctx, g, valid).Code }()
		select {
		case <-started:
		case <-time.After(3 * time.Second):
			cancel()
			t.Fatal("provider did not start")
		}
		if status == 499 {
			cancel()
		}
		got := <-done
		cancel()
		if got != status {
			t.Errorf("got %d", got)
		}
		select {
		case <-stopped:
		case <-time.After(3 * time.Second):
			t.Fatal("provider still running")
		}
	}
}
