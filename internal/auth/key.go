package auth

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"strings"
)

type Credential struct {
	digest  [sha256.Size]byte
	present bool
}

// Extract removes credentials even when a public route is selected.
func Extract(h http.Header) Credential {
	values := h.Values("X-API-Key")
	h.Del("X-API-Key")
	if len(values) != 1 || values[0] == "" {
		return Credential{}
	}
	return Credential{sha256.Sum256([]byte(values[0])), true}
}

func (c Credential) Matches(expected [sha256.Size]byte) bool {
	return c.present && subtle.ConstantTimeCompare(c.digest[:], expected[:]) == 1
}

// Bearer consumes both headers and rejects ambiguous credentials.
func Bearer(h http.Header) Credential {
	values := h.Values("Authorization")
	h.Del("Authorization")
	legacy := h.Values("X-API-Key")
	h.Del("X-API-Key")
	if len(values) != 1 || len(legacy) != 0 {
		return Credential{}
	}
	scheme, token, ok := strings.Cut(values[0], " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" || len(token) > 256 || strings.ContainsAny(token, " ,\t\r\n") {
		return Credential{}
	}
	return Credential{sha256.Sum256([]byte(token)), true}
}
