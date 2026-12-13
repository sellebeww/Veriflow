// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

package store

import (
	"context"
	_ "embed"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/001_init.up.sql
var initialUp string

//go:embed migrations/001_init.down.sql
var initialDown string

//go:embed migrations/002_lifecycle.up.sql
var lifecycleUp string

//go:embed migrations/002_lifecycle.down.sql
var lifecycleDown string

//go:embed migrations/003_console.up.sql
var consoleUp string

//go:embed migrations/003_console.down.sql
var consoleDown string

// MigrateUp installs the schema transactionally using a migration-owner pool.
func MigrateUp(ctx context.Context, owner *pgxpool.Pool) error {
	return migrate(ctx, owner, false)
}

// MigrateDownDevelopment drops the Veriflow schema and its data for development.
func MigrateDownDevelopment(ctx context.Context, owner *pgxpool.Pool) error {
	return migrate(ctx, owner, true)
}

func migrate(ctx context.Context, owner *pgxpool.Pool, down bool) error {
	return transaction(ctx, owner, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		const lock int64 = 0x56657269666c6f77
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", lock); err != nil {
			return err
		}
		var installed bool
		if err := tx.QueryRow(ctx, "SELECT to_regclass('veriflow.schema_version') IS NOT NULL").Scan(&installed); err != nil {
			return err
		}
		version := 0
		if installed {
			if err := tx.QueryRow(ctx, "SELECT version FROM veriflow.schema_version").Scan(&version); err != nil {
				return err
			}
			if version < 1 || version > 3 {
				return fmt.Errorf("unsupported Veriflow schema version %d", version)
			}
			if down {
				if version == 3 {
					if _, err := tx.Exec(ctx, consoleDown); err != nil {
						return err
					}
					version = 2
				}
				if version == 2 {
					if _, err := tx.Exec(ctx, lifecycleDown); err != nil {
						return err
					}
				}
				_, err := tx.Exec(ctx, initialDown)
				return err
			}
		} else if !down {
			if _, err := tx.Exec(ctx, initialUp); err != nil {
				return err
			}
			version = 1
		}
		if !down && version == 1 {
			if _, err := tx.Exec(ctx, lifecycleUp); err != nil {
				return err
			}
			version = 2
		}
		if !down && version == 2 {
			_, err := tx.Exec(ctx, consoleUp)
			return err
		}
		return nil
	})
}
