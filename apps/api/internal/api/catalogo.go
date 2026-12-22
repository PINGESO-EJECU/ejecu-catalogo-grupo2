package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/service"
	"github.com/danielgtaylor/huma/v2"
)

// Permisos del catálogo. Quedan declarados en el contrato con x-permiso; la validación del JWT llega en el Hito 2.
const (
	permisoOperar      = "catalogo:operar"
	permisoAdministrar = "catalogo:administrar"
)

// EntradaConsultarCatalogo define los filtros y la paginación.
type EntradaConsultarCatalogo struct {
	CategoriaID    string `query:"categoria_id" required:"false" format:"uuid" example:"6b7c8d9e-0f1a-4b2c-9d3e-4f5a6b7c8d9e" doc:"Filtrar por categoría (UUID)"`
	Categoria      string `query:"categoria" required:"false" deprecated:"true" doc:"Obsoleto: usar categoria_id. Filtrar por nombre de categoría"`
	Pagina         int    `query:"pagina" minimum:"1" default:"1" doc:"Número de página, desde 1"`
	Tamano         int    `query:"tamano" minimum:"1" maximum:"100" default:"20" doc:"Productos por página"`
	IncluirOcultos bool   `query:"incluir_ocultos" default:"false" doc:"Si es true, incluye también los productos ocultos (solo para administración)"`
}

// SalidaConsultarCatalogo contiene la página de ítems vendibles y el total.
type SalidaConsultarCatalogo struct {
	Total int `header:"X-Total-Count" doc:"Cantidad total de productos vendibles que cumplen el filtro"`
	Body  []service.ItemCatalogo
}

// EntradaDetalleItemCatalogo define el parámetro de ruta.
type EntradaDetalleItemCatalogo struct {
	ID string `path:"id" format:"uuid" example:"3f2c9a1e-7b4d-4c8e-9a6f-1d2e3b4c5a60" doc:"Identificador único del producto (UUID)"`
}

// EntradaAgregarProductoCatalogo define el cuerpo para agregar un producto al catálogo.
type EntradaAgregarProductoCatalogo struct {
	Body struct {
		ProductoID string `json:"producto_id" format:"uuid" example:"3f2c9a1e-7b4d-4c8e-9a6f-1d2e3b4c5a60" doc:"Identificador UUID del producto en el Servicio de Productos"`
		Visible    *bool  `json:"visible,omitempty" required:"false" default:"true" example:"true" doc:"Si el producto queda visible en el catálogo. Por defecto, true"`
	}
}

// EntradaActualizarVisibilidadCatalogo define el parámetro de ruta y cuerpo para PATCH /api/catalogo/{id}.
type EntradaActualizarVisibilidadCatalogo struct {
	ID   string `path:"id" format:"uuid" example:"3f2c9a1e-7b4d-4c8e-9a6f-1d2e3b4c5a60" doc:"Identificador único del producto (UUID)"`
	Body struct {
		Visible *bool  `json:"visible" required:"true" example:"false" doc:"Indica si el producto queda visible en el catálogo"`
		Version *int32 `json:"version,omitempty" required:"false" minimum:"1" example:"1" doc:"Versión leída de la publicación (campo version del ítem). Si no coincide con la guardada, responde 409 y no cambia nada"`
	}
}

// SalidaEliminarItemCatalogo devuelve 204 sin cuerpo.
type SalidaEliminarItemCatalogo struct {
	Status int
}

// SalidaListarDisponibles devuelve los productos vendibles aún no publicados.
type SalidaListarDisponibles struct {
	Body []service.ProductoDisponible
}

// SalidaDetalleItemCatalogo devuelve el detalle del producto.
type SalidaDetalleItemCatalogo struct {
	Body service.ItemCatalogo
}

// SalidaAgregarProductoCatalogo devuelve el producto agregado al catálogo.
type SalidaAgregarProductoCatalogo struct {
	Status int
	Body   service.ItemCatalogo
}

// SalidaConsultarCategorias devuelve la lista de categorías.
type SalidaConsultarCategorias struct {
	Body []service.Categoria
}

