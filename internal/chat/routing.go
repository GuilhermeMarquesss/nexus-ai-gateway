package chat

import (
	"context"
	"errors"

	"github.com/GuilhermeMarquesss/nexus-ai-gateway/internal/breaker"
)

var (
	errRejected   = errors.New("request rejected by provider")
	errDownstream = errors.New("client write failed")
)

// Each adapter has one configured origin. Aliases for the same model
// on that adapter must not bypass an open circuit.
func (g *gateway) register(p provider, models map[string]string) {
	circuits := make(map[string]*breaker.Circuit)
	for name, model := range models {
		if circuits[model] == nil {
			circuits[model] = new(breaker.Circuit)
		}
		g.routes[name] = route{provider: p, model: model, circuit: circuits[model]}
	}
}

// Selection happens before any inference. Never retry a dispatched POST.
func (g *gateway) acquire(name string, allowBackup bool) (route, func(breaker.Outcome), bool) {
	target := g.routes[name]
	finish, ok := target.circuit.Acquire()
	if ok {
		return target, finish, true
	}
	backup, allowed := g.fallbacks[name]
	if !allowed || !allowBackup {
		return route{}, nil, false
	}
	target = g.routes[backup]
	finish, ok = target.circuit.Acquire()
	return target, finish, ok
}

func outcome(ctx context.Context, err error) breaker.Outcome {
	switch {
	case errors.Is(ctx.Err(), context.Canceled), errors.Is(err, errDownstream), errors.Is(err, errRejected):
		return breaker.Canceled
	case err != nil || ctx.Err() != nil:
		return breaker.Failure
	default:
		return breaker.Success
	}
}
