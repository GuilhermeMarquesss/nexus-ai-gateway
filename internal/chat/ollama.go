package chat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"unicode/utf8"
)

const maxResponse = 4 << 20

var errProvider = errors.New("invalid provider response")

type gateway struct {
	config
	client *http.Client
}

func newGateway(c config) *gateway {
	// Never forward inference to an environment proxy or redirect target.
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	tr.DisableCompression = true
	return &gateway{c, &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

type result struct {
	Message message         `json:"message"`
	Done    bool            `json:"done"`
	Reason  string          `json:"done_reason"`
	Error   json.RawMessage `json:"error"`
}

func (g *gateway) complete(ctx context.Context, model string, messages []message) (result, error) {
	body, err := json.Marshal(map[string]any{"model": model, "messages": messages, "stream": false})
	if err != nil {
		return result{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.Endpoint+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return result{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := g.client.Do(req)
	if err != nil {
		return result{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return result{}, errProvider
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
	var out result
	if err != nil || len(data) > maxResponse || !utf8.Valid(data) || json.Unmarshal(data, &out) != nil || !out.Done || out.Error != nil || out.Message.Role != "assistant" || out.Message.Content == "" {
		return result{}, errProvider
	}
	switch out.Reason {
	case "":
		out.Reason = "stop"
	case "stop", "length":
	default:
		return result{}, errProvider
	}
	return out, nil
}