// RegistrarCatalogo publica las rutas de consulta y administración del catálogo vendible.
func RegistrarCatalogo(servidor huma.API, catalogo *service.Catalogo) {
	// GET /api/catalogo
	huma.Register(servidor, huma.Operation{
		OperationID: "consultar-catalogo",
		Method:      http.MethodGet,
		Path:        "/api/catalogo",
		Summary:     "Listar productos vendibles",
		Description: "Retorna los productos que se pueden vender y tienen stock, según el Servicio de Stock, con filtro opcional por categoría y paginación. El total va en el encabezado X-Total-Count.",
		Tags:        []string{"Catálogo"},
		Errors:      []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusServiceUnavailable},
		Extensions:  map[string]any{"x-permiso": permisoOperar},
	}, func(ctx context.Context, entrada *EntradaConsultarCatalogo) (*SalidaConsultarCatalogo, error) {
		filtro := service.Filtro{
			CategoriaID:    entrada.CategoriaID,
			Categoria:      entrada.Categoria,
			IncluirOcultos: entrada.IncluirOcultos,
		}
		resultado, err := catalogo.Consultar(ctx, filtro, service.Pagina{Numero: entrada.Pagina, Tamano: entrada.Tamano})
		if err != nil {
			return nil, errorHTTP(ctx, err, "Error al consultar el catálogo")
		}
		return &SalidaConsultarCatalogo{Total: resultado.Total, Body: resultado.Items}, nil
	})
	marcarParametroObsoleto(servidor, "/api/catalogo", "categoria")

	// POST /api/catalogo
	huma.Register(servidor, huma.Operation{
		OperationID:   "agregar-producto-catalogo",
		Method:        http.MethodPost,
		Path:          "/api/catalogo",
		Summary:       "Agregar producto al catálogo",
		Description:   "Publica en el catálogo un producto existente del Servicio de Productos. Los datos del producto (nombre, precio, categorías) los entrega Productos; el stock, Stock.",
		Tags:          []string{"Catálogo"},
		DefaultStatus: http.StatusCreated,
		Errors:        []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusConflict, http.StatusServiceUnavailable},
		Extensions:    map[string]any{"x-permiso": permisoAdministrar},
	}, func(ctx context.Context, entrada *EntradaAgregarProductoCatalogo) (*SalidaAgregarProductoCatalogo, error) {
		visible := entrada.Body.Visible == nil || *entrada.Body.Visible
		item, err := catalogo.AgregarProducto(ctx, service.EntradaAgregarProducto{
			ProductoID: entrada.Body.ProductoID,
			Visible:    visible,
		})
		if err != nil {
			return nil, errorHTTP(ctx, err, "Error al agregar producto al catálogo")
		}
		return &SalidaAgregarProductoCatalogo{Status: http.StatusCreated, Body: item}, nil
	})

	// GET /api/catalogo/{id}
	huma.Register(servidor, huma.Operation{
		OperationID: "obtener-item-catalogo",
		Method:      http.MethodGet,
		Path:        "/api/catalogo/{id}",
		Summary:     "Detalle de un producto en catálogo",
		Description: "Obtiene los detalles comerciales y el stock de un producto vendible. Responde 404 si el producto no existe, no se puede vender o no tiene stock.",
		Tags:        []string{"Catálogo"},
		Errors:      []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusServiceUnavailable},
		Extensions:  map[string]any{"x-permiso": permisoOperar},
	}, func(ctx context.Context, entrada *EntradaDetalleItemCatalogo) (*SalidaDetalleItemCatalogo, error) {
		item, err := catalogo.Obtener(ctx, entrada.ID)
		if err != nil {
			return nil, errorHTTP(ctx, err, "Error al obtener detalle del producto")
		}
		return &SalidaDetalleItemCatalogo{Body: item}, nil
	})

	// GET /api/categorias
	huma.Register(servidor, huma.Operation{
		OperationID: "consultar-categorias",
		Method:      http.MethodGet,
		Path:        "/api/categorias",
		Summary:     "Listar categorías del catálogo",
		Description: "Retorna las categorías de productos disponibles.",
		Tags:        []string{"Catálogo"},
		Errors:      []int{http.StatusUnauthorized, http.StatusForbidden},
		Extensions:  map[string]any{"x-permiso": permisoOperar},
	}, func(ctx context.Context, entrada *struct{}) (*SalidaConsultarCategorias, error) {
		categorias, err := catalogo.Categorias(ctx)
		if err != nil {
			return nil, errorHTTP(ctx, err, "Error al consultar categorías")
		}
		return &SalidaConsultarCategorias{Body: categorias}, nil
	})

	// GET /api/catalogo/disponibles
	huma.Register(servidor, huma.Operation{
		OperationID: "listar-productos-disponibles",
		Method:      http.MethodGet,
		Path:        "/api/catalogo/disponibles",
		Summary:     "Listar productos vendibles aún no publicados",
		Description: "Retorna los productos del Servicio de Productos con permite_venta = true que todavía no han sido agregados al catálogo.",
		Tags:        []string{"Catálogo"},
		Errors:      []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusServiceUnavailable},
		Extensions:  map[string]any{"x-permiso": permisoAdministrar},
	}, func(ctx context.Context, entrada *struct{}) (*SalidaListarDisponibles, error) {
		items, err := catalogo.ListarDisponibles(ctx)
		if err != nil {
			return nil, errorHTTP(ctx, err, "Error al consultar productos disponibles")
		}
		return &SalidaListarDisponibles{Body: items}, nil
	})

	// PATCH /api/catalogo/{id}
	huma.Register(servidor, huma.Operation{
		OperationID: "actualizar-visibilidad-catalogo",
		Method:      http.MethodPatch,
		Path:        "/api/catalogo/{id}",
		Summary:     "Cambiar visibilidad de un producto en catálogo",
		Description: "Actualiza si un producto ya publicado en el catálogo está visible para la venta. Con `version`, el cambio solo se aplica si nadie modificó la publicación desde que se leyó; si no, responde 409.",
		Tags:        []string{"Catálogo"},
		Errors:      []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusConflict, http.StatusServiceUnavailable},
		Extensions:  map[string]any{"x-permiso": permisoAdministrar},
	}, func(ctx context.Context, entrada *EntradaActualizarVisibilidadCatalogo) (*SalidaDetalleItemCatalogo, error) {
		item, err := catalogo.CambiarVisibilidad(ctx, entrada.ID, *entrada.Body.Visible, entrada.Body.Version)
		if err != nil {
			return nil, errorHTTP(ctx, err, "Error al actualizar visibilidad del producto")
		}
		return &SalidaDetalleItemCatalogo{Body: item}, nil
	})

	// DELETE /api/catalogo/{id}
	huma.Register(servidor, huma.Operation{
		OperationID:   "eliminar-item-catalogo",
		Method:        http.MethodDelete,
		Path:          "/api/catalogo/{id}",
		Summary:       "Eliminar producto del catálogo",
		Description:   "Quita un producto publicado del catálogo vendible.",
		Tags:          []string{"Catálogo"},
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusServiceUnavailable},
		Extensions:    map[string]any{"x-permiso": permisoAdministrar},
	}, func(ctx context.Context, entrada *EntradaDetalleItemCatalogo) (*SalidaEliminarItemCatalogo, error) {
		if err := catalogo.EliminarProducto(ctx, entrada.ID); err != nil {
			return nil, errorHTTP(ctx, err, "Error al eliminar producto del catálogo")
		}
		return &SalidaEliminarItemCatalogo{Status: http.StatusNoContent}, nil
	})
}

