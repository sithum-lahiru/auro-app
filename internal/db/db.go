// Package db gets a Postgres database ready for Auro (AURO-67): the bootstrap an
// admin runs once, then the goose migrations every environment runs after it.
package db

import (
	"context"
	"embed"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

//go:embed bootstrap.sql
var bootstrapSQL string

//go:embed migrations/*.sql
var migrationFiles embed.FS

// versionTable is goose's table, in the schema the bootstrap makes for it, because
// Postgres 15 closed public to non-owners.
const versionTable = "goose.goose_db_version"

// Bootstrap runs bootstrap.sql. adminURL must be able to create roles and schemas.
func Bootstrap(ctx context.Context, adminURL string) error {
	conn, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()

	// The simple protocol, because the file holds more than one statement.
	if _, err := conn.PgConn().Exec(ctx, bootstrapSQL).ReadAll(); err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}
	return nil
}

// Migrate runs every pending migration. Each connection runs SET ROLE auro_migrate
// first, so url can be any login that holds that role, and every object gets the
// right owner and default privileges.
func Migrate(ctx context.Context, url string) error {
	return withProvider(ctx, url, func(p *goose.Provider) error {
		_, err := p.Up(ctx)
		return err
	})
}

// MigrateDownTo reverses migrations down to version. Version 0 reverses them all.
func MigrateDownTo(ctx context.Context, url string, version int64) error {
	return withProvider(ctx, url, func(p *goose.Provider) error {
		_, err := p.DownTo(ctx, version)
		return err
	})
}

func withProvider(ctx context.Context, url string, run func(*goose.Provider) error) error {
	config, err := pgx.ParseConfig(url)
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	// Default privileges are per grantor, so an object made by any other role would
	// miss the service roles' grants. The role is set on every pooled connection.
	sqlDB := stdlib.OpenDB(*config, stdlib.OptionAfterConnect(func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, "SET ROLE auro_migrate")
		return err
	}))
	defer func() { _ = sqlDB.Close() }()

	migrations, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations,
		goose.WithTableName(versionTable),
		goose.WithAllowOutofOrder(false), // allow-missing stays off (ADR-004)
	)
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	if err := run(provider); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	return nil
}
