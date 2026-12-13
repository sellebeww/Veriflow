// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

// Package store persists the public logs and separated applicant data.
package store

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Code string

const (
	InvalidInput        Code = "invalid_input"
	InvalidMasterKey    Code = "invalid_master_key"
	NotFound            Code = "not_found"
	SelectionConflict   Code = "selection_conflict"
	RegistrationClosed  Code = "registration_closed"
	DecisionClosed      Code = "decision_closed"
	EntryLimit          Code = "entry_limit"
	DuplicateIdentity   Code = "duplicate_identity"
	DuplicateOwner      Code = "duplicate_owner"
	IdempotencyConflict Code = "idempotency_conflict"
	StorageFailure      Code = "storage_failure"
	ticketCollision     Code = "ticket_collision"
)

// Error exposes stable codes without including submitted data or PostgreSQL details.
type Error struct{ Code Code }

func (e *Error) Error() string { return string(e.Code) }
func problem(code Code) *Error { return &Error{Code: code} }

type Store struct {
	pool   *pgxpool.Pool
	keys   keyProtector
	macKey [sha256.Size]byte
	trees  proofCache
}

// New expects a pool configured for the limited veriflow_app role.
func New(pool *pgxpool.Pool, master []byte) (*Store, error) {
	keys, err := newKeyProtector(master)
	if err != nil {
		return nil, err
	}
	if pool == nil {
		return nil, problem(StorageFailure)
	}
	return &Store{pool: pool, keys: keys, macKey: deriveMACKey(master)}, nil
}

func NewFromEnvironment(pool *pgxpool.Pool) (*Store, error) {
	key, err := masterKeyFromEnvironment()
	if err != nil {
		return nil, err
	}
	defer clear(key)
	return New(pool, key)
}

// CheckRuntime rejects an uninitialized database or a privileged connection.
func (s *Store) CheckRuntime(ctx context.Context) error {
	var safe bool
	err := s.pool.QueryRow(ctx, `SELECT version=3
 AND pg_has_role('veriflow_app','USAGE')
 AND NOT has_table_privilege('veriflow.registrations','UPDATE,DELETE,TRUNCATE')
 AND NOT has_table_privilege('veriflow.decisions','UPDATE,DELETE,TRUNCATE')
 AND NOT has_column_privilege('veriflow.applicant_private','full_name','SELECT')
 AND NOT has_column_privilege('veriflow.applicant_private','contact','SELECT')
 AND NOT has_column_privilege('veriflow.applicant_private','id_hmac','SELECT')
 FROM veriflow.schema_version`).Scan(&safe)
	if err != nil || !safe {
		return problem(StorageFailure)
	}
	return nil
}

type NewSelection struct {
	ID          string
	OrganizerID string
	Slug        string
	Name        string
	TimeZone    string
}

type Selection struct {
	ID        string `json:"id"`
	Slug      string `json:"slug"`
	PublicKey string `json:"public_key"`
	Status    string `json:"status"`
	Name      string `json:"name"`
	TimeZone  string `json:"time_zone"`
}

var (
	validID   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	validSlug = regexp.MustCompile(`^[a-z0-9-]{1,64}$`)
)

func (s *Store) CreateSelection(ctx context.Context, input NewSelection) (Selection, error) {
	if !validID.MatchString(input.ID) || !validID.MatchString(input.OrganizerID) || !validSlug.MatchString(input.Slug) {
		return Selection{}, problem(InvalidInput)
	}
	if input.Name == "" {
		input.Name = input.Slug
	}
	input.Name = strings.TrimSpace(input.Name)
	if !plainText(input.Name, 256) {
		return Selection{}, problem(InvalidInput)
	}
	if input.TimeZone == "" {
		input.TimeZone = "Asia/Jakarta"
	}
	switch input.TimeZone {
	case "Asia/Jakarta", "Asia/Makassar", "Asia/Jayapura", "UTC":
	default:
		return Selection{}, problem(InvalidInput)
	}
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		return Selection{}, problem(StorageFailure)
	}
	defer clear(private)
	sealed, err := s.keys.seal(input.ID, private)
	if err != nil {
		return Selection{}, err
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO veriflow.selections
		(id,organizer_id,slug,public_key,encrypted_private_key,name,time_zone) VALUES($1,$2,$3,$4,$5,$6,$7)`,
		input.ID, input.OrganizerID, input.Slug, []byte(public), sealed, input.Name, input.TimeZone)
	if err != nil {
		return Selection{}, publicError(err)
	}
	return Selection{ID: input.ID, Slug: input.Slug, PublicKey: hex.EncodeToString(public), Status: "draft", Name: input.Name, TimeZone: input.TimeZone}, nil
}

type lockedRow struct {
	status      string
	sequence    int64
	decisionSeq int64
	public      []byte
	sealed      []byte
}

func lockSelection(ctx context.Context, tx pgx.Tx, id string, actor *string) (lockedRow, error) {
	var row lockedRow
	err := tx.QueryRow(ctx, "SELECT status,next_seq,next_decision_seq,public_key,encrypted_private_key FROM veriflow.lock_selection($1,$2)", id, actor).
		Scan(&row.status, &row.sequence, &row.decisionSeq, &row.public, &row.sealed)
	return row, err
}

func databaseSecond(ctx context.Context, tx pgx.Tx) (int64, error) {
	var now int64
	err := tx.QueryRow(ctx, "SELECT veriflow.current_second()").Scan(&now)
	return now, err
}

func transaction(ctx context.Context, pool *pgxpool.Pool, options pgx.TxOptions, fn func(pgx.Tx) error) error {
	tx, err := pool.BeginTx(ctx, options)
	if err != nil {
		return err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		// Rollback also releases a failed pooled connection.
		_ = tx.Rollback(cleanup)
	}()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func publicError(err error) error {
	var typed *Error
	var pg *pgconn.PgError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &typed):
		return typed
	case errors.Is(err, context.Canceled):
		return context.Canceled
	case errors.Is(err, context.DeadlineExceeded):
		return context.DeadlineExceeded
	case errors.Is(err, pgx.ErrNoRows):
		return problem(NotFound)
	case errors.As(err, &pg):
		switch pg.ConstraintName {
		case "registrations_ticket_key":
			return problem(ticketCollision)
		case "registrations_owner_key":
			return problem(DuplicateOwner)
		case "applicant_unique_id_key":
			return problem(DuplicateIdentity)
		case "applicant_idempotency_key":
			return problem(IdempotencyConflict)
		case "selections_pkey", "selections_slug_key":
			return problem(SelectionConflict)
		case "decisions_ticket_fk", "selections_organizer_id_fkey":
			return problem(NotFound)
		case "registration_window":
			return problem(RegistrationClosed)
		case "decision_window":
			return problem(DecisionClosed)
		case "decision_reason":
			return problem(InvalidInput)
		}
	}
	return problem(StorageFailure)
}
