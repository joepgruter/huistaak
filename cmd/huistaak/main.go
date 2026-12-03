package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"huistaak/internal/api"
	"huistaak/internal/config"
	"huistaak/internal/scheduler"
	"huistaak/internal/store"
	"huistaak/web"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.SetPrefix("huistaak: ")

	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(dirOf(cfg.DBPath), 0o755); err != nil {
		log.Fatalf("create data dir: %v", err)
	}

	st, err := store.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("open store: %v (is the data directory %q writable by this user, uid %d?)",
			err, cfg.DBPath, os.Getuid())
	}
	defer st.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	ticker := &scheduler.Ticker{Store: st}
	ticker.Run(ctx, 15*time.Minute)

	srv := &api.Server{Store: st, Token: cfg.Token, Static: web.FS()}
	httpSrv := &http.Server{
		Addr:              net.JoinHostPort("", itoa(cfg.Port)),
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("listening on :%d (db: %s, auth: %s)", cfg.Port, cfg.DBPath, authState(cfg.Token))
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("serve: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shutdownCtx)
	log.Println("stopped")
}

func dirOf(path string) string {
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' {
			return path[:i]
		}
	}
	return "."
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	return string(b[i:])
}

func authState(token string) string {
	if token == "" {
		return "disabled (set HUISTAAK_TOKEN to enable)"
	}
	return "enabled"
}
