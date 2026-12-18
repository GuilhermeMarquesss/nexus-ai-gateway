package chat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/GuilhermeMarquesss/nexus-ai-gateway/internal/breaker"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/GuilhermeMarquesss/nexus-ai-gateway/internal/auth"
)

const maxBody = 1 << 20

type request struct {
	Model    string    `json:"model"`
	Messages []message `json:"messages"`
	Options  *struct {
		Include bool `json:"include_usage"`
	} `json:"stream_options"`
	Stream json.RawMessage `json:"stream"`
}

func fail(w http.ResponseWriter, status int, code, description string, param any) {
	kind := "invalid_request_error"
	if status == 429 {
		kind = "insufficient_quota"
	}
	if status >= 500 {
		kind = "server_error"
	}
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"type": kind, "message": description, "param": param, "code": code}})
}

func (g *gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	var obs *observation
	if r.URL.Path != "/v1/usage" && r.Pattern != "/v1/usage" {
		var parent context.Context
		obs, parent = g.Metrics.begin(w, r)
		defer obs.end(parent)
		r = r.WithContext(parent)
		w = obs
	}
	account := g.clients.Lookup(auth.Bearer(r.Header))
	if account == nil {
		w.Header().Set("WWW-Authenticate", "Bearer")
		fail(w, 401, "invalid_api_key", "Invalid or missing API key.", nil)
		return
	}
	if active, _ := g.Admin.Access(account.ID(), "", ""); !active {
		fail(w, 403, "client_disabled", "Client disabled.", nil)
		return
	}
	if r.Pattern == "/v1/usage" || r.URL.Path == "/v1/usage" {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			fail(w, 405, "method_not_allowed", "Use GET.", nil)
			return
		}
		json.NewEncoder(w).Encode(account.Snapshot())
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		fail(w, 405, "method_not_allowed", "Use POST.", nil)
		return
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" || r.Header.Get("Content-Encoding") != "" {
		fail(w, 415, "unsupported_media_type", "Expected uncompressed application/json.", nil)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	var limit *http.MaxBytesError
	if errors.As(err, &limit) {
		fail(w, 413, "request_too_large", "Body exceeds 1 MiB.", nil)
		return
	}
	var in request
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err != nil || !utf8.Valid(body) || dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF {
		fail(w, 400, "invalid_request", "Expected one JSON object with supported fields.", nil)
		return
	}
	stream := string(in.Stream) == "true"
	if !stream && (in.Options != nil || (in.Stream != nil && string(in.Stream) != "false")) {
		fail(w, 400, "unsupported_stream", "Expected a boolean stream and options only with stream=true.", "stream")
		return
	}
	if !alias.MatchString(in.Model) {
		fail(w, 400, "invalid_model", "Expected a model alias.", "model")
		return
	}
	_, ok := g.routes[in.Model]
	if !ok {
		fail(w, 404, "model_not_found", "Unknown model alias.", "model")
		return
	}
	if len(in.Messages) == 0 || len(in.Messages) > 128 {
		fail(w, 400, "invalid_messages", "Expected 1 to 128 messages.", "messages")
		return
	}
	for _, m := range in.Messages {
		if (m.Role != "user" && m.Role != "system" && m.Role != "assistant") || strings.TrimSpace(m.Content) == "" {
			fail(w, 400, "invalid_message", "Expected a supported role and non-empty text.", "messages")
			return
		}
	}
	allowed, backup := g.Admin.Access(account.ID(), in.Model, g.fallbacks[in.Model])
	if !allowed {
		fail(w, 403, "model_forbidden", "Model access denied.", "model")
		return
	}
	target, finish, available := g.acquire(in.Model, backup)
	if !available {
		fail(w, 503, "provider_unavailable", "No authorized provider is available.", nil)
		return
	}
	settle, ok := account.Reserve()
	if !ok {
		finish(breaker.Canceled)
		fail(w, 429, "insufficient_quota", "Insufficient token budget.", nil)
		return
	}
	if target.circuit != g.routes[in.Model].circuit {
		obs.m.fallback.Inc()
		obs.span.AddEvent("fallback")
	}
	obs.span.AddEvent("inference_start")
	var used *usage
	defer func() {
		obs.account(used)
		if used == nil {
			settle(nil)
		} else {
			settle(&used.Total)
		}
	}()
	ctx, cancel := context.WithTimeout(r.Context(), g.Timeout)
	defer cancel()
	var out completion

	if stream {
		if serveStream(ctx, obs, target, in, &used, func(err error) { finish(outcome(ctx, err)) }) {
			return
		}
		err = errProvider
	} else {
		out, err = target.provider.complete(ctx, target.model, in.Messages)
		finish(outcome(ctx, err))
		used = out.Usage
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		w.WriteHeader(499)
		return
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		fail(w, 504, "provider_timeout", "Inference timed out.", nil)
		return
	}
	if err != nil {
		fail(w, 502, "provider_error", "Local inference failed.", nil)
		return
	}
	json.NewEncoder(w).Encode(map[string]any{
		"id": "chatcmpl-" + w.Header().Get("X-Request-ID"), "object": "chat.completion", "created": time.Now().Unix(), "model": in.Model,
		"usage":   out.Usage,
		"choices": []any{map[string]any{"index": 0, "message": out.Message, "finish_reason": out.Reason}},
	})
}
