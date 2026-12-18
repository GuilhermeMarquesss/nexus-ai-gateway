package auth

import (
	"crypto/sha256"
	"net/http"
	"testing"
)

func TestExtract(t *testing.T) {
	expected := sha256.Sum256([]byte("fixture"))
	for _, values := range [][]string{nil, {""}, {"wrong"}, {"fixture", "fixture"}, {"fixture"}} {
		h := http.Header{}
		for _, v := range values {
			h.Add("X-API-Key", v)
		}
		want := len(values) == 1 && values[0] == "fixture"
		if Extract(h).Matches(expected) != want || len(h.Values("X-API-Key")) != 0 {
			t.Fatal("credential validation or removal failed")
		}
	}
}
