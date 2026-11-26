package db

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib" // además registra el driver "pgx" para database/sql
	"github.com/pressly/goose/v3"

	esquema "github.com/nawesan12/mostrador-v2/apps/api/db"
)

// Las migraciones alteran tablas que lee cada request (tiendas, productos…). Un ALTER TABLE pide
// ACCESS EXCLUSIVE: si hay una transacción larga abierta (purga, exportación, outbox), el ALTER se
// queda esperando y todas las consultas a esa tabla se encolan detrás, y la API se cuelga. Con
// lock_timeout la migración se rinde rápido, goose deshace su transacción y se reintenta un poco
// después: nunca bloquea al resto más que esos segundos.
const (
	migrarLockTimeout = "5s"
	migrarIntentos    = 4
	migrarEspera      = 3 * time.Second
)

// Migrar aplica las migraciones pendientes con el rol dueño del esquema.
func Migrar(ctx context.Context, migradorURL string) error {
	archivos, err := fs.Sub(esquema.Migraciones, "migraciones")
	if err != nil {
		return err
	}
	return migrar(ctx, migradorURL, archivos, migrarLockTimeout, migrarIntentos, migrarEspera)
}

func migrar(ctx context.Context, migradorURL string, archivos fs.FS, lockTimeout string, intentos int, espera time.Duration) error {
	cfg, err := pgx.ParseConfig(migradorURL)
	if err != nil {
		return err
	}
	// Como parámetro de arranque vale para cada conexión del pool de database/sql y para cada
	// migración, sin depender de un SET que se arrastre (o no) entre conexiones.
	cfg.RuntimeParams["lock_timeout"] = lockTimeout
	conn := stdlib.OpenDB(*cfg)
	defer conn.Close()
	// Fuera de orden: varias ramas suman migraciones en paralelo y se mergean en cualquier orden.
	prov, err := goose.NewProvider(goose.DialectPostgres, conn, archivos, goose.WithAllowOutofOrder(true))
	if err != nil {
		return err
	}
	for i := 1; ; i++ {
		_, err = prov.Up(ctx)
		if err == nil || !esperaDeLock(err) || i >= intentos {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(espera):
		}
	}
	if esperaDeLock(err) {
		return fmt.Errorf("una migración no consiguió el lock en %s (%d intentos): hay una transacción larga abierta; volvé a correr migrar: %w", lockTimeout, intentos, err)
	}
	return err
}

// esperaDeLock dice si el error es el lock_timeout (SQLSTATE 55P03, lock_not_available).
func esperaDeLock(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "55P03"
}
