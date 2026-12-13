// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package main

import (
	"bufio"
	"context"
	"errors"
	"log"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"veriflow/server"
	"veriflow/server/lifecycle"
	"veriflow/server/store"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	c := lifecycle.Config{Environment: os.Getenv("VERIFLOW_ENV"), Mode: os.Getenv("VERIFLOW_MODE")}
	if err := c.Validate(); err != nil {
		return err
	}
	dsn := os.Getenv("VERIFLOW_DATABASE_URL")
	if len(os.Args) > 1 {
		if len(os.Args) != 2 || os.Args[1] != "migrate" {
			return errors.New("unknown server command")
		}
		pool, err := openPool(ctx, dsn)
		if err != nil {
			return err
		}
		defer pool.Close()
		if err = store.MigrateUp(ctx, pool); err != nil {
			return errors.New("database migration failed")
		}
		return nil
	}
	frontend := http.Dir("web/dist")
	handler := server.NewHandler(frontend)
	if dsn != "" {
		proxies, err := trustedProxies(os.Getenv("VERIFLOW_TRUSTED_PROXIES"))
		if err != nil {
			return err
		}
		pool, err := openPool(ctx, dsn)
		if err != nil {
			return err
		}
		defer pool.Close()
		s, err := store.NewFromEnvironment(pool)
		if err != nil {
			return err
		}
		if err = s.CheckRuntime(ctx); err != nil {
			return errors.New("database requires schema v2 and the restricted runtime role")
		}
		var fake lifecycle.Beacon
		if c.Mode == "simulation" {
			replay, err := loadReplay(os.Getenv("VERIFLOW_REPLAY"))
			if err != nil {
				return err
			}
			fake = replay
		}
		scheduler, err := lifecycle.New(s, c, fake)
		if err != nil {
			return err
		}
		runCtx, cancel := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() {
			defer close(done)
			scheduler.Run(runCtx, func(err error) { log.Printf("lifecycle retry: %v", err) })
		}()
		defer func() { cancel(); <-done }()
		handler = server.NewAPI(frontend, s, server.APIConfig{Development: c.Environment == "development", Simulation: c.Mode == "simulation", TrustedProxies: proxies})
	} else if c.Environment != "" || c.Mode != "" {
		return errors.New("VERIFLOW_DATABASE_URL is required")
	}
	return serve(ctx, handler)
}

func trustedProxies(raw string) ([]netip.Prefix, error) {
	if raw == "" {
		return nil, nil
	}
	var proxies []netip.Prefix
	for _, part := range strings.Split(raw, ",") {
		proxy, err := netip.ParsePrefix(strings.TrimSpace(part))
		if err != nil || proxy.Bits() == 0 || proxy.Addr().Is4In6() {
			return nil, errors.New("invalid VERIFLOW_TRUSTED_PROXIES")
		}
		proxies = append(proxies, proxy.Masked())
	}
	return proxies, nil
}

func openPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	if dsn == "" {
		return nil, errors.New("VERIFLOW_DATABASE_URL is required")
	}
	startup, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	pool, err := pgxpool.New(startup, dsn)
	if err != nil {
		return nil, errors.New("invalid database configuration")
	}
	if err = pool.Ping(startup); err != nil {
		pool.Close()
		return nil, errors.New("database unavailable")
	}
	return pool, nil
}

func loadReplay(path string) (lifecycle.Replay, error) {
	f, err := os.Open(path)
	if err != nil {
		return lifecycle.Replay{}, errors.New("simulation beacon file unavailable")
	}
	defer func() { _ = f.Close() }()
	var r lifecycle.Replay
	lines := bufio.NewScanner(f)
	for lines.Scan() {
		if len(r.Rounds) >= 1024 || r.Add(lines.Bytes()) != nil {
			return lifecycle.Replay{}, errors.New("invalid simulation beacon file")
		}
	}
	if lines.Err() != nil || len(r.Rounds) == 0 {
		return lifecycle.Replay{}, errors.New("invalid simulation beacon file")
	}
	return r, nil
}

func serve(ctx context.Context, handler http.Handler) error {
	app := &http.Server{Addr: ":8080", Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 60 * time.Second, IdleTimeout: 60 * time.Second}
	done := make(chan error, 1)
	go func() { done <- app.ListenAndServe() }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := app.Shutdown(shutdown); err != nil {
			_ = app.Close()
			return err
		}
		return nil
	}
}
