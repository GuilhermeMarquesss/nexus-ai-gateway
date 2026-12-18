package auth

import (
	"crypto/sha256"
	"fmt"
	"math"
	"net/http"
	"strings"
	"sync"
	"testing"
)

func TestClientDirectory(t *testing.T) {
	row := fmt.Sprintf("alice %x 10000", sha256.Sum256([]byte("test")))
	for _, bad := range []string{"", "alice invalid 10000", row + "\n" + row, row + "\n" + strings.Replace(row, "alice", "bob", 1), strings.Replace(row, "10000", "-1", 1), row + " extra"} {
		if _, err := ReadClients(strings.NewReader(bad)); err == nil {
			t.Error("accepted invalid client")
		}
	}
	d, err := ReadClients(strings.NewReader(row))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		values     []string
		legacy, ok bool
	}{
		{[]string{"bearer test"}, false, true}, {nil, false, false}, {[]string{"Bearer test", "Bearer test"}, false, false}, {[]string{"Bearer test"}, true, false}, {[]string{"Bearer wrong"}, false, false}, {[]string{"Basic test"}, false, false},
	} {
		h := http.Header{"Authorization": tc.values}
		if tc.legacy {
			h.Set("X-API-Key", "test")
		}
		if (d.Lookup(Bearer(h)) != nil) != tc.ok || len(h) != 0 {
			t.Error("ambiguous credentials or headers retained")
		}
	}
}

func TestConcurrentReservations(t *testing.T) {
	const limit = Reservation * 3
	a := Account{balance: Balance{Limit: limit, Available: limit}}
	var wg sync.WaitGroup
	holds := make(chan func(*int64), 64)
	for range 64 {
		wg.Go(func() {
			if finish, ok := a.Reserve(); ok {
				holds <- finish
			}
		})
	}
	wg.Wait()
	close(holds)
	if len(holds) != 3 || a.Snapshot().Reserved != limit {
		t.Fatal("overbooked budget")
	}
	for finish := range holds {
		for range 2 {
			wg.Go(func() { n := int64(25); finish(&n) })
		}
	}
	wg.Wait()
	if b := a.Snapshot(); b.Available != limit-75 || b.Used != 75 || b.Reserved != 0 {
		t.Fatal(b)
	}
}

func TestUnknownAndExcessUsage(t *testing.T) {
	const limit = Reservation * 3
	a := Account{balance: Balance{Limit: limit, Available: limit}}
	first, _ := a.Reserve()
	second, _ := a.Reserve()
	third, _ := a.Reserve()
	first(nil)
	huge := int64(math.MaxInt64)
	second(&huge)
	zero := int64(0)
	third(&zero)
	if b := a.Snapshot(); b.Unknown != Reservation || b.Available != 0 || b.Reserved != 0 {
		t.Fatal(b)
	}
	if _, ok := a.Reserve(); ok {
		t.Fatal("overrun reopened budget")
	}
}
