package auth

import (
	"bufio"
	"encoding/hex"
	"errors"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

const (
	ContextTokens = 4096
	OutputTokens  = 512
	Reservation   = ContextTokens + OutputTokens
)

type Balance struct {
	Limit     int64 `json:"limit_tokens"`
	Used      int64 `json:"reported_tokens"`
	Unknown   int64 `json:"unconfirmed_tokens"`
	Reserved  int64 `json:"reserved_tokens"`
	Available int64 `json:"available_tokens"`
}

type Account struct {
	id      string
	mu      sync.Mutex
	balance Balance
}

func (a *Account) Snapshot() Balance {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.balance
}

// Reserve holds capacity until settlement. Missing usage retains the hold
// as unconfirmed cost, including timeouts and disconnected streams.
func (a *Account) Reserve() (func(*int64), bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	b := &a.balance
	if b.Available < Reservation {
		return nil, false
	}
	b.Available -= Reservation
	b.Reserved += Reservation
	var once sync.Once
	return func(total *int64) {
		once.Do(func() {
			a.mu.Lock()
			defer a.mu.Unlock()
			b.Reserved -= Reservation
			if total == nil || *total < 0 {
				b.Unknown += Reservation
			} else if *total > math.MaxInt64-b.Used {
				b.Used = math.MaxInt64
			} else {
				b.Used += *total
			}
			// Recompute from all holds so refunds cannot erase another call's overrun.
			b.Available = max(0, max(0, b.Limit-b.Unknown-b.Reserved)-b.Used)
		})
	}, true
}

type Directory map[[32]byte]*Account

var clientID = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$")

func ValidID(name string) bool { return clientID.MatchString(name) }

func ReadClients(r io.Reader) (Directory, error) {
	invalid := errors.New("invalid client configuration")
	d := make(Directory)
	names := map[string]bool{}
	s := bufio.NewScanner(r)
	for s.Scan() {
		fields := strings.Fields(s.Text())
		if len(fields) == 0 {
			continue
		}
		if len(fields) != 3 || !ValidID(fields[0]) || names[fields[0]] || len(fields[1]) != 64 || len(d) >= 1024 {
			return nil, invalid
		}
		raw, err := hex.DecodeString(fields[1])
		if err != nil {
			return nil, invalid
		}
		digest := [32]byte(raw)
		limit, err := strconv.ParseInt(fields[2], 10, 64)
		if err != nil || limit < Reservation || d[digest] != nil {
			return nil, invalid
		}
		names[fields[0]] = true
		d[digest] = &Account{id: fields[0], balance: Balance{Limit: limit, Available: limit}}
	}
	if s.Err() != nil || len(d) == 0 {
		return nil, invalid
	}
	return d, nil
}

func (d Directory) Lookup(c Credential) *Account {
	var found *Account
	for digest, a := range d {
		if c.Matches(digest) {
			found = a
		}
	}
	return found
}

func (a *Account) ID() string { return a.id }

// SetLimit preserves outstanding holds and consumption.
func (a *Account) SetLimit(limit int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	b := &a.balance
	b.Limit = limit
	b.Available = max(0, limit-b.Unknown-b.Reserved)
	b.Available = max(0, b.Available-b.Used)
}
