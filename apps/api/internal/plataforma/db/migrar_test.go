package db_test

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nawesan12/mostrador-v2/apps/api/internal/plataforma/db"
	"github.com/nawesan12/mostrador-v2/apps/api/internal/plataforma/db/pruebadb"
)

// Una migración que altera una tabla ocupada por una transacción larga no se queda colgada (y con
// ella toda la API detrás): se rinde por lock_timeout, se reintenta y, si la transacción termina,
// entra. Si no termina nunca, falla limpia y sin dejar nada a medias.
func TestMigrarNoSeCuelgaDetrasDeUnaTransaccionLarga(t *testing.T) {
	b := pruebadb.Nueva(t)
	ctx := context.Background()
	archivos := fstest.MapFS{
		"99990_columna.sql": {Data: []byte("-- +goose Up\nALTER TABLE tiendas ADD COLUMN prueba_lock boolean NOT NULL DEFAULT false;\n-- +goose Down\nALTER TABLE tiendas DROP COLUMN prueba_lock;\n")},
	}

	larga, err := pgx.Connect(ctx, b.AdminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer larga.Close(ctx)
	tx, err := larga.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "SELECT count(*) FROM tiendas"); err != nil {
		t.Fatal(err)
	}

	// Sin que termine: 2 intentos de 200 ms y falla con un error claro, sin colgarse.
	inicio := time.Now()
	err = db.MigrarFS(ctx, b.MigradorURL, archivos, "200ms", 2, 50*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "no consiguió el lock") {
		t.Fatalf("esperaba el error de lock, vino %v", err)
	}
	if d := time.Since(inicio); d > 5*time.Second {
		t.Fatalf("tardó %s: se quedó esperando el lock", d)
	}

	// La transacción larga termina durante los reintentos: la migración entra.
	termino := make(chan struct{})
	go func() {
		defer close(termino)
		time.Sleep(300 * time.Millisecond)
		_ = tx.Rollback(ctx)
	}()
	err = db.MigrarFS(ctx, b.MigradorURL, archivos, "200ms", 10, 100*time.Millisecond)
	<-termino
	if err != nil {
		t.Fatalf("con reintentos tenía que entrar: %v", err)
	}
	var hay bool
	if err := larga.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'tiendas' AND column_name = 'prueba_lock')").Scan(&hay); err != nil {
		t.Fatal(err)
	}
	if !hay {
		t.Fatal("la columna no quedó")
	}
}
