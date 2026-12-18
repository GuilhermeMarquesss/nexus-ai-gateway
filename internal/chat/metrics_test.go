package chat

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTelemetry(t *testing.T) {
	for _, tc := range []struct {
		body string
		want []string
	}{
		{first + strings.Replace(final, `"eval_count":2`, `"eval_count":2,"eval_duration":500000000`, 1), []string{
			`nexus_chat_requests_total{outcome="ok",status="200"} 1`,
			`nexus_chat_tokens_total{direction="output"} 2`,
			`nexus_chat_generation_tokens_per_second_sum 4`,
			`nexus_chat_first_text_seconds_count 1`,
		}},
		{first, []string{`nexus_chat_requests_total{outcome="interrupted",status="200"} 1`, `nexus_chat_unconfirmed_total 1`}},
		{"not-json", []string{`nexus_chat_requests_total{outcome="error",status="502"} 1`, `nexus_chat_first_text_seconds_count 0`}},
	} {
		g := mock(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, tc.body) })
		call(t.Context(), g, streaming(false))
		call(t.Context(), g, strings.Replace(valid, "local", "sensitive-alias", 1))
		w := httptest.NewRecorder()
		g.Metrics.ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
		data := w.Body.String()
		for _, want := range append(tc.want, `nexus_chat_requests_total{outcome="rejected",status="404"} 1`, "nexus_chat_active 0", "nexus_chat_duration_seconds_count 2") {
			if !strings.Contains(data, want+"\n") {
				t.Errorf("missing %q", want)
			}
		}
		for _, secret := range []string{"private", "sensitive-alias", "hello", "demo:1b"} {
			if strings.Contains(data, secret) {
				t.Error("sensitive metric")
			}
		}
	}
}
