package chat

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/GuilhermeMarquesss/nexus-ai-gateway/internal/auth"
)

const maxResponse = 4 << 20

type upstream struct {
	client *http.Client
	url    string
}

func newClient() *http.Client {
	// Never forward inference to an environment proxy or redirect target.
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	tr.DisableCompression = true
	return &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (g upstream) post(ctx context.Context, model string, messages []message) ([]byte, error) {
	body, err := g.open(ctx, model, messages, false, false)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, maxResponse+1))
	if err != nil || len(data) > maxResponse || !utf8.Valid(data) {
		return nil, errProvider
	}
	return data, nil
}

func (g upstream) open(ctx context.Context, model string, messages []message, stream, include bool) (io.ReadCloser, error) {
	payload := map[string]any{"model": model, "messages": messages, "stream": stream}
	if strings.HasSuffix(g.url, "/api/chat") {
		payload["options"] = map[string]int{"num_ctx": auth.ContextTokens, "num_predict": auth.OutputTokens}
	} else {
		payload["max_tokens"] = auth.OutputTokens
	}
	if include {
		payload["stream_options"] = map[string]bool{"include_usage": true}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := g.client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		if res.StatusCode >= 400 && res.StatusCode < 500 && res.StatusCode != http.StatusTooManyRequests && res.StatusCode != http.StatusRequestTimeout {
			return nil, errRejected
		}
		return nil, errProvider
	}
	return res.Body, nil
}
