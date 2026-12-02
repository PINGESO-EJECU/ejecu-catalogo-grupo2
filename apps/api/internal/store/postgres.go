// Package store es el acceso a PostgreSQL del catálogo. Traduce entre las filas
// que genera sqlc (internal/repository) y los tipos del service. No tiene lógica
// de negocio ni conoce HTTP.
package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/repository"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrIDInvalido: el producto_id no es un UUID.
var ErrIDInvalido = errors.New("producto_id no es un UUID")

// Código SQLSTATE de una restricción UNIQUE o PRIMARY KEY violada.
const codigoUnico = "23505"

// Postgres guarda las publicaciones del catálogo en PostgreSQL con pgx/v5.
type Postgres struct{ Pool *pgxpool.Pool }

func (p Postgres) consultas() *repository.Queries { return repository.New(p.Pool) }

// Disponible confirma que PostgreSQL responde y que las migraciones del catálogo
// están aplicadas. Lo usa GET /readyz.
func (p Postgres) Disponible(ctx context.Context) error {
	if err := p.Pool.Ping(ctx); err != nil {
		return fmt.Errorf("ping a PostgreSQL: %w", err)
	}
	if err := p.consultas().VerificarEsquema(ctx); err != nil {
		return fmt.Errorf("esquema del catálogo: %w", err)
	}
	return nil
}

// esUnico indica si err viene de una restricción UNIQUE o PRIMARY KEY.
func esUnico(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == codigoUnico
}

// uuidDe convierte un UUID en texto al tipo de pgx.
func uuidDe(texto string) (pgtype.UUID, error) {
	var id pgtype.UUID
	if err := id.Scan(texto); err != nil || !id.Valid {
		return pgtype.UUID{}, fmt.Errorf("%w: %q", ErrIDInvalido, texto)
	}
	return id, nil
}
