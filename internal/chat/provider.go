package chat

import (
	"context"
	"errors"
	"time"

	"github.com/GuilhermeMarquesss/nexus-ai-gateway/internal/auth"
)

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type completion struct {
	Message message
	Reason  string
	Usage   *usage
}

var errProvider = errors.New("invalid provider response")

type provider interface {
	stream(context.Context, string, []message, bool, func(string) error) (completion, error)
	complete(context.Context, string, []message) (completion, error)
}

type route struct {
	provider provider
	model    string
}

type gateway struct {
	clients auth.Directory
	Timeout time.Duration
	routes  map[string]route
}

func newGateway(c config, clients auth.Directory) *gateway {
	client := newClient()
	g := &gateway{clients: clients, Timeout: c.Timeout, routes: make(map[string]route)}
	native := ollama{upstream{client, c.Endpoint + "/api/chat"}}
	compatible := openAICompatible{upstream{client, c.CompatibleEndpoint + "/v1/chat/completions"}}
	for name, model := range c.Models {
		g.routes[name] = route{native, model}
	}
	for name, model := range c.CompatibleModels {
		g.routes[name] = route{compatible, model}
	}
	return g
}

func validate(m message, reason string, counts *usage) (completion, error) {
	if m.Role != "assistant" || m.Content == "" || (reason != "stop" && reason != "length") {
		return completion{}, errProvider
	}
	return completion{m, reason, counts}, nil
}

type usage struct {
	Prompt     int64 `json:"prompt_tokens"`
	Completion int64 `json:"completion_tokens"`
	Total      int64 `json:"total_tokens"`
}

type reportedUsage struct {
	Prompt     *int64 `json:"prompt_tokens"`
	Completion *int64 `json:"completion_tokens"`
	Total      *int64 `json:"total_tokens"`
}

// Missing or inconsistent counters are unavailable, never estimated.
func (r reportedUsage) counts() *usage {
	if r.Prompt == nil || r.Completion == nil {
		return nil
	}
	p, c := *r.Prompt, *r.Completion
	if p < 0 || c < 0 || p+c < 0 || (r.Total != nil && *r.Total != p+c) {
		return nil
	}
	return &usage{p, c, p + c}
}
