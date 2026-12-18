package httpx

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAccessLog(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	h := AccessLog(logger, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Request-ID") != w.Header().Get("X-Request-ID") {
			t.Error("request ID mismatch")
		}
		w.WriteHeader(422)
		w.Write([]byte("sensitive response"))
	}))
	r := httptest.NewRequest("POST", "/sensitive?text=sensitive", strings.NewReader("sensitive prompt"))
	r.Header.Set("Authorization", "Bearer sensitive")
	r.Header.Set("X-Request-ID", "sensitive")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	var entry struct {
		ID     string `json:"request_id"`
		Status int
	}
	if err := json.Unmarshal(logs.Bytes(), &entry); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(logs.String(), "sensitive") || len(entry.ID) != 32 || entry.ID != w.Header().Get("X-Request-ID") || entry.Status != 422 {
		t.Fatal("invalid access log")
	}
}
