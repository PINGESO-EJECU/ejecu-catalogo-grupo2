package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/repository"
	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/service"
	"github.com/jackc/pgx/v5"
)

// Postgres cumple service.Publicaciones.
var _ service.Publicaciones = Postgres{}

// Publicar guarda que el catálogo publica el producto. Devuelve
// service.ErrProductoYaEnCatalogo si ya estaba publicado.
func (p Postgres) Publicar(ctx context.Context, productoID string, visible bool) error {
	id, err := uuidDe(productoID)
	if err != nil {
		return err
	}
	_, err = p.consultas().PublicarProducto(ctx, repository.PublicarProductoParams{ProductoID: id, Visible: visible})
	if esUnico(err) {
		return service.ErrProductoYaEnCatalogo
	}
	if err != nil {
		return fmt.Errorf("publicar producto: %w", err)
	}
	return nil
}

// Visibles devuelve los producto_id publicados y visibles, en orden de publicación.
func (p Postgres) Visibles(ctx context.Context) ([]string, error) {
	filas, err := p.consultas().ListarVisibles(ctx)
	if err != nil {
		return nil, fmt.Errorf("listar publicaciones: %w", err)
	}
	ids := make([]string, len(filas))
	for i, id := range filas {
		ids[i] = id.String()
	}
	return ids, nil
}

// EstaVisible indica si el producto está publicado y visible. Un id que no es
// UUID no está publicado.
func (p Postgres) EstaVisible(ctx context.Context, productoID string) (bool, error) {
	id, err := uuidDe(productoID)
	if err != nil {
		return false, nil
	}
	fila, err := p.consultas().ObtenerPublicacion(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("obtener publicación: %w", err)
	}
	return fila.Visible, nil
}

// CambiarVisibilidad actualiza la visibilidad de una publicación existente.
// Devuelve service.ErrProductoNoEncontrado si el producto no está publicado.
func (p Postgres) CambiarVisibilidad(ctx context.Context, productoID string, visible bool) error {
	id, err := uuidDe(productoID)
	if err != nil {
		return service.ErrProductoNoEncontrado
	}
	filas, err := p.consultas().ActualizarVisibilidad(ctx, repository.ActualizarVisibilidadParams{
		ProductoID: id,
		Visible:    visible,
	})
	if err != nil {
		return fmt.Errorf("actualizar visibilidad: %w", err)
	}
	if filas == 0 {
		return service.ErrProductoNoEncontrado
	}
	return nil
}

// Eliminar quita un producto del catálogo. Devuelve service.ErrProductoNoEncontrado
// si el producto no estaba publicado.
func (p Postgres) Eliminar(ctx context.Context, productoID string) error {
	id, err := uuidDe(productoID)
	if err != nil {
		return service.ErrProductoNoEncontrado
	}
	filas, err := p.consultas().EliminarPublicacion(ctx, id)
	if err != nil {
		return fmt.Errorf("eliminar publicación: %w", err)
	}
	if filas == 0 {
		return service.ErrProductoNoEncontrado
	}
	return nil
}
