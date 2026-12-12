// Comando migrar: aplica las migraciones goose de db/migrations contra PostgreSQL.
// Es lo que corre la imagen migrate (Dockerfile.migrate) antes de la API.
//
// Usa la librería goose v3.24.1 compilada dentro de este módulo, en vez del CLI
// `goose`: el CLI trae todos sus drivers y dependencias antiguas que Trivy marca como
// vulnerables, y este binario solo incluye el driver de PostgreSQL con las versiones
// del go.mod de la API. Ver docs/actualizaciones-dependencias.md.
//
//	migrar [-dir db/migrations] [up|down|reset|status]
//
// La conexión sale de GOOSE_DBSTRING o, si no está, de DATABASE_URL.
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"syscall"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func main() {
	dir := flag.String("dir", "db/migrations", "carpeta con las migraciones goose")
	flag.Parse()
	comando := "up"
	if flag.NArg() > 0 {
		comando = flag.Arg(0)
	}
	url := os.Getenv("GOOSE_DBSTRING")
	if url == "" {
		url = os.Getenv("DATABASE_URL")
	}
	if url == "" {
		fmt.Fprintln(os.Stderr, "Falta GOOSE_DBSTRING o DATABASE_URL")
		os.Exit(1)
	}
	ctx, cancelar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancelar()
	if err := ejecutar(ctx, comando, url, os.DirFS(*dir), os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "migrar:", err)
		os.Exit(1)
	}
}

// ejecutar corre un comando: up aplica las pendientes, down revierte la última,
// reset revierte todas y status lista el estado de cada migración.
func ejecutar(ctx context.Context, comando, url string, migraciones fs.FS, salida io.Writer) error {
	db, err := sql.Open("pgx", url)
	if err != nil {
		return fmt.Errorf("conexión inválida: %w", err)
	}
	defer db.Close()
	proveedor, err := goose.NewProvider(goose.DialectPostgres, db, migraciones)
	if err != nil {
		return err
	}
	switch comando {
	case "up":
		resultados, err := proveedor.Up(ctx)
		informar(salida, resultados...)
		if err == nil && len(resultados) == 0 {
			fmt.Fprintln(salida, "Sin migraciones pendientes")
		}
		return err
	case "down":
		resultado, err := proveedor.Down(ctx)
		if resultado != nil {
			informar(salida, resultado)
		}
		return err
	case "reset":
		resultados, err := proveedor.DownTo(ctx, 0)
		informar(salida, resultados...)
		return err
	case "status":
		estados, err := proveedor.Status(ctx)
		for _, e := range estados {
			fmt.Fprintf(salida, "%-8s %s\n", e.State, e.Source.Path)
		}
		return err
	default:
		return fmt.Errorf("comando desconocido %q: usar up, down, reset o status", comando)
	}
}

func informar(salida io.Writer, resultados ...*goose.MigrationResult) {
	for _, r := range resultados {
		fmt.Fprintf(salida, "%-4s %s (%s)\n", r.Direction, r.Source.Path, r.Duration.Round(1e6))
	}
}
