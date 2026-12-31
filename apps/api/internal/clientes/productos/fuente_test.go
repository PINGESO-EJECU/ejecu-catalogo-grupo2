package productos_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/clientes/productos"
	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/service"
	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/sesion"
)

const (
	idTeclado     = "3f2c9a1e-7b4d-4c8e-9a6f-1d2e3b4c5a60"
	idSinPrecio   = "8a1d4e7b-2c3f-4a5b-8c9d-0e1f2a3b4c5d"
	idPerifericos = "6b7c8d9e-0f1a-4b2c-9d3e-4f5a6b7c8d9e"
	idDepto       = "1b4e28ba-2fa1-11d2-883f-0016d3cca427"
)

const teclado = `{"id":"` + idTeclado + `","sku":"ELEC-000001","departamento_id":"` + idDepto + `","nombre":"Teclado Mecánico RGB",
"imagen_url":"http://localhost:5131/api/productos/` + idTeclado + `/imagen?v=abc123","imagen_alt":"Teclado Mecánico RGB",
"descripcion":"Switches táctiles","categoria_ids":["` + idPerifericos + `"],"costo_unitario":30000,"precio_venta":49990,
"tipo_impuesto":"IVA","permite_venta":true,"activo":true,"creado_en":"2026-12-01T12:00:00Z","actualizado_en":"2026-12-01T12:00:00Z"}`

// sinPrecio está marcado a la venta pero no tiene precio_venta.
const sinPrecio = `{"id":"` + idSinPrecio + `","sku":"ELEC-000002","departamento_id":"` + idDepto + `","nombre":"Mouse",
"imagen_url":null,"imagen_alt":null,
"categoria_ids":["` + idPerifericos + `"],"costo_unitario":10000,"precio_venta":null,
"tipo_impuesto":"IVA","permite_venta":true,"activo":true,"creado_en":"2026-12-01T12:00:00Z","actualizado_en":"2026-12-01T12:00:00Z"}`

const categorias = `{"categorias":[{"id":"` + idPerifericos + `","nombre":"Periféricos"}],"total":1}`

// pedido guarda lo que recibió el servidor falso.
type pedido struct{ ruta, query, autorizacion, requestID string }

type productosFalso struct {
	mu       sync.Mutex
	pedidos  []pedido
	estado   int
	demora   time.Duration
	producto string
}

