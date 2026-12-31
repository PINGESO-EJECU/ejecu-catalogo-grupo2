package productos

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/service"
	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/sesion"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

// Fuente adapta el cliente generado (productos.gen.go) a service.FuenteProductos.
// Traduce las respuestas del Servicio de Productos (grupo 3) a los errores del
// service y reenvía el JWT y X-Request-Id de la request original.
type Fuente struct {
	cliente *ClientWithResponses
}

// NuevaFuente crea el cliente con timeout explícito (5 s según el DAS).
func NuevaFuente(urlBase string, timeout time.Duration) (*Fuente, error) {
	cliente, err := NewClientWithResponses(urlBase, WithHTTPClient(&http.Client{Timeout: timeout}))
	if err != nil {
		return nil, err
	}
	return &Fuente{cliente: cliente}, nil
}

// ListarProductos consulta GET /api/productos con los filtros de Productos.
// Productos solo lista los productos activos.
func (f *Fuente) ListarProductos(ctx context.Context, filtro service.FiltroProductos) ([]service.ProductoBase, error) {
	params := &ListarProductosParams{}
	if filtro.CategoriaID != "" {
		var id openapi_types.UUID
		if err := id.UnmarshalText([]byte(filtro.CategoriaID)); err != nil {
			// Un filtro que no es UUID no coincide con ninguna categoría.
			return []service.ProductoBase{}, nil
		}
		params.CategoriaId = &id
	}
	if filtro.SoloVendibles {
		vendibles := true
		params.PermiteVenta = &vendibles
	}
	respuesta, err := f.cliente.ListarProductosWithResponse(ctx, params, sesion.Reenviar)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", service.ErrDependenciaNoDisponible, err)
	}
	if respuesta.StatusCode() != http.StatusOK {
		return nil, errorDeEstado(respuesta.StatusCode())
	}
	if respuesta.JSON200 == nil {
		return nil, fmt.Errorf("%w: Productos respondió 200 sin cuerpo JSON", service.ErrDependenciaNoDisponible)
	}
	nombres, err := f.nombresDeCategorias(ctx)
	if err != nil {
		return nil, err
	}
	productos := make([]service.ProductoBase, 0, len(respuesta.JSON200.Productos))
	for _, p := range respuesta.JSON200.Productos {
		if p.Id == nil {
			continue
		}
		productos = append(productos, convertir(p, nombres))
	}
	return productos, nil
}

// ObtenerProducto consulta GET /api/productos/{id}.
func (f *Fuente) ObtenerProducto(ctx context.Context, id string) (service.ProductoBase, error) {
	var uuid openapi_types.UUID
	if err := uuid.UnmarshalText([]byte(id)); err != nil {
		return service.ProductoBase{}, fmt.Errorf("%w: id %q no es UUID", service.ErrProductoNoEncontrado, id)
	}
	respuesta, err := f.cliente.ObtenerProductoWithResponse(ctx, uuid, sesion.Reenviar)
	if err != nil {
		return service.ProductoBase{}, fmt.Errorf("%w: %v", service.ErrDependenciaNoDisponible, err)
	}
	switch respuesta.StatusCode() {
	case http.StatusOK:
	case http.StatusNotFound:
		return service.ProductoBase{}, service.ErrProductoNoEncontrado
	default:
		return service.ProductoBase{}, errorDeEstado(respuesta.StatusCode())
	}
	if respuesta.JSON200 == nil || respuesta.JSON200.Id == nil {
		return service.ProductoBase{}, fmt.Errorf("%w: Productos respondió 200 sin producto", service.ErrDependenciaNoDisponible)
	}
	nombres, err := f.nombresDeCategorias(ctx)
	if err != nil {
		return service.ProductoBase{}, err
	}
	return convertir(*respuesta.JSON200, nombres), nil
}

// ListarCategorias consulta GET /api/categorias.
func (f *Fuente) ListarCategorias(ctx context.Context) ([]service.Categoria, error) {
	respuesta, err := f.cliente.ListarCategoriasWithResponse(ctx, sesion.Reenviar)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", service.ErrDependenciaNoDisponible, err)
	}
	if respuesta.StatusCode() != http.StatusOK {
		return nil, errorDeEstado(respuesta.StatusCode())
	}
	if respuesta.JSON200 == nil {
		return nil, fmt.Errorf("%w: Productos respondió 200 sin cuerpo JSON", service.ErrDependenciaNoDisponible)
	}
	categorias := make([]service.Categoria, 0, len(respuesta.JSON200.Categorias))
	for _, c := range respuesta.JSON200.Categorias {
		if c.Id == nil {
			continue
		}
		categorias = append(categorias, service.Categoria{ID: c.Id.String(), Nombre: c.Nombre})
	}
	return categorias, nil
}

// nombresDeCategorias arma el mapa id → nombre. Productos entrega solo los ids
// de las categorías de cada producto; el nombre llena el campo obsoleto
// `categoria` del catálogo y su filtro por nombre.
func (f *Fuente) nombresDeCategorias(ctx context.Context) (map[string]string, error) {
	categorias, err := f.ListarCategorias(ctx)
	if err != nil {
		return nil, err
	}
	nombres := make(map[string]string, len(categorias))
	for _, c := range categorias {
		nombres[c.ID] = c.Nombre
	}
	return nombres, nil
}

// convertir pasa un producto del contrato de Productos al ProductoBase del service.
// El precio del catálogo es precio_venta (CLP, IVA incluido). Un producto sin
// precio_venta no se puede vender, aunque Productos lo marque con permite_venta.
func convertir(p Producto, nombres map[string]string) service.ProductoBase {
	base := service.ProductoBase{
		ID:           p.Id.String(),
		Nombre:       p.Nombre,
		ImagenURL:    p.ImagenUrl,
		ImagenAlt:    p.ImagenAlt,
		CategoriaIDs: make([]string, 0, len(p.CategoriaIds)),
		PermiteVenta: p.PermiteVenta && p.PrecioVenta != nil,
	}
	if p.Sku != nil {
		base.SKU = *p.Sku
	}
	if p.Descripcion != nil {
		base.Descripcion = *p.Descripcion
	}
	if p.PrecioVenta != nil {
		base.Precio = *p.PrecioVenta
	}
	for _, id := range p.CategoriaIds {
		base.CategoriaIDs = append(base.CategoriaIDs, id.String())
	}
	if len(base.CategoriaIDs) > 0 {
		base.Categoria = nombres[base.CategoriaIDs[0]]
	}
	return base
}

// errorDeEstado traduce un código de Productos distinto de 200 y 404 a los errores del service.
func errorDeEstado(estado int) error {
	switch estado {
	case http.StatusUnauthorized:
		return service.ErrNoAutenticado
	case http.StatusForbidden:
		return service.ErrSinPermiso
	default:
		return fmt.Errorf("%w: Productos respondió %d", service.ErrDependenciaNoDisponible, estado)
	}
}
