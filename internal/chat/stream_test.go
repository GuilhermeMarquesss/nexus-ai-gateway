package chat

import (
	"bufio"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/GuilhermeMarquesss/nexus-ai-gateway/internal/httpx"
)

const first = `{"message":{"role":"assistant","content":"hello"},"done":false}` + "\n"
const final = `{"message":{"role":"assistant","content":"!"},"done":true,"prompt_eval_count":3,"eval_count":2}` + "\n"

func streaming(include bool) string {
	opts := ""
	if include {
		opts = `"stream_options":{"include_usage":true},`
	}
	return `{"stream":true,` + opts + valid[1:]
}

func TestStreaming(t *testing.T) {
	for _, tc := range []struct {
		body    string
		include bool
		status  int
		ends    bool
	}{
		{first + final, true, 200, true},
		{first + final, false, 200, true},
		{first, true, 200, false},
		{first + `{"error":"private"}`, false, 200, false},
		{"private", false, 502, false},
		{strings.Repeat("x", maxEvent+1), false, 502, false},
	} {
		g := mock(t, func(w http.ResponseWriter, r *http.Request) {
			var in request
			if json.NewDecoder(r.Body).Decode(&in) != nil || string(in.Stream) != "true" || in.Options != nil {
				t.Error("invalid native options")
			}
			io.WriteString(w, tc.body)
		})
		w := call(t.Context(), g, streaming(tc.include))
		body := w.Body.String()
		if w.Code != tc.status || strings.Contains(body, "private") || strings.HasSuffix(body, "data: [DONE]\n\n") != tc.ends {
			t.Fatal("invalid stream termination")
		}
		if !tc.ends && !strings.Contains(body, "provider_error") {
			t.Error("missing error")
		}
		if tc.ends && (!w.Flushed || !strings.Contains(body, `"finish_reason":"stop"`) || !strings.Contains(body, `"content":"!"`) || strings.Contains(body, `"total_tokens":5`) != tc.include) {
			t.Error("invalid events")
		}
	}
}

func TestCompatibleStream(t *testing.T) {
	const events = ": ping\r\n\r\n" + `data: {"object":"chat.completion.chunk","choices":[{"index":0,"delta":{"content":"hello"}}]}

data: {"object":"chat.completion.chunk","choices":[{"index":0,"delta":{},"finish_reason":"length"}]}

data: {"object":"chat.completion.chunk","choices":[],"usage":{"prompt_tokens":4,"completion_tokens":1,"total_tokens":5}}

`
	for _, end := range []string{"data: [DONE]\r\n\r\n", ""} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var in request
			if json.NewDecoder(r.Body).Decode(&in) != nil || in.Options == nil || !in.Options.Include {
				t.Error("missing usage option")
			}
			io.WriteString(w, events+end)
		}))
		g := testGateway(t, config{Timeout: 3 * time.Second, CompatibleEndpoint: s.URL, CompatibleModels: map[string]string{"local": "demo"}})
		w := call(t.Context(), g, streaming(true))
		s.Close()
		got := w.Body.String()
		if end == "" {
			if strings.Contains(got, "[DONE]") || !strings.Contains(got, "provider_error") {
				t.Error("accepted truncated SSE")
			}
		} else if !strings.Contains(got, `"finish_reason":"length"`) || !strings.Contains(got, `"total_tokens":5`) || !strings.Contains(got, `"choices":[]`) {
			t.Error("invalid compatible stream")
		}
	}
}

func TestFlushAndDisconnect(t *testing.T) {
	stopped := make(chan struct{})
	g := mock(t, func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		io.WriteString(w, first)
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
			close(stopped)
		case <-time.After(5 * time.Second):
		}
	})
	server := httptest.NewServer(httpx.AccessLog(slog.New(slog.NewJSONHandler(io.Discard, nil)), g))
	defer server.Close()
	client := http.Client{Timeout: 2 * time.Second}
	req, err := http.NewRequest("POST", server.URL, strings.NewReader(streaming(false)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer private")
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(res.Body).ReadString('\n')
	res.Body.Close()
	if err != nil || !strings.Contains(line, "hello") || !strings.Contains(line, "chatcmpl-"+res.Header.Get("X-Request-ID")) || res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatal("missing incremental chunk")
	}
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("upstream not canceled")
	}
}

func TestReportedUsage(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want bool
	}{
		{`{"prompt_tokens":3,"completion_tokens":0}`, true},
		{`{"prompt_tokens":3}`, false},
		{`{"prompt_tokens":3,"completion_tokens":-1}`, false},
		{`{"prompt_tokens":3,"completion_tokens":2,"total_tokens":4}`, false},
		{`{"prompt_tokens":9223372036854775807,"completion_tokens":2}`, false},
	} {
		var r reportedUsage
		if json.Unmarshal([]byte(tc.raw), &r) != nil || (r.counts() != nil) != tc.want {
			t.Error("invalid token accounting")
		}
	}
	for _, input := range []string{`{"stream_options":{"include_usage":true},` + valid[1:], `{"stream":null,` + valid[1:]} {
		g := mock(t, func(http.ResponseWriter, *http.Request) { t.Error("unexpected inference") })
		if call(t.Context(), g, input).Code != 400 {
			t.Error("invalid options accepted")
		}
	}
}
