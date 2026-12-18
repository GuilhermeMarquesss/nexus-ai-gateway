package chat

import (
	"context"
	"errors"
	"time"
)

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type completion struct {
	Message message
	Reason  string
}

var errProvider = errors.New("invalid provider response")

type provider interface {
	complete(context.Context, string, []message) (completion, error)
}

type route struct {
	provider provider
	model    string
}

type gateway struct {
	Timeout time.Duration
	routes  map[string]route
}

func newGateway(c config) *gateway {
	client := newClient()
	g := &gateway{Timeout: c.Timeout, routes: make(map[string]route)}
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

func validate(m message, reason string) (completion, error) {
	if m.Role != "assistant" || m.Content == "" || (reason != "stop" && reason != "length") {
		return completion{}, errProvider
	}
	return completion{m, reason}, nil
}
