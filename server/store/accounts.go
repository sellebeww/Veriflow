// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package store

import (
	"context"
	"github.com/jackc/pgx/v5"
)

func (s *Store) CreateOrganizer(ctx context.Context, id, email, hash string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO veriflow.organizers(id,email,password_hash) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, id, email, hash)
	return publicError(err)
}

func (s *Store) OrganizerCredentials(ctx context.Context, email string) (id, hash string, err error) {
	err = s.pool.QueryRow(ctx, `SELECT id,password_hash FROM veriflow.organizers WHERE lower(email)=$1`, email).Scan(&id, &hash)
	return id, hash, publicError(err)
}

func (s *Store) CreateSession(ctx context.Context, id string, token, csrf []byte) error {
	return publicError(transaction(ctx, s.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM veriflow.sessions WHERE expires_at<=clock_timestamp()`); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO veriflow.sessions(token_hash,organizer_id,csrf_hash,expires_at)
  VALUES($1,$2,$3,clock_timestamp()+interval '12 hours')`, token, id, csrf)
		return err
	}))
}

func (s *Store) Session(ctx context.Context, token []byte) (id string, csrf []byte, err error) {
	err = s.pool.QueryRow(ctx, `SELECT organizer_id,csrf_hash FROM veriflow.sessions WHERE token_hash=$1
  AND expires_at>clock_timestamp()`, token).Scan(&id, &csrf)
	return id, csrf, publicError(err)
}

func (s *Store) DeleteSession(ctx context.Context, token []byte) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM veriflow.sessions WHERE token_hash=$1`, token)
	return publicError(err)
}
