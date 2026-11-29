package store

import (
	"context"
	"fmt"

	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/repository"
	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/service"
)

// Postgres cumple service.FuenteProductos: el catálogo se lee desde la base.
var _ service.FuenteProductos = Postgres{}

// NuevoItem son los datos para insertar un ítem en el catálogo. Precio va en
// pesos chilenos (CLP), IVA incluido.
type NuevoItem struct {
	ID           string
	SKU          string
	Nombre       string
	Descripcion  string
	CategoriaID  string
	Precio       int64
	PermiteVenta bool
}

// InsertarCategoria guarda una categoría. Devuelve ErrDuplicado si el id o el
// nombre ya existen.
func (p Postgres) InsertarCategoria(ctx context.Context, c service.Categoria) (service.Categoria, error) {
	id, err := uuidDe(c.ID)
	if err != nil {
		return service.Categoria{}, err
	}
	fila, err := p.consultas().InsertarCategoria(ctx, repository.InsertarCategoriaParams{ID: id, Nombre: c.Nombre})
	if err != nil {
		return service.Categoria{}, fmt.Errorf("insertar categoría: %w", traducir(err))
	}
	return service.Categoria{ID: textoDe(fila.ID), Nombre: fila.Nombre}, nil
}

// InsertarItem guarda un ítem del catálogo. Devuelve ErrDuplicado si el id o el
// SKU ya existen, ErrCategoriaInexistente si la categoría no existe y
// ErrDatoInvalido si el precio no es mayor que 0 o falta un texto obligatorio.
func (p Postgres) InsertarItem(ctx context.Context, item NuevoItem) (service.ProductoBase, error) {
	id, err := uuidDe(item.ID)
	if err != nil {
		return service.ProductoBase{}, err
	}
	categoria, err := uuidDe(item.CategoriaID)
	if err != nil {
		return service.ProductoBase{}, err
	}
	fila, err := p.consultas().InsertarItemCatalogo(ctx, repository.InsertarItemCatalogoParams{
		ID:           id,
		Sku:          item.SKU,
		Nombre:       item.Nombre,
		Descripcion:  item.Descripcion,
		CategoriaID:  categoria,
		Precio:       item.Precio,
		PermiteVenta: item.PermiteVenta,
	})
	if err != nil {
		return service.ProductoBase{}, fmt.Errorf("insertar ítem: %w", traducir(err))
	}
	return service.ProductoBase{
		ID:           textoDe(fila.ID),
		SKU:          fila.Sku,
		Nombre:       fila.Nombre,
		Descripcion:  fila.Descripcion,
		CategoriaIDs: []string{textoDe(fila.CategoriaID)},
		Precio:       fila.Precio,
		PermiteVenta: fila.PermiteVenta,
	}, nil
}

// ListarProductos devuelve los ítems del catálogo ordenados por nombre, filtrados
// por categoría y por permite_venta si se pide.
func (p Postgres) ListarProductos(ctx context.Context, filtro service.FiltroProductos) ([]service.ProductoBase, error) {
	categoria, err := uuidDe(filtro.CategoriaID)
	if err != nil {
		return nil, err
	}
	filas, err := p.consultas().ListarItemsCatalogo(ctx, repository.ListarItemsCatalogoParams{
		CategoriaID:   categoria,
		SoloVendibles: filtro.SoloVendibles,
	})
	if err != nil {
		return nil, fmt.Errorf("listar catálogo: %w", traducir(err))
	}
	productos := make([]service.ProductoBase, len(filas))
	for i, f := range filas {
		productos[i] = productoDe(repository.ObtenerItemCatalogoRow(f))
	}
	return productos, nil
}

// ObtenerProducto busca un ítem por id. Devuelve service.ErrProductoNoEncontrado
// si no existe o si el id no es un UUID.
func (p Postgres) ObtenerProducto(ctx context.Context, id string) (service.ProductoBase, error) {
	uuid, err := uuidDe(id)
	if err != nil || !uuid.Valid {
		return service.ProductoBase{}, service.ErrProductoNoEncontrado
	}
	fila, err := p.consultas().ObtenerItemCatalogo(ctx, uuid)
	if esSinFilas(err) {
		return service.ProductoBase{}, service.ErrProductoNoEncontrado
	}
	if err != nil {
		return service.ProductoBase{}, fmt.Errorf("obtener ítem: %w", traducir(err))
	}
	return productoDe(fila), nil
}

// ListarCategorias devuelve las categorías ordenadas por nombre.
func (p Postgres) ListarCategorias(ctx context.Context) ([]service.Categoria, error) {
	filas, err := p.consultas().ListarCategorias(ctx)
	if err != nil {
		return nil, fmt.Errorf("listar categorías: %w", traducir(err))
	}
	categorias := make([]service.Categoria, len(filas))
	for i, f := range filas {
		categorias[i] = service.Categoria{ID: textoDe(f.ID), Nombre: f.Nombre}
	}
	return categorias, nil
}

func productoDe(f repository.ObtenerItemCatalogoRow) service.ProductoBase {
	return service.ProductoBase{
		ID:           textoDe(f.ID),
		SKU:          f.Sku,
		Nombre:       f.Nombre,
		Descripcion:  f.Descripcion,
		CategoriaIDs: []string{textoDe(f.CategoriaID)},
		Categoria:    f.CategoriaNombre,
		Precio:       f.Precio,
		PermiteVenta: f.PermiteVenta,
	}
}
