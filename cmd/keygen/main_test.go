package main

import (
	"net/http"
	"os"
	"testing"

	"github.com/GuilhermeMarquesss/nexus-ai-gateway/internal/auth"
)

func TestProvision(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := create("alice", 10000); err != nil {
		t.Fatal(err)
	}
	if create("alice", 20000) == nil {
		t.Fatal("overwrote existing key")
	}
	f, err := os.Open(".nexus/clients")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	d, err := auth.ReadClients(f)
	if err != nil {
		t.Fatal(err)
	}
	key, err := os.ReadFile(".nexus/alice.key")
	if err != nil || len(key) != 64 {
		t.Fatal("missing key")
	}
	a := d.Lookup(auth.Bearer(http.Header{"Authorization": {"Bearer " + string(key)}}))
	if a == nil || a.Snapshot().Limit != 10000 {
		t.Fatal("provisioned key unavailable")
	}
}
