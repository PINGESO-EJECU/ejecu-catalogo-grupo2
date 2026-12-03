package store

import (
	"context"
	"crypto/rand"
	"fmt"

	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/repository"
	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/service"
	"github.com/jackc/pgx/v5/pgtype"
)

// Postgres cumple service.Auditoria.
var _ service.Auditoria = Postgres{}

// Registrar guarda en la tabla auditoria quién hizo qué. La fecha la pone la base.
func (p Postgres) Registrar(ctx context.Context, actor, accion string) error {
	id, err := nuevoUUID()
	if err != nil {
		return err
	}
	if err := p.consultas().RegistrarAuditoria(ctx, repository.RegistrarAuditoriaParams{ID: id, Actor: actor, Accion: accion}); err != nil {
		return fmt.Errorf("registrar auditoría: %w", err)
	}
	return nil
}

// nuevoUUID genera un UUID v4 (RFC 9562) con crypto/rand.
func nuevoUUID() (pgtype.UUID, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return pgtype.UUID{}, fmt.Errorf("generar uuid: %w", err)
	}
	b[6] = b[6]&0x0f | 0x40 // versión 4
	b[8] = b[8]&0x3f | 0x80 // variante RFC 9562
	return pgtype.UUID{Bytes: b, Valid: true}, nil
}
