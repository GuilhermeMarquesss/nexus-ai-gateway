package control

import (
	"crypto/sha256"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/GuilhermeMarquesss/nexus-ai-gateway/internal/auth"
)

func fixture(t *testing.T, root string) (*Plane, *auth.Account) {
	t.Helper()
	clients, err := auth.ReadClients(strings.NewReader(fmt.Sprintf("alice %x 50000", sha256.Sum256([]byte("customer")))))
	if err != nil {
		t.Fatal(err)
	}
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte("operator")))
	if err := os.WriteFile(filepath.Join(root, "admin.sha256"), []byte(hash), 0600); err != nil {
		t.Fatal(err)
	}
	p := New(map[string]Model{"primary": {Enabled: true}, "backup": {Enabled: true}}, clients)
	if err := p.Open(root, clients); err != nil {
		t.Fatal(err)
	}
	return p, p.accounts["alice"]
}

func send(p *Plane, method, key, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "/admin/api", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+key)
	w := httptest.NewRecorder()
	p.ServeHTTP(w, r)
	return w
}

const change = `{"revision":0,"kind":"client","id":"alice","enabled":true,"aliases":["primary"],"limit_tokens":5000}`

func TestPolicyLifecycle(t *testing.T) {
	root := t.TempDir()
	p, a := fixture(t, root)
	if send(p, "GET", "customer", "").Code != 401 || send(p, "PUT", "customer", change).Code != 401 {
		t.Fatal("customer authorized")
	}
	settle, ok := a.Reserve()
	if !ok {
		t.Fatal("reserve")
	}
	if send(p, "PUT", "operator", change).Code != 200 || a.Snapshot().Available != 5000-auth.Reservation {
		t.Fatal("outstanding hold lost")
	}
	cost := int64(50)
	settle(&cost)
	if a.Snapshot().Available != 4950 {
		t.Fatal("settlement lost")
	}
	if send(p, "PUT", "operator", change).Code != 409 {
		t.Fatal("stale write")
	}
	if allowed, backup := p.Access("alice", "primary", "backup"); !allowed || backup {
		t.Fatal("fallback permission")
	}
	if send(p, "PUT", "operator", `{"revision":1,"kind":"model","id":"primary","enabled":false}`).Code != 200 {
		t.Fatal("model")
	}
	restored, b := fixture(t, root)
	if ok, _ := restored.Access("alice", "primary", ""); ok || b.Snapshot().Limit != 5000 || restored.version != 2 {
		t.Fatal("replay")
	}
	data, err := os.ReadFile(p.journal)
	if err != nil || strings.Contains(string(data), "operator") || strings.Contains(string(data), "customer") {
		t.Fatal("audit leaked credentials")
	}
	if err := os.WriteFile(p.journal, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if New(nil, nil).Open(root, nil) == nil {
		t.Fatal("accepted truncated audit")
	}
}

func TestConcurrentRevision(t *testing.T) {
	p, _ := fixture(t, t.TempDir())
	var wg sync.WaitGroup
	results := make(chan int, 12)
	for range 12 {
		wg.Go(func() { results <- send(p, "PUT", "operator", change).Code })
	}
	wg.Wait()
	close(results)
	counts := map[int]int{}
	for code := range results {
		counts[code]++
	}
	if counts[200] != 1 || counts[409] != 11 {
		t.Fatal(counts)
	}
}

func TestInvalidOrUnavailable(t *testing.T) {
	p, a := fixture(t, t.TempDir())
	for _, bad := range []string{strings.Replace(change, "primary", "missing", 1), strings.Replace(change, "5000", "1", 1), change + "{}", strings.Replace(change, "aliases", "unknown", 1)} {
		if send(p, "PUT", "operator", bad).Code != 400 {
			t.Fatal("invalid policy accepted")
		}
	}
	p.journal = filepath.Join(t.TempDir(), "missing", "audit")
	if send(p, "PUT", "operator", change).Code != 503 || p.version != 0 || a.Snapshot().Limit != 50000 {
		t.Fatal("unaudited change")
	}
}
