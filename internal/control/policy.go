// Package control manages the local gateway's operator policies.
package control

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/GuilhermeMarquesss/nexus-ai-gateway/internal/auth"
)

type Model struct {
	Name     string `json:"name"`
	Adapter  string `json:"adapter"`
	Fallback string `json:"fallback,omitempty"`
	Enabled  bool   `json:"enabled"`
}

type Change struct {
	Revision *uint64  `json:"revision"`
	Kind     string   `json:"kind"`
	ID       string   `json:"id"`
	Enabled  *bool    `json:"enabled"`
	Aliases  []string `json:"aliases"`
	Limit    int64    `json:"limit_tokens,omitempty"`
}

type entry struct {
	Change
	At    time.Time `json:"at"`
	Actor string    `json:"actor"`
}

type Plane struct {
	mu       sync.RWMutex
	models   map[string]Model
	accounts map[string]*auth.Account
	policies map[string]Change
	history  []entry
	version  uint64
	digest   [32]byte
	journal  string
	failed   bool
}

func New(models map[string]Model, clients auth.Directory) *Plane {
	p := &Plane{models: models, accounts: make(map[string]*auth.Account), policies: make(map[string]Change)}
	for _, a := range clients {
		p.accounts[a.ID()] = a
	}
	return p
}

// Access checks both destinations against the same policy revision.
// An empty alias is used for the authenticated balance endpoint.
func (p *Plane) Access(id, alias, backup string) (bool, bool) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	policy, configured := p.policies[id]
	if configured && !*policy.Enabled {
		return false, false
	}
	if alias == "" {
		return true, false
	}
	allowed := func(name string) bool {
		return p.models[name].Enabled && (!configured || slices.Contains(policy.Aliases, name))
	}
	return allowed(alias), allowed(backup)
}

var (
	invalid     = errors.New("invalid administration policy")
	conflict    = errors.New("stale revision")
	unavailable = errors.New("audit unavailable")
)

// Open runs before the HTTP listeners start. Corrupt history fails closed.
func (p *Plane) Open(root string, clients auth.Directory) error {
	data, err := os.ReadFile(filepath.Join(root, "admin.sha256"))
	if err != nil {
		return err
	}
	raw, err := hex.DecodeString(strings.TrimSpace(string(data)))
	if err != nil || len(raw) != 32 {
		return invalid
	}
	p.digest = [32]byte(raw)
	if clients[p.digest] != nil {
		return invalid
	}
	dir := filepath.Join(root, "state")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	p.journal = filepath.Join(dir, "audit.jsonl")
	file, err := os.OpenFile(p.journal, os.O_CREATE|os.O_RDONLY, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	reader := bufio.NewReaderSize(file, 128<<10)
	for {
		line, err := reader.ReadSlice('\n')
		if err == io.EOF && len(line) == 0 {
			return nil
		}
		var e entry
		if err != nil || json.Unmarshal(line, &e) != nil || e.Actor != "admin" || e.At.IsZero() || p.validate(e.Change) != nil {
			return invalid
		}
		p.apply(e)
	}
}

func (p *Plane) validate(c Change) error {
	if c.Revision == nil || c.Enabled == nil {
		return invalid
	}
	if *c.Revision != p.version {
		return conflict
	}
	switch c.Kind {
	case "model":
		if _, ok := p.models[c.ID]; !ok || c.Limit != 0 || c.Aliases != nil {
			return invalid
		}
	case "client":
		if p.accounts[c.ID] == nil || c.Limit < auth.Reservation || c.Limit > 1<<53-1 || c.Aliases == nil {
			return invalid
		}
		seen := map[string]bool{}
		for _, name := range c.Aliases {
			if _, ok := p.models[name]; !ok || seen[name] {
				return invalid
			}
			seen[name] = true
		}
	default:
		return invalid
	}
	return nil
}

func (p *Plane) apply(e entry) {
	if e.Kind == "model" {
		m := p.models[e.ID]
		m.Enabled = *e.Enabled
		p.models[e.ID] = m
	} else {
		p.policies[e.ID] = e.Change
		p.accounts[e.ID].SetLimit(e.Limit)
	}
	p.version++
	p.history = append(p.history, e)
	if len(p.history) > 100 {
		p.history = p.history[1:]
	}
}

func (p *Plane) update(c Change) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.validate(c); err != nil {
		return err
	}
	if p.failed {
		return unavailable
	}
	e := entry{Change: c, At: time.Now().UTC(), Actor: "admin"}
	var data bytes.Buffer
	if json.NewEncoder(&data).Encode(e) != nil || data.Len() >= 128<<10 {
		return invalid
	}
	file, err := os.OpenFile(p.journal, os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return unavailable
	}
	_, err = file.Write(data.Bytes())
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		p.failed = true
		return unavailable
	}
	p.apply(e)
	return nil
}
