package chat

import (
	"context"
	"errors"
	"time"

	"github.com/GuilhermeMarquesss/nexus-ai-gateway/internal/auth"
	"github.com/GuilhermeMarquesss/nexus-ai-gateway/internal/breaker"
	"github.com/GuilhermeMarquesss/nexus-ai-gateway/internal/control"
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
	circuit  *breaker.Circuit
	provider provider
	model    string
}

type gateway struct {
	Metrics   *Metrics
	Admin     *control.Plane
	fallbacks map[string]string
	clients   auth.Directory
	Timeout   time.Duration
	routes    map[string]route
}

func newGateway(c config, clients auth.Directory) *gateway {
	client := newClient()
	g := &gateway{Metrics: newMetrics(), fallbacks: c.Fallbacks, clients: clients, Timeout: c.Timeout, routes: make(map[string]route)}
	native := ollama{upstream{client, c.Endpoint + "/api/chat"}}
	compatible := openAICompatible{upstream{client, c.CompatibleEndpoint + "/v1/chat/completions"}}
	g.register(native, c.Models)
	g.register(compatible, c.CompatibleModels)
	models := map[string]control.Model{}
	for name, target := range g.routes {
		adapter := "ollama"
		if _, ok := c.CompatibleModels[name]; ok {
			adapter = "compatible"
		}
		models[name] = control.Model{Name: target.model, Adapter: adapter, Fallback: c.Fallbacks[name], Enabled: true}
	}
	g.Admin = control.New(models, clients)
	return g
}

func validate(m message, reason string, counts *usage) (completion, error) {
	if m.Role != "assistant" || m.Content == "" || (reason != "stop" && reason != "length") {
		return completion{}, errProvider
	}
	return completion{m, reason, counts}, nil
}

type usage struct {
	evalNanos  int64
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
	return &usage{Prompt: p, Completion: c, Total: p + c}
}
