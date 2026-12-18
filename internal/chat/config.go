package chat

import (
	"bytes"
	"errors"
	"io"

	"os"
	"regexp"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/GuilhermeMarquesss/nexus-ai-gateway/internal/auth"
)

type config struct {
	Fallbacks          map[string]string `yaml:"fallbacks"`
	CompatibleEndpoint string            `yaml:"compatible_endpoint"`
	CompatibleModels   map[string]string `yaml:"compatible_models"`
	Endpoint           string            `yaml:"endpoint"`
	Timeout            time.Duration     `yaml:"timeout"`
	Models             map[string]string `yaml:"models"`
}

var alias = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$")
var modelName = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}(:[A-Za-z0-9][A-Za-z0-9_.-]{0,63})?$")

func Load(path string) (*gateway, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	c, err := parseConfig(f)
	if err != nil {
		return nil, err
	}
	clients, err := os.Open(".nexus/clients")
	if err != nil {
		return nil, err
	}
	defer clients.Close()
	d, err := auth.ReadClients(clients)
	if err != nil {
		return nil, err
	}
	g := newGateway(c, d)
	if err := g.Admin.Open(".nexus", d); err != nil {
		return nil, err
	}
	return g, nil
}

func parseConfig(r io.Reader) (config, error) {
	var c config
	invalid := errors.New("invalid chat configuration")
	data, err := io.ReadAll(io.LimitReader(r, 65537))
	if err != nil || len(data) > 65536 {
		return config{}, invalid
	}
	// YAML normally coerces numbers and booleans into Go strings.
	var doc yaml.Node
	if yaml.Unmarshal(data, &doc) != nil || !stringMapping(&doc, 0) {
		return config{}, invalid
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if dec.Decode(&c) != nil || dec.Decode(new(any)) != io.EOF || len(c.Models)+len(c.CompatibleModels) == 0 || c.Timeout <= 0 || c.Timeout > 10*time.Minute {
		return config{}, invalid
	}
	if len(c.Models) > 0 || c.Endpoint != "" {
		switch c.Endpoint {
		case "http://127.0.0.1:11434", "http://ollama:11434":
		default:
			return config{}, invalid
		}
	}
	if len(c.CompatibleModels) > 0 || c.CompatibleEndpoint != "" {
		switch c.CompatibleEndpoint {
		case "http://127.0.0.1:11434", "http://ollama:11434", "http://127.0.0.1:8080", "http://llama:8080":
		default:
			return config{}, invalid
		}
	}
	for name := range c.CompatibleModels {
		if _, exists := c.Models[name]; exists {
			return config{}, invalid
		}
	}
	for _, models := range []map[string]string{c.Models, c.CompatibleModels} {
		for name, model := range models {
			if !alias.MatchString(name) || !modelName.MatchString(model) || strings.HasSuffix(strings.ToLower(model), "cloud") {
				return config{}, invalid
			}
		}
	}
	// Only direct, explicit alias pairs may cross a provider boundary.
	for from, to := range c.Fallbacks {
		_, chained := c.Fallbacks[to]
		native := c.Models[from]
		compat := c.CompatibleModels[from]
		if chained || (native == "" && compat == "") || (c.Models[to] == "" && c.CompatibleModels[to] == "") ||
			(native != "" && native == c.Models[to]) || (compat != "" && compat == c.CompatibleModels[to]) {
			return config{}, invalid
		}
	}
	return c, nil
}

func stringMapping(n *yaml.Node, depth int) bool {
	if depth > 3 || n.Anchor != "" {
		return false
	}
	switch n.Kind {
	case yaml.ScalarNode:
		return n.ShortTag() == "!!str"
	case yaml.DocumentNode, yaml.MappingNode:
		for _, child := range n.Content {
			if !stringMapping(child, depth+1) {
				return false
			}
		}
		return true
	default:
		return false
	}
}
