package control

import (
	"embed"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"slices"

	"github.com/GuilhermeMarquesss/nexus-ai-gateway/internal/auth"
)

//go:embed web/*
var assets embed.FS

type clientView struct {
	auth.Balance
	Enabled bool     `json:"enabled"`
	Aliases []string `json:"aliases"`
}

func (p *Plane) snapshot() any {
	p.mu.RLock()
	defer p.mu.RUnlock()
	clients := make(map[string]clientView)
	models := make(map[string]Model)
	names := make([]string, 0, len(p.models))
	for name, m := range p.models {
		models[name] = m
		names = append(names, name)
	}
	slices.Sort(names)
	for id, a := range p.accounts {
		view := clientView{a.Snapshot(), true, names}
		if policy, ok := p.policies[id]; ok {
			view.Enabled = *policy.Enabled
			view.Aliases = policy.Aliases
		}
		clients[id] = view
	}
	return map[string]any{"revision": p.version, "models": models, "clients": clients, "audit": slices.Clone(p.history)}
}

func (p *Plane) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	if r.URL.Path != "/admin/api" {
		name, ok := map[string]string{"/admin/": "index.html", "/admin/app.js": "app.js", "/admin/style.css": "style.css"}[r.URL.Path]
		if !ok || r.Method != "GET" {
			http.NotFound(w, r)
			return
		}
		data, _ := assets.ReadFile("web/" + name)
		w.Header().Set("Content-Type", map[string]string{"index.html": "text/html; charset=utf-8", "style.css": "text/css", "app.js": "text/javascript"}[name])
		w.Write(data)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	reject := func(status int, code string) {
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(map[string]string{"error": code})
	}
	if p.journal == "" || !auth.Bearer(r.Header).Matches(p.digest) {
		w.Header().Set("WWW-Authenticate", "Bearer")
		reject(401, "unauthorized")
		return
	}
	switch r.Method {
	case "GET":
	case "PUT":
		media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || media != "application/json" {
			reject(415, "expected_json")
			return
		}
		var change Change
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
		dec.DisallowUnknownFields()
		if dec.Decode(&change) != nil || dec.Decode(new(any)) != io.EOF {
			reject(400, "invalid_request")
			return
		}
		switch p.update(change) {
		case nil:
		case conflict:
			reject(409, "stale_revision")
			return
		case invalid:
			reject(400, "invalid_policy")
			return
		default:
			reject(503, "audit_unavailable")
			return
		}
	default:
		w.Header().Set("Allow", "GET, PUT")
		reject(405, "method_not_allowed")
		return
	}
	json.NewEncoder(w).Encode(p.snapshot())
}
