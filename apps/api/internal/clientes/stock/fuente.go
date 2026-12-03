package stock

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/service"
	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/sesion"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

// Fuente adapta el cliente generado (stock.gen.go) a service.FuenteStock. Traduce las respuestas de Stock a los errores del service y
// reenvía el JWT y X-Request-Id de la request original.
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

// StockDe consulta GET /api/v1/existencias/{producto_id}.
func (f *Fuente) StockDe(ctx context.Context, productoID string) (service.Existencia, error) {
	var id openapi_types.UUID
	if err := id.UnmarshalText([]byte(productoID)); err != nil {
		return service.Existencia{}, fmt.Errorf("%w: id %q no es UUID", service.ErrProductoNoEncontrado, productoID)
	}
	respuesta, err := f.cliente.ConsultarExistenciaWithResponse(ctx, id, sesion.Reenviar)
	if err != nil {
		return service.Existencia{}, fmt.Errorf("%w: %v", service.ErrDependenciaNoDisponible, err)
	}
	switch respuesta.StatusCode() {
	case http.StatusOK:
		if respuesta.JSON200 == nil {
			return service.Existencia{}, fmt.Errorf("%w: Stock respondió 200 sin cuerpo JSON", service.ErrDependenciaNoDisponible)
		}
		return service.Existencia{
			Stock:         respuesta.JSON200.Cantidad,
			ActualizadoEn: respuesta.JSON200.ActualizadoEn,
		}, nil
	case http.StatusNotFound:
		return service.Existencia{}, service.ErrProductoNoEncontrado
	default:
		return service.Existencia{}, errorDeEstado(respuesta.StatusCode())
	}
}

const (
	// limiteExistencias es el máximo de ítems por página que acepta Stock.
	limiteExistencias = 100
	// desplazamientoMaximo es el máximo `desplazamiento` que acepta Stock.
	desplazamientoMaximo = 1_000_000
)

// Existencias consulta GET /api/v1/existencias de a 100 y devuelve el stock de los
// ids pedidos que aparecen en el listado. Deja de paginar apenas encontró todos o
// cuando se acaba el listado. Los ids que Stock no lista no vienen en el mapa.
func (f *Fuente) Existencias(ctx context.Context, ids []string) (map[string]service.Existencia, error) {
	resultado := make(map[string]service.Existencia, len(ids))
	// Stock devuelve los UUID en minúsculas; se busca por esa forma y se responde
	// con el id tal como se pidió.
	pendientes := make(map[string]string, len(ids))
	for _, id := range ids {
		pendientes[strings.ToLower(id)] = id
	}
	limite := int64(limiteExistencias)
	for desplazamiento := int64(0); len(pendientes) > 0; {
		if desplazamiento > desplazamientoMaximo {
			slog.WarnContext(ctx, "El listado de Stock supera el desplazamiento máximo; los productos restantes quedan sin stock", "pendientes", len(pendientes))
			break
		}
		respuesta, err := f.cliente.ListarExistenciasWithResponse(ctx, &ListarExistenciasParams{Limite: &limite, Desplazamiento: &desplazamiento}, sesion.Reenviar)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", service.ErrDependenciaNoDisponible, err)
		}
		if respuesta.StatusCode() != http.StatusOK {
			return nil, errorDeEstado(respuesta.StatusCode())
		}
		if respuesta.JSON200 == nil {
			return nil, fmt.Errorf("%w: Stock respondió 200 sin cuerpo JSON", service.ErrDependenciaNoDisponible)
		}
		var datos []Existencia
		if respuesta.JSON200.Datos != nil {
			datos = *respuesta.JSON200.Datos
		}
		for _, e := range datos {
			clave := e.ProductoId.String()
			if id, ok := pendientes[clave]; ok {
				resultado[id] = service.Existencia{Stock: e.Cantidad, ActualizadoEn: e.ActualizadoEn}
				delete(pendientes, clave)
			}
		}
		desplazamiento += int64(len(datos))
		// Una página vacía corta el ciclo aunque `total` diga otra cosa.
		if len(datos) == 0 || desplazamiento >= respuesta.JSON200.Total {
			break
		}
	}
	return resultado, nil
}

// errorDeEstado traduce un código de Stock distinto de 200 y 404 a los errores del service.
func errorDeEstado(estado int) error {
	switch estado {
	case http.StatusUnauthorized:
		return service.ErrNoAutenticado
	case http.StatusForbidden:
		return service.ErrSinPermiso
	default:
		return fmt.Errorf("%w: Stock respondió %d", service.ErrDependenciaNoDisponible, estado)
	}
}
