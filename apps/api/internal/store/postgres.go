// Package store es el acceso a PostgreSQL del catálogo. Traduce entre las filas
// que genera sqlc (internal/repository) y los tipos del service. No tiene lógica
// de negocio ni conoce HTTP.
package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/repository"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	// ErrDuplicado: ya existe una fila con el mismo id, SKU o nombre de categoría.
	ErrDuplicado = errors.New("registro duplicado")
	// ErrCategoriaInexistente: el ítem apunta a una categoría que no existe.
	ErrCategoriaInexistente = errors.New("categoría inexistente")
	// ErrDatoInvalido: el dato no cumple una restricción de la tabla (precio, textos vacíos o id mal formado).
	ErrDatoInvalido = errors.New("dato inválido")
)

// Códigos SQLSTATE de PostgreSQL que se traducen a errores del store.
const (
	codigoUnico      = "23505"
	codigoForanea    = "23503"
	codigoCheck      = "23514"
	codigoNoNulo     = "23502"
	codigoUUIDMalo   = "22P02"
	codigoTablaFalta = "42P01"
)

// Postgres guarda el catálogo en PostgreSQL con pgx/v5.
type Postgres struct{ Pool *pgxpool.Pool }

func (p Postgres) consultas() *repository.Queries { return repository.New(p.Pool) }

// Disponible confirma que PostgreSQL responde y que las migraciones del catálogo
// están aplicadas. Lo usa GET /readyz.
func (p Postgres) Disponible(ctx context.Context) error {
	if err := p.Pool.Ping(ctx); err != nil {
		return fmt.Errorf("ping a PostgreSQL: %w", err)
	}
	if err := p.consultas().VerificarEsquema(ctx); err != nil {
		return fmt.Errorf("esquema del catálogo: %w", traducir(err))
	}
	return nil
}

// traducir convierte los errores de PostgreSQL en los errores del store. El
// error original queda envuelto para el log.
func traducir(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	switch pgErr.Code {
	case codigoUnico:
		return fmt.Errorf("%w: %w", ErrDuplicado, err)
	case codigoForanea:
		return fmt.Errorf("%w: %w", ErrCategoriaInexistente, err)
	case codigoCheck, codigoNoNulo, codigoUUIDMalo:
		return fmt.Errorf("%w: %w", ErrDatoInvalido, err)
	case codigoTablaFalta:
		return fmt.Errorf("faltan migraciones: %w", err)
	}
	return err
}

// esSinFilas indica si la consulta :one no encontró la fila.
func esSinFilas(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// uuidDe convierte un UUID en texto al tipo de pgx. Un texto vacío es NULL.
func uuidDe(texto string) (pgtype.UUID, error) {
	var id pgtype.UUID
	if texto == "" {
		return id, nil
	}
	if err := id.Scan(texto); err != nil {
		return id, fmt.Errorf("%w: uuid %q", ErrDatoInvalido, texto)
	}
	return id, nil
}

// textoDe devuelve el UUID en texto, o "" si es NULL.
func textoDe(id pgtype.UUID) string {
	if !id.Valid {
		return ""
	}
	return id.String()
}
