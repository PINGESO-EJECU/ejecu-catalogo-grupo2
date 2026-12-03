package stock_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/clientes/stock"
	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/service"
	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/sesion"
)

const idProducto = "3f2c9a1e-7b4d-4c8e-9a6f-1d2e3b4c5a60"

func servidorStock(t *testing.T, manejador http.HandlerFunc) *stock.Fuente {
	t.Helper()
	servidor := httptest.NewServer(manejador)
	t.Cleanup(servidor.Close)
	fuente, err := stock.NuevaFuente(servidor.URL, 500*time.Millisecond)
	if err != nil {
		t.Fatalf("no se pudo crear el cliente: %v", err)
	}
	return fuente
}

func responder(estado int, cuerpo string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		tipo := "application/json"
		if estado >= 400 {
			tipo = "application/problem+json"
		}
		w.Header().Set("Content-Type", tipo)
		w.WriteHeader(estado)
		_, _ = w.Write([]byte(cuerpo))
	}
}

func TestStockDeConvierteLaRespuesta(t *testing.T) {
	var ruta, autorizacion, requestID string
	fuente := servidorStock(t, func(w http.ResponseWriter, r *http.Request) {
		ruta = r.URL.Path
		autorizacion = r.Header.Get("Authorization")
		requestID = r.Header.Get("X-Request-Id")
		responder(http.StatusOK, `{"producto_id":"`+idProducto+`","cantidad":18,"version":3,"actualizado_en":"2026-11-22T12:00:00Z"}`)(w, r)
	})
	ctx := sesion.Con(context.Background(), sesion.Credenciales{Token: "jwt-prueba", RequestID: "req-1"})

	e, err := fuente.StockDe(ctx, idProducto)
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if e.Stock != 18 || !e.ActualizadoEn.Equal(time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("existencia convertida: %+v", e)
	}
	if ruta != "/api/v1/existencias/"+idProducto {
		t.Fatalf("ruta llamada: %s", ruta)
	}
	if autorizacion != "Bearer jwt-prueba" || requestID != "req-1" {
		t.Fatalf("no se reenviaron las credenciales: Authorization=%q X-Request-Id=%q", autorizacion, requestID)
	}
}

func TestStockDeTraduceErrores(t *testing.T) {
	casos := []struct {
		estado   int
		esperado error
	}{
		{http.StatusNotFound, service.ErrProductoNoEncontrado},
		{http.StatusUnauthorized, service.ErrNoAutenticado},
		{http.StatusForbidden, service.ErrSinPermiso},
		{http.StatusInternalServerError, service.ErrDependenciaNoDisponible},
		{http.StatusServiceUnavailable, service.ErrDependenciaNoDisponible},
	}
	for _, caso := range casos {
		t.Run(http.StatusText(caso.estado), func(t *testing.T) {
			fuente := servidorStock(t, responder(caso.estado, fmt.Sprintf(`{"title":"error","status":%d}`, caso.estado)))
			if _, err := fuente.StockDe(context.Background(), idProducto); !errors.Is(err, caso.esperado) {
				t.Fatalf("se esperaba %v, obtenido %v", caso.esperado, err)
			}
		})
	}
}

func TestStockDeRespetaElTimeout(t *testing.T) {
	fuente := servidorStock(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(2 * time.Second):
		case <-r.Context().Done():
		}
	})
	inicio := time.Now()
	_, err := fuente.StockDe(context.Background(), idProducto)
	if !errors.Is(err, service.ErrDependenciaNoDisponible) {
		t.Fatalf("se esperaba ErrDependenciaNoDisponible, obtenido %v", err)
	}
	if time.Since(inicio) > time.Second {
		t.Fatalf("la llamada no se cortó en el timeout: tardó %v", time.Since(inicio))
	}
}

func TestStockDeConServicioCaido(t *testing.T) {
	servidor := httptest.NewServer(http.NotFoundHandler())
	url := servidor.URL
	servidor.Close()
	fuente, err := stock.NuevaFuente(url, 500*time.Millisecond)
	if err != nil {
		t.Fatalf("no se pudo crear el cliente: %v", err)
	}
	if _, err := fuente.StockDe(context.Background(), idProducto); !errors.Is(err, service.ErrDependenciaNoDisponible) {
		t.Fatalf("se esperaba ErrDependenciaNoDisponible, obtenido %v", err)
	}
}

func TestStockDeConIdInvalido(t *testing.T) {
	llamado := false
	fuente := servidorStock(t, func(http.ResponseWriter, *http.Request) { llamado = true })
	if _, err := fuente.StockDe(context.Background(), "prod-101"); !errors.Is(err, service.ErrProductoNoEncontrado) {
		t.Fatalf("se esperaba ErrProductoNoEncontrado, obtenido %v", err)
	}
	if llamado {
		t.Fatal("no debe llamar a Stock con un id que no es UUID")
	}
}

// listadoStock simula GET /api/v1/existencias con `total` productos numerados
// (idDe(i) tiene cantidad i) y guarda cada página pedida.
type listadoStock struct {
	mu           sync.Mutex
	total        int
	paginas      []string
	autorizacion string
}

