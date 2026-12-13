// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

// Package lifecycle connects the pure state machine, storage and Quicknet.
package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"golang.org/x/sync/errgroup"
	"veriflow/core/canonical"
	"veriflow/core/lifecycle"
	"veriflow/core/rules"
	"veriflow/internal/quicknet"
	"veriflow/server/store"
)

type Beacon interface {
	Latest(context.Context) (quicknet.Round, error)
	Round(context.Context, int64) (quicknet.Round, error)
}

type Config struct{ Environment, Mode string }

func (c Config) Validate() error {
	if c.Environment != "" && c.Environment != "production" && c.Environment != "development" {
		return errors.New("invalid VERIFLOW_ENV")
	}
	if c.Mode != "" && c.Mode != "live" && c.Mode != "simulation" {
		return errors.New("invalid VERIFLOW_MODE")
	}
	if c.Mode == "simulation" && c.Environment != "development" {
		return errors.New("simulation requires development environment")
	}
	return nil
}

type Scheduler struct {
	store  *store.Store
	beacon Beacon
}

func New(s *store.Store, c Config, fake Beacon) (*Scheduler, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	if c.Mode == "simulation" && fake == nil {
		return nil, errors.New("simulation requires a beacon fixture")
	}
	if c.Mode != "simulation" && fake != nil {
		return nil, errors.New("fake beacon requires simulation mode")
	}
	if fake == nil {
		fake = relay{client: &http.Client{Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	}
	return &Scheduler{store: s, beacon: fake}, nil
}

func (s *Scheduler) Step(ctx context.Context, w store.Work) (bool, error) {
	if w.To == lifecycle.None {
		return false, nil
	}
	var b quicknet.Round
	var err error
	switch w.To {
	case lifecycle.Open:
	case lifecycle.Executed:
		b, err = s.beacon.Round(ctx, w.Round)
	default:
		frozen, freezeErr := s.store.FreezeDue(ctx, w)
		if freezeErr != nil || !frozen {
			return false, freezeErr
		}
		b, err = s.beacon.Latest(ctx)
	}
	if err != nil {
		return false, err
	}
	return s.store.Advance(ctx, w, b)
}

type retry struct {
	from  string
	next  time.Time
	delay time.Duration
}

// Run polls until cancelled. Retry state is scheduling advice only. PostgreSQL
// is the source of truth and a new process can retry immediately.
func (s *Scheduler) Run(ctx context.Context, report func(error)) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	retries := make(map[string]retry)
	for {
		due, err := s.store.Due(ctx)
		if err != nil && ctx.Err() == nil {
			report(err)
		}
		active := make(map[string]retry)
		type response struct {
			work store.Work
			err  error
		}
		results := make(chan response, len(due))
		var workers errgroup.Group
		workers.SetLimit(8)
		for _, w := range due {
			if r, ok := retries[w.ID]; ok && r.from == w.From && time.Now().Before(r.next) {
				active[w.ID] = r
				continue
			}
			workers.Go(func() error {
				attempt, cancel := context.WithTimeout(ctx, 30*time.Second)
				defer cancel()
				_, err := s.Step(attempt, w)
				results <- response{w, err}
				return nil
			})
		}
		_ = workers.Wait()
		close(results)
		for r := range results {
			if r.err != nil && ctx.Err() == nil {
				report(r.err)
				previous := retries[r.work.ID]
				delay := time.Second
				if previous.from == r.work.From {
					delay = min(30*time.Second, max(time.Second, previous.delay*2))
				}
				active[r.work.ID] = retry{r.work.From, time.Now().Add(delay), delay}
			}
		}
		retries = active
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

var ErrUnavailable = errors.New("quicknet round unavailable")

type relay struct{ client *http.Client }

func (r relay) Latest(ctx context.Context) (quicknet.Round, error) { return r.get(ctx, "latest", 0) }
func (r relay) Round(ctx context.Context, round int64) (quicknet.Round, error) {
	return r.get(ctx, strconv.FormatInt(round, 10), round)
}
func (r relay) get(ctx context.Context, path string, exact int64) (quicknet.Round, error) {
	for _, host := range []string{"api.drand.sh", "api2.drand.sh"} {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("https://%s/%s/public/%s", host, rules.QuicknetChainHash, path), nil)
		if err != nil {
			return quicknet.Round{}, ErrUnavailable
		}
		res, err := r.client.Do(req)
		if err != nil {
			continue
		}
		raw, readErr := io.ReadAll(io.LimitReader(res.Body, 4097))
		_ = res.Body.Close()
		if res.StatusCode != http.StatusOK || readErr != nil || len(raw) > 4096 {
			continue
		}
		b, err := parseRound(raw)
		if err != nil {
			continue
		}
		if _, err = quicknet.Verify(b, exact); err != nil {
			continue
		}
		return b, nil
	}
	return quicknet.Round{}, ErrUnavailable
}

func parseRound(raw []byte) (quicknet.Round, error) {
	value, err := canonical.Parse(raw, false)
	object, ok := value.(map[string]any)
	if err != nil || !ok || len(object) != 3 {
		return quicknet.Round{}, quicknet.ErrInvalid
	}
	var b quicknet.Round
	b.ChainHash = rules.QuicknetChainHash
	b.Round, _ = object["round"].(int64)
	b.Signature, _ = object["signature"].(string)
	b.Randomness, _ = object["randomness"].(string)
	return b, nil
}

// Replay serves stored public rounds in simulation mode. BLS verification
// remains mandatory. The file supplies a relay-format object per line.
type Replay struct {
	LatestRound quicknet.Round
	Rounds      map[int64]quicknet.Round
}

func (r Replay) Latest(context.Context) (quicknet.Round, error) { return r.LatestRound, nil }
func (r Replay) Round(_ context.Context, round int64) (quicknet.Round, error) {
	b, ok := r.Rounds[round]
	if !ok {
		return b, ErrUnavailable
	}
	return b, nil
}

func (r *Replay) Add(raw []byte) error {
	b, err := parseRound(raw)
	if err != nil {
		return err
	}
	if _, err = quicknet.Verify(b, b.Round); err != nil {
		return err
	}
	if r.Rounds == nil {
		r.Rounds = make(map[int64]quicknet.Round)
	}
	r.Rounds[b.Round] = b
	if r.LatestRound.Round < b.Round {
		r.LatestRound = b
	}
	return nil
}
