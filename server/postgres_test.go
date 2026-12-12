// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package server

import (
	"context"
	_ "embed"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
)

//go:embed phase1_migration.sql
var phase1Migration string

func TestPostgresMigration(t *testing.T) {
	url := os.Getenv("VERIFLOW_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("VERIFLOW_TEST_DATABASE_URL is unset; run make test-postgres with a disposable database")
	}

	ctx := t.Context()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := conn.Close(context.Background()); err != nil {
			t.Error(err)
		}
	}()

	var version string
	if err := conn.QueryRow(ctx, "SHOW server_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, phase1Migration); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO veriflow_phase1_probe VALUES ($1, $2)", 1, "ready"); err != nil {
			return err
		}
		var got string
		if err := tx.QueryRow(ctx, "SELECT value FROM veriflow_phase1_probe WHERE id = $1", 1).Scan(&got); err != nil {
			return err
		}
		if got != "ready" {
			t.Errorf("migration probe returned %q, want ready", got)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	var dropped bool
	if err := conn.QueryRow(ctx, "SELECT to_regclass('pg_temp.veriflow_phase1_probe') IS NULL").Scan(&dropped); err != nil {
		t.Fatal(err)
	}
	if !dropped {
		t.Fatal("temporary migration table survived commit")
	}
	t.Logf("PostgreSQL %s: migrated, inserted, read, committed and confirmed cleanup", version)
}