func idDe(i int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", i) }

func (l *listadoStock) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/api/v1/existencias" {
		http.NotFound(w, r)
		return
	}
	limite, _ := strconv.Atoi(r.URL.Query().Get("limite"))
	desde, _ := strconv.Atoi(r.URL.Query().Get("desplazamiento"))
	l.mu.Lock()
	l.paginas = append(l.paginas, fmt.Sprintf("limite=%d desplazamiento=%d", limite, desde))
	l.autorizacion = r.Header.Get("Authorization")
	l.mu.Unlock()
	datos := []map[string]any{}
	for i := desde; i < min(desde+limite, l.total); i++ {
		datos = append(datos, map[string]any{"producto_id": idDe(i), "cantidad": i, "version": 1, "actualizado_en": "2026-11-22T12:00:00Z"})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"datos": datos, "total": l.total})
}

func TestExistenciasRecorreLasPaginasDeA100(t *testing.T) {
	listado := &listadoStock{total: 250}
	fuente := servidorStock(t, listado.ServeHTTP)
	desconocido := "00000000-0000-4000-8000-999999999999"
	enMayusculas := strings.ToUpper(idDe(249))
	ctx := sesion.Con(context.Background(), sesion.Credenciales{Token: "jwt-prueba"})

	existencias, err := fuente.Existencias(ctx, []string{idDe(5), idDe(150), enMayusculas, desconocido})
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	esperadas := []string{"limite=100 desplazamiento=0", "limite=100 desplazamiento=100", "limite=100 desplazamiento=200"}
	if fmt.Sprint(listado.paginas) != fmt.Sprint(esperadas) {
		t.Fatalf("páginas pedidas: %v", listado.paginas)
	}
	if len(existencias) != 3 || existencias[idDe(5)].Stock != 5 || existencias[idDe(150)].Stock != 150 || existencias[enMayusculas].Stock != 249 {
		t.Fatalf("existencias: %+v", existencias)
	}
	if _, ok := existencias[desconocido]; ok {
		t.Fatal("un id que Stock no lista no debe venir en el mapa")
	}
	if !existencias[idDe(5)].ActualizadoEn.Equal(time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("actualizado_en: %v", existencias[idDe(5)].ActualizadoEn)
	}
	if listado.autorizacion != "Bearer jwt-prueba" {
		t.Fatalf("no se reenvió el JWT: %q", listado.autorizacion)
	}
}

func TestExistenciasParaApenasEncuentraTodos(t *testing.T) {
	listado := &listadoStock{total: 1000}
	fuente := servidorStock(t, listado.ServeHTTP)

	if _, err := fuente.Existencias(context.Background(), []string{idDe(3), idDe(99)}); err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if len(listado.paginas) != 1 {
		t.Fatalf("con todos los ids en la primera página no hay que pedir más: %v", listado.paginas)
	}
}

func TestExistenciasSinIdsNoLlamaAStock(t *testing.T) {
	listado := &listadoStock{total: 10}
	fuente := servidorStock(t, listado.ServeHTTP)

	existencias, err := fuente.Existencias(context.Background(), nil)
	if err != nil || len(existencias) != 0 || len(listado.paginas) != 0 {
		t.Fatalf("existencias=%v err=%v páginas=%v", existencias, err, listado.paginas)
	}
}

func TestExistenciasNoQuedaEnCicloConUnaPaginaVacia(t *testing.T) {
	var paginas int
	fuente := servidorStock(t, func(w http.ResponseWriter, r *http.Request) {
		paginas++
		// total dice 1000, pero la página viene vacía (o null).
		responder(http.StatusOK, `{"datos":null,"total":1000}`)(w, r)
	})

	existencias, err := fuente.Existencias(context.Background(), []string{idDe(1)})
	if err != nil || len(existencias) != 0 || paginas != 1 {
		t.Fatalf("existencias=%v err=%v páginas=%d", existencias, err, paginas)
	}
}

func TestExistenciasTraduceErrores(t *testing.T) {
	casos := []struct {
		estado   int
		esperado error
	}{
		{http.StatusUnauthorized, service.ErrNoAutenticado},
		{http.StatusForbidden, service.ErrSinPermiso},
		{http.StatusUnprocessableEntity, service.ErrDependenciaNoDisponible},
		{http.StatusInternalServerError, service.ErrDependenciaNoDisponible},
		{http.StatusServiceUnavailable, service.ErrDependenciaNoDisponible},
	}
	for _, caso := range casos {
		t.Run(http.StatusText(caso.estado), func(t *testing.T) {
			fuente := servidorStock(t, responder(caso.estado, fmt.Sprintf(`{"title":"error","status":%d}`, caso.estado)))
			if _, err := fuente.Existencias(context.Background(), []string{idDe(1)}); !errors.Is(err, caso.esperado) {
				t.Fatalf("se esperaba %v, obtenido %v", caso.esperado, err)
			}
		})
	}
}

func TestExistenciasConServicioCaido(t *testing.T) {
	servidor := httptest.NewServer(http.NotFoundHandler())
	url := servidor.URL
	servidor.Close()
	fuente, err := stock.NuevaFuente(url, 500*time.Millisecond)
	if err != nil {
		t.Fatalf("no se pudo crear el cliente: %v", err)
	}
	if _, err := fuente.Existencias(context.Background(), []string{idDe(1)}); !errors.Is(err, service.ErrDependenciaNoDisponible) {
		t.Fatalf("se esperaba ErrDependenciaNoDisponible, obtenido %v", err)
	}
}