func (p *productosFalso) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	p.pedidos = append(p.pedidos, pedido{r.URL.Path, r.URL.RawQuery, r.Header.Get("Authorization"), r.Header.Get("X-Request-Id")})
	p.mu.Unlock()
	if p.demora > 0 {
		time.Sleep(p.demora)
	}
	if p.estado != 0 && r.URL.Path != "/api/categorias" {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(p.estado)
		_, _ = w.Write([]byte(`{"title":"error","status":0}`))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	switch r.URL.Path {
	case "/api/categorias":
		_, _ = w.Write([]byte(categorias))
	case "/api/productos":
		_, _ = w.Write([]byte(`{"productos":[` + teclado + `,` + sinPrecio + `],"total":2}`))
	case "/api/productos/" + idTeclado:
		_, _ = w.Write([]byte(teclado))
	default:
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"title":"Not Found","status":404}`))
	}
}

func (p *productosFalso) recibidos() []pedido {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]pedido(nil), p.pedidos...)
}

func nuevaFuente(t *testing.T, falso *productosFalso, timeout time.Duration) *productos.Fuente {
	t.Helper()
	servidor := httptest.NewServer(falso)
	t.Cleanup(servidor.Close)
	fuente, err := productos.NuevaFuente(servidor.URL, timeout)
	if err != nil {
		t.Fatalf("no se pudo crear el cliente: %v", err)
	}
	return fuente
}

func conSesion() context.Context {
	return sesion.Con(context.Background(), sesion.Credenciales{Token: "jwt-prueba", RequestID: "req-1"})
}

func TestListarProductosConvierteYFiltra(t *testing.T) {
	falso := &productosFalso{}
	fuente := nuevaFuente(t, falso, time.Second)

	lista, err := fuente.ListarProductos(conSesion(), service.FiltroProductos{CategoriaID: idPerifericos, SoloVendibles: true})
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if len(lista) != 2 {
		t.Fatalf("se esperaban 2 productos, llegaron %d", len(lista))
	}
	p := lista[0]
	if p.ID != idTeclado || p.SKU != "ELEC-000001" || p.Nombre != "Teclado Mecánico RGB" || p.Descripcion != "Switches táctiles" {
		t.Errorf("datos del producto: %+v", p)
	}
	if p.Precio != 49990 || !p.PermiteVenta {
		t.Errorf("el precio del catálogo es precio_venta: %+v", p)
	}
	if len(p.CategoriaIDs) != 1 || p.CategoriaIDs[0] != idPerifericos || p.Categoria != "Periféricos" {
		t.Errorf("categorías: %v %q", p.CategoriaIDs, p.Categoria)
	}
	if p.ImagenURL == nil || *p.ImagenURL != "http://localhost:5131/api/productos/"+idTeclado+"/imagen?v=abc123" || p.ImagenAlt == nil || *p.ImagenAlt != "Teclado Mecánico RGB" {
		t.Errorf("imagen del producto: %+v", p)
	}
	if lista[1].PermiteVenta {
		t.Error("un producto sin precio_venta no se puede vender")
	}
	if lista[1].ImagenURL != nil || lista[1].ImagenAlt != nil {
		t.Errorf("un producto sin imagen debe conservar null: %+v", lista[1])
	}

	pedidos := falso.recibidos()
	if pedidos[0].ruta != "/api/productos" || pedidos[0].query != "categoria_id="+idPerifericos+"&permite_venta=true" {
		t.Errorf("listado pedido: %+v", pedidos[0])
	}
	for _, p := range pedidos {
		if p.autorizacion != "Bearer jwt-prueba" || p.requestID != "req-1" {
			t.Errorf("no se reenviaron las credenciales: %+v", p)
		}
	}
}

func TestListarProductosConCategoriaNoUUIDNoConsulta(t *testing.T) {
	falso := &productosFalso{}
	fuente := nuevaFuente(t, falso, time.Second)
	lista, err := fuente.ListarProductos(context.Background(), service.FiltroProductos{CategoriaID: "no-es-uuid"})
	if err != nil || lista == nil || len(lista) != 0 {
		t.Fatalf("se esperaba una lista vacía: %v %v", lista, err)
	}
	if len(falso.recibidos()) != 0 {
		t.Error("no debió consultar a Productos")
	}
}

func TestObtenerProducto(t *testing.T) {
	fuente := nuevaFuente(t, &productosFalso{}, time.Second)

	p, err := fuente.ObtenerProducto(context.Background(), idTeclado)
	if err != nil || p.ID != idTeclado || p.Precio != 49990 || p.Categoria != "Periféricos" {
		t.Fatalf("producto: %+v %v", p, err)
	}
	if p.ImagenURL == nil || p.ImagenAlt == nil {
		t.Fatalf("el detalle debe incluir imagen: %+v", p)
	}
	if _, err := fuente.ObtenerProducto(context.Background(), "00000000-0000-4000-8000-000000000000"); !errors.Is(err, service.ErrProductoNoEncontrado) {
		t.Errorf("404 debe ser ErrProductoNoEncontrado: %v", err)
	}
	if _, err := fuente.ObtenerProducto(context.Background(), "prod-1"); !errors.Is(err, service.ErrProductoNoEncontrado) {
		t.Errorf("un id que no es UUID debe ser ErrProductoNoEncontrado: %v", err)
	}
}

func TestErroresDeProductos(t *testing.T) {
	casos := []struct {
		estado int
		error  error
	}{
		{http.StatusUnauthorized, service.ErrNoAutenticado},
		{http.StatusForbidden, service.ErrSinPermiso},
		{http.StatusInternalServerError, service.ErrDependenciaNoDisponible},
		{http.StatusBadGateway, service.ErrDependenciaNoDisponible},
	}
	for _, caso := range casos {
		fuente := nuevaFuente(t, &productosFalso{estado: caso.estado}, time.Second)
		if _, err := fuente.ListarProductos(context.Background(), service.FiltroProductos{}); !errors.Is(err, caso.error) {
			t.Errorf("listado con %d: %v", caso.estado, err)
		}
		if _, err := fuente.ObtenerProducto(context.Background(), idTeclado); !errors.Is(err, caso.error) {
			t.Errorf("detalle con %d: %v", caso.estado, err)
		}
	}
}

// Modos de falla 12 y 13: Productos caído o lento corta en el timeout.
func TestProductosCaidoOLento(t *testing.T) {
	caido, err := productos.NuevaFuente("http://127.0.0.1:1", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := caido.ListarCategorias(context.Background()); !errors.Is(err, service.ErrDependenciaNoDisponible) {
		t.Errorf("Productos caído: %v", err)
	}

	lento := nuevaFuente(t, &productosFalso{demora: 300 * time.Millisecond}, 50*time.Millisecond)
	inicio := time.Now()
	if _, err := lento.ObtenerProducto(context.Background(), idTeclado); !errors.Is(err, service.ErrDependenciaNoDisponible) {
		t.Errorf("Productos lento: %v", err)
	}
	if time.Since(inicio) > 250*time.Millisecond {
		t.Error("la llamada no respetó el timeout")
	}
}

func TestListarCategorias(t *testing.T) {
	fuente := nuevaFuente(t, &productosFalso{}, time.Second)
	lista, err := fuente.ListarCategorias(context.Background())
	if err != nil || len(lista) != 1 || lista[0] != (service.Categoria{ID: idPerifericos, Nombre: "Periféricos"}) {
		t.Fatalf("categorías: %v %v", lista, err)
	}
}
