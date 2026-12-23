package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/repository"
	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/service"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// Postgres cumple service.Publicaciones.
var _ service.Publicaciones = Postgres{}

// Publicar guarda que el catálogo publica el producto, con versión 1. Devuelve
// service.ErrProductoYaEnCatalogo si ya estaba publicado.
func (p Postgres) Publicar(ctx context.Context, productoID string, visible bool) (service.Publicacion, error) {
	id, err := uuidDe(productoID)
	if err != nil {
		return service.Publicacion{}, err
	}
	fila, err := p.consultas().PublicarProducto(ctx, repository.PublicarProductoParams{ProductoID: id, Visible: visible})
	if esUnico(err) {
		return service.Publicacion{}, service.ErrProductoYaEnCatalogo
	}
	if err != nil {
		return service.Publicacion{}, fmt.Errorf("publicar producto: %w", err)
	}
	return service.Publicacion{ProductoID: fila.ProductoID.String(), Visible: fila.Visible, Version: fila.Version}, nil
}

// Visibles devuelve las publicaciones visibles, en orden de publicación.
func (p Postgres) Visibles(ctx context.Context) ([]service.Publicacion, error) {
	filas, err := p.consultas().ListarVisibles(ctx)
	if err != nil {
		return nil, fmt.Errorf("listar publicaciones: %w", err)
	}
	publicaciones := make([]service.Publicacion, len(filas))
	for i, f := range filas {
		publicaciones[i] = service.Publicacion{ProductoID: f.ProductoID.String(), Visible: true, Version: f.Version}
	}
	return publicaciones, nil
}

// Todas devuelve todas las publicaciones (visibles y ocultas), en orden de publicación.
func (p Postgres) Todas(ctx context.Context) ([]service.Publicacion, error) {
	filas, err := p.consultas().ListarTodas(ctx)
	if err != nil {
		return nil, fmt.Errorf("listar publicaciones: %w", err)
	}
	publicaciones := make([]service.Publicacion, len(filas))
	for i, f := range filas {
		publicaciones[i] = service.Publicacion{
			ProductoID: f.ProductoID.String(),
			Visible:    f.Visible,
			Version:    f.Version,
		}
	}
	return publicaciones, nil
}

// EstaVisible devuelve la publicación y si está publicada y visible. Un id que no
// es UUID no está publicado.
func (p Postgres) EstaVisible(ctx context.Context, productoID string) (service.Publicacion, bool, error) {
	id, err := uuidDe(productoID)
	if err != nil {
		return service.Publicacion{}, false, nil
	}
	fila, err := p.consultas().ObtenerPublicacion(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return service.Publicacion{}, false, nil
	}
	if err != nil {
		return service.Publicacion{}, false, fmt.Errorf("obtener publicación: %w", err)
	}
	pub := service.Publicacion{ProductoID: fila.ProductoID.String(), Visible: fila.Visible, Version: fila.Version}
	return pub, fila.Visible, nil
}

// CambiarVisibilidad actualiza la visibilidad y sube la versión en una sola
// sentencia. Si se indica version y no coincide, no cambia nada y devuelve
// service.ErrVersionDesactualizada; si el producto no está publicado,
// service.ErrProductoNoEncontrado.
func (p Postgres) CambiarVisibilidad(ctx context.Context, productoID string, visible bool, version *int32) (service.Publicacion, error) {
	id, err := uuidDe(productoID)
	if err != nil {
		return service.Publicacion{}, service.ErrProductoNoEncontrado
	}
	params := repository.ActualizarVisibilidadParams{ProductoID: id, Visible: visible}
	if version != nil {
		params.Version = pgtype.Int4{Int32: *version, Valid: true}
	}
	fila, err := p.consultas().ActualizarVisibilidad(ctx, params)
	if errors.Is(err, pgx.ErrNoRows) {
		// No se actualizó: o no está publicado, o la versión no coincide.
		if _, errObtener := p.consultas().ObtenerPublicacion(ctx, id); errors.Is(errObtener, pgx.ErrNoRows) {
			return service.Publicacion{}, service.ErrProductoNoEncontrado
		} else if errObtener != nil {
			return service.Publicacion{}, fmt.Errorf("obtener publicación: %w", errObtener)
		}
		return service.Publicacion{}, service.ErrVersionDesactualizada
	}
	if err != nil {
		return service.Publicacion{}, fmt.Errorf("actualizar visibilidad: %w", err)
	}
	return service.Publicacion{ProductoID: fila.ProductoID.String(), Visible: fila.Visible, Version: fila.Version}, nil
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
