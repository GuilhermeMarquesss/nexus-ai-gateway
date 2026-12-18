package chat

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCompatibleConfig(t *testing.T) {
	const good = "timeout: 1m\ncompatible_endpoint: http://127.0.0.1:8080\ncompatible_models:\n  other: demo\n"
	if _, err := parseConfig(strings.NewReader(good)); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		strings.Replace(good, "127.0.0.1", "example.org", 1),
		strings.Replace(good, "8080", "8090", 1),
		strings.Replace(good, "demo", "demo:cloud", 1),
		strings.Replace(good, "compatible_endpoint: http://127.0.0.1:8080\n", "", 1),
		good + "endpoint: http://ollama:11434\nmodels:\n  other: native\n",
	} {
		if _, err := parseConfig(strings.NewReader(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

const compatibleResponse = `{"id":"private","model":"private","object":"chat.completion","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`

func TestCompatibleRouting(t *testing.T) {
	native := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("unexpected native request") }))
	defer native.Close()
	compat := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in request
		want := []message{{"system", "one"}, {"user", "two"}, {"assistant", "three"}, {"user", "four"}}
		if r.Method != "POST" || r.URL.RequestURI() != "/v1/chat/completions" || r.Header.Get("Authorization") != "" || r.Header.Get("X-API-Key") != "" || json.NewDecoder(r.Body).Decode(&in) != nil || in.Model != "target" || string(in.Stream) != "false" || !reflect.DeepEqual(in.Messages, want) {
			t.Error("incorrect translation")
		}
		io.WriteString(w, compatibleResponse)
	}))
	defer compat.Close()
	g := testGateway(t, config{Timeout: 3 * time.Second, Endpoint: native.URL, Models: map[string]string{"local": "demo"}, CompatibleEndpoint: compat.URL, CompatibleModels: map[string]string{"other": "target"}})
	w := call(t.Context(), g, `{"model":"other","messages":[{"role":"system","content":"one"},{"role":"user","content":"two"},{"role":"assistant","content":"three"},{"role":"user","content":"four"}]}`)
	var out struct {
		Model   string
		Choices []struct {
			Message message
			Reason  string `json:"finish_reason"`
		}
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || strings.Contains(w.Body.String(), "private") || out.Model != "other" || len(out.Choices) != 1 || out.Choices[0].Reason != "stop" || out.Choices[0].Message.Content != "ok" {
		t.Fatal("invalid normalized response")
	}
}

func TestCompatibleErrors(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
	}{
		{429, `{"error":{"message":"private"}}`},
		{307, "private"},
		{200, `{"object":"chat.completion","choices":[]}`},
		{200, strings.Replace(compatibleResponse, "stop", "tool_calls", 1)},
		{200, strings.Replace(compatibleResponse, "assistant", "user", 1)},
		{200, strings.Replace(compatibleResponse, "index\":0", "index\":1", 1)},
		{200, `{"error":{"message":"private"},` + compatibleResponse[1:]},
	} {
		var calls atomic.Int32
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.Header().Set("Location", "/redirect")
			w.WriteHeader(tc.status)
			io.WriteString(w, tc.body)
		}))
		g := testGateway(t, config{Timeout: 3 * time.Second, CompatibleEndpoint: s.URL, CompatibleModels: map[string]string{"local": "demo"}})
		w := call(t.Context(), g, valid)
		s.Close()
		if calls.Load() != 1 || w.Code != 502 || strings.Contains(w.Body.String(), "private") || !strings.Contains(w.Body.String(), "provider_error") {
			t.Error("unexpected provider error mapping")
		}
	}
}