// marcarParametroObsoleto marca un parámetro como deprecated en el contrato. El tag
// deprecated de Huma solo lo marca en el schema del parámetro, no en el parámetro.
func marcarParametroObsoleto(servidor huma.API, ruta, nombre string) {
	for _, p := range servidor.OpenAPI().Paths[ruta].Get.Parameters {
		if p.Name == nombre {
			p.Deprecated = true
		}
	}
}

// errorHTTP traduce los errores del service a RFC 9457 sin exponer el detalle
// interno, que queda solo en el log (modo de falla 8).
func errorHTTP(ctx context.Context, err error, mensaje string) error {
	switch {
	case errors.Is(err, service.ErrProductoNoEncontrado):
		return huma.Error404NotFound("Producto no encontrado en el catálogo")
	case errors.Is(err, service.ErrProductoYaEnCatalogo):
		return huma.Error409Conflict("El producto ya está agregado en el catálogo")
	case errors.Is(err, service.ErrVersionDesactualizada):
		return huma.Error409Conflict("La publicación cambió desde que se leyó; vuelve a cargarla")
	case errors.Is(err, service.ErrNoAutenticado):
		return huma.Error401Unauthorized("Sesión ausente o inválida")
	case errors.Is(err, service.ErrSinPermiso):
		return huma.Error403Forbidden("Sin permiso para consultar el stock del catálogo")
	case errors.Is(err, service.ErrDependenciaNoDisponible):
		slog.WarnContext(ctx, mensaje, "error", err)
		return huma.Error503ServiceUnavailable("El Servicio de Stock no está disponible")
	default:
		slog.ErrorContext(ctx, mensaje, "error", err)
		return huma.Error500InternalServerError(mensaje)
	}
}
