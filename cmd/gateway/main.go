package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/GuilhermeMarquesss/nexus-ai-gateway/internal/chat"
	"github.com/GuilhermeMarquesss/nexus-ai-gateway/internal/httpx"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	public := flag.String("listen", "127.0.0.1:8090", "proxy address")
	admin := flag.String("admin", "127.0.0.1:8091", "probe address")
	config := flag.String("config", "models.yaml", "chat configuration file")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *public, *admin, *config); err != nil {
		slog.Error("gateway stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, public, admin, path string) error {
	stop, err := tracing(ctx)
	if err != nil {
		return err
	}
	defer stop()
	chatHandler, err := chat.Load(path)
	if err != nil {
		return err
	}
	p, err := net.Listen("tcp", public)
	if err != nil {
		return err
	}
	defer p.Close()
	a, err := net.Listen("tcp", admin)
	if err != nil {
		return err
	}
	defer a.Close()
	return serve(ctx, p, a, httpx.AccessLog(slog.Default(), handler(chatHandler)), httpx.AccessLog(slog.Default(), chatHandler.Admin), chatHandler.Metrics)
}

func serve(ctx context.Context, p, a net.Listener, h, management, metrics http.Handler) error {
	var draining atomic.Bool
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { fmt.Fprintln(w, "ok") })
	mux.Handle("/admin/", management)
	mux.Handle("GET /metrics", metrics)
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if draining.Load() {
			http.Error(w, "draining", 503)
			return
		}

		fmt.Fprintln(w, "ready")
	})
	server := func(handler http.Handler) *http.Server {
		return &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	}
	public, admin := server(h), server(mux)
	errs := make(chan error, 2)
	go func() { errs <- public.Serve(p) }()
	go func() { errs <- admin.Serve(a) }()
	slog.Info("listening", "public", p.Addr().String(), "admin", a.Addr().String())
	var err error
	select {
	case <-ctx.Done():
	case err = <-errs:
	}
	draining.Store(true)
	slog.Info("draining")
	deadline, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, s := range []*http.Server{public, admin} {
		if e := s.Shutdown(deadline); e != nil {
			err = errors.Join(err, e, s.Close())
		}
	}
	return err
}

func handler(chatHandler http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintln(w, "ok")
	})
	mux.Handle("/v1/usage", chatHandler)
	mux.Handle("/v1/chat/completions", chatHandler)
	return mux
}
