// Command keygen provisions a local client without printing its key.
package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/GuilhermeMarquesss/nexus-ai-gateway/internal/auth"
)

func main() {
	admin := flag.Bool("admin", false, "provision the administration key")
	id := flag.String("id", "local", "unique client ID")
	limit := flag.Int64("tokens", 100000, "token budget per gateway process")
	flag.Parse()
	if *admin {
		if err := provisionAdmin(); err != nil {
			fmt.Fprintln(os.Stderr, "could not provision administrator:", err)
			os.Exit(1)
		}
		return
	}
	if !auth.ValidID(*id) || *limit < auth.Reservation {
		fmt.Fprintln(os.Stderr, "invalid client ID or token budget")
		os.Exit(1)
	}
	if err := create(*id, *limit); err != nil {
		fmt.Fprintln(os.Stderr, "could not provision client:", err)
		os.Exit(1)
	}
}

func create(id string, limit int64) error {
	if err := os.MkdirAll(".nexus", 0700); err != nil {
		return err
	}
	var raw [32]byte
	rand.Read(raw[:])
	key := hex.EncodeToString(raw[:])
	file, err := os.OpenFile(filepath.Join(".nexus", id+".key"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = file.WriteString(key)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	// Only the digest file is mounted into the unprivileged gateway.
	clients, err := os.OpenFile(".nexus/clients", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(clients, "%s %x %d\n", id, sha256.Sum256([]byte(key)), limit)
	closeErr = clients.Close()
	if err != nil {
		return err
	}
	return closeErr
}

func provisionAdmin() error {
	if err := os.MkdirAll(".nexus", 0700); err != nil {
		return err
	}
	var raw [32]byte
	rand.Read(raw[:])
	key := hex.EncodeToString(raw[:])
	write := func(name, value string, mode os.FileMode) error {
		f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
		if err != nil {
			return err
		}
		_, err = f.WriteString(value)
		closeErr := f.Close()
		if err != nil {
			return err
		}
		return closeErr
	}
	if err := write(".nexus/admin.secret", key, 0600); err != nil {
		return err
	}
	return write(".nexus/admin.sha256", fmt.Sprintf("%x", sha256.Sum256([]byte(key))), 0644)
}
