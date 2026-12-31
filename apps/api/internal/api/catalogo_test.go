package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/api"
	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/service"
	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/service/productosprueba"
	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/sesion"
	"github.com/danielgtaylor/huma/v2/humatest"
)

const idTeclado = "3f2c9a1e-7b4d-4c8e-9a6f-1d2e3b4c5a60"

// stockFijo simula el Servicio de Stock y guarda las credenciales que recibió.
type stockFijo struct {
	mu        sync.Mutex
	err       error
	recibidas sesion.Credenciales
}

func (s *stockFijo) StockDe(ctx context.Context, id string) (service.Existencia, error) {
	s.mu.Lock()
	s.recibidas = sesion.De(ctx)
	s.mu.Unlock()
	if s.err != nil {
		return service.Existencia{}, s.err
	}
	return service.Existencia{Stock: 10, ActualizadoEn: time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)}, nil
}

func (s *stockFijo) Existencias(ctx context.Context, ids []string) (map[string]service.Existencia, error) {
	s.mu.Lock()
	s.recibidas = sesion.De(ctx)
	s.mu.Unlock()
	if s.err != nil {
		return nil, s.err
	}
	resultado := make(map[string]service.Existencia, len(ids))
	for _, id := range ids {
		resultado[id] = service.Existencia{Stock: 10, ActualizadoEn: time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)}
	}
	return resultado, nil
}

// publicaciones simula la tabla items_catalogo en memoria.
type publicaciones struct {
	mu        sync.Mutex
	visibles  map[string]bool
	versiones map[string]int32
}

// sinAuditoria acepta todo lo que se audita; la auditoría se prueba en el service.
type sinAuditoria struct{}

func (sinAuditoria) Registrar(context.Context, string, string) error { return nil }

// todoPublicado publica y deja visibles los tres productos simulados.
func todoPublicado() *publicaciones {
	return &publicaciones{visibles: map[string]bool{
		idTeclado:                              true,
		"8a1d4e7b-2c3f-4a5b-8c9d-0e1f2a3b4c5d": true,
		"c5e8f1a2-9b3c-4d6e-a7f8-2b3c4d5e6f70": true,
	}}
}

func (p *publicaciones) Publicar(_ context.Context, id string, visible bool) (service.Publicacion, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.visibles[id]; ok {
		return service.Publicacion{}, service.ErrProductoYaEnCatalogo
	}
	p.visibles[id] = visible
	p.fijarVersion(id, 1)
	return service.Publicacion{ProductoID: id, Visible: visible, Version: 1}, nil
}

func (p *publicaciones) Visibles(context.Context) ([]service.Publicacion, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var pubs []service.Publicacion
	for id, visible := range p.visibles {
		if visible {
			pubs = append(pubs, service.Publicacion{ProductoID: id, Visible: true, Version: p.versionDe(id)})
		}
	}
	return pubs, nil
}

func (p *publicaciones) Todas(_ context.Context) ([]service.Publicacion, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	pubs := make([]service.Publicacion, 0, len(p.visibles))
	for id, visible := range p.visibles {
		pubs = append(pubs, service.Publicacion{
			ProductoID: id,
			Visible:    visible,
			Version:    p.versionDe(id),
		})
	}
	return pubs, nil
}

func (p *publicaciones) EstaVisible(_ context.Context, id string) (service.Publicacion, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	visible := p.visibles[id]
	return service.Publicacion{ProductoID: id, Visible: visible, Version: p.versionDe(id)}, visible, nil
}

func (p *publicaciones) CambiarVisibilidad(_ context.Context, id string, visible bool, version *int32) (service.Publicacion, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.visibles[id]; !ok {
		return service.Publicacion{}, service.ErrProductoNoEncontrado
	}
	if version != nil && *version != p.versionDe(id) {
		return service.Publicacion{}, service.ErrVersionDesactualizada
	}
	p.visibles[id] = visible
	p.fijarVersion(id, p.versionDe(id)+1)
	return service.Publicacion{ProductoID: id, Visible: visible, Version: p.versionDe(id)}, nil
}

// versionDe devuelve la versión de la publicación; las que no se cambiaron están en 1.
func (p *publicaciones) versionDe(id string) int32 {
	if v, ok := p.versiones[id]; ok {
		return v
	}
	return 1
}

func (p *publicaciones) fijarVersion(id string, version int32) {
	if p.versiones == nil {
		p.versiones = map[string]int32{}
	}
	p.versiones[id] = version
}

func (p *publicaciones) Eliminar(_ context.Context, id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.visibles[id]; !ok {
		return service.ErrProductoNoEncontrado
	}
	delete(p.visibles, id)
	return nil
}

func nuevaAPI(t *testing.T, stock service.FuenteStock) humatest.TestAPI {
	t.Helper()
	return nuevaAPICon(t, stock, todoPublicado())
}

func nuevaAPICon(t *testing.T, stock service.FuenteStock, pub service.Publicaciones) humatest.TestAPI {
	t.Helper()
	_, humaAPI := humatest.New(t)
	api.RegistrarCatalogo(humaAPI, service.NuevoCatalogo(productosprueba.Fuente{}, stock, pub, sinAuditoria{}))
	return humaAPI
}

func esperarEstado(t *testing.T, resp *httptest.ResponseRecorder, estado int) {
	t.Helper()
	if resp.Code != estado {
		t.Fatalf("se esperaba status %d, obtenido %d: %s", estado, resp.Code, resp.Body.String())
	}
}

func TestCatalogoEndpoints(t *testing.T) {
	humaAPI := nuevaAPI(t, &stockFijo{})

	t.Run("GET /api/catalogo responde 200 con productos y total", func(t *testing.T) {
		resp := humaAPI.Get("/api/catalogo")
		esperarEstado(t, resp, http.StatusOK)
		var items []service.ItemCatalogo
		if err := json.Unmarshal(resp.Body.Bytes(), &items); err != nil || len(items) != 3 {
			t.Fatalf("se esperaban 3 productos: %d, err=%v", len(items), err)
		}
		if total := resp.Header().Get("X-Total-Count"); total != "3" {
			t.Fatalf("X-Total-Count=%q, se esperaba 3", total)
		}
	})

	t.Run("GET /api/catalogo propaga imagen_url e imagen_alt", func(t *testing.T) {
		resp := humaAPI.Get("/api/catalogo")
		esperarEstado(t, resp, http.StatusOK)
		var items []service.ItemCatalogo
		if err := json.Unmarshal(resp.Body.Bytes(), &items); err != nil {
			t.Fatalf("error decodificando listado: %v", err)
		}
		var teclado service.ItemCatalogo
		for _, item := range items {
			if item.ID == idTeclado {
				teclado = item
			}
			if item.ID == "8a1d4e7b-2c3f-4a5b-8c9d-0e1f2a3b4c5d" && (item.ImagenURL != nil || item.ImagenAlt != nil) {
				t.Fatalf("un producto sin imagen debe responder null: %+v", item)
			}
		}
		if teclado.ImagenURL == nil || *teclado.ImagenURL == "" || teclado.ImagenAlt == nil || *teclado.ImagenAlt != "Teclado Mecánico RGB" {
			t.Fatalf("imagen del listado: %+v", teclado)
		}

		resp = humaAPI.Get("/api/catalogo/" + idTeclado)
		esperarEstado(t, resp, http.StatusOK)
		var detalle service.ItemCatalogo
		if err := json.Unmarshal(resp.Body.Bytes(), &detalle); err != nil {
			t.Fatalf("error decodificando detalle: %v", err)
		}
		if detalle.ImagenURL == nil || *detalle.ImagenURL != *teclado.ImagenURL || detalle.ImagenAlt == nil || *detalle.ImagenAlt != *teclado.ImagenAlt {
			t.Fatalf("imagen del detalle: %+v", detalle)
		}
	})

	t.Run("GET /api/catalogo pagina los resultados", func(t *testing.T) {
		resp := humaAPI.Get("/api/catalogo?pagina=2&tamano=2")
		esperarEstado(t, resp, http.StatusOK)
		var items []service.ItemCatalogo
		if err := json.Unmarshal(resp.Body.Bytes(), &items); err != nil || len(items) != 1 {
			t.Fatalf("la página 2 de tamaño 2 debe traer 1 producto: %d, err=%v", len(items), err)
		}
		if total := resp.Header().Get("X-Total-Count"); total != "3" {
			t.Fatalf("X-Total-Count=%q, se esperaba 3", total)
		}
	})

	t.Run("GET /api/catalogo rechaza un tamaño mayor a 100", func(t *testing.T) {
		esperarEstado(t, humaAPI.Get("/api/catalogo?tamano=101"), http.StatusUnprocessableEntity)
	})

	t.Run("GET /api/catalogo con filtro obsoleto por nombre responde 200", func(t *testing.T) {
		esperarEstado(t, humaAPI.Get("/api/catalogo?categoria=Periféricos"), http.StatusOK)
	})

	t.Run("GET /api/catalogo filtra por categoria_id", func(t *testing.T) {
		resp := humaAPI.Get("/api/catalogo?categoria_id=1e2f3a4b-5c6d-4e7f-8a9b-0c1d2e3f4a5b")
		esperarEstado(t, resp, http.StatusOK)
		var items []service.ItemCatalogo
		if err := json.Unmarshal(resp.Body.Bytes(), &items); err != nil || len(items) != 1 || items[0].SKU != "ACC-001" {
			t.Fatalf("se esperaba solo el hub de Accesorios: %+v, err=%v", items, err)
		}
	})

	t.Run("GET /api/catalogo responde 422 si categoria_id no es UUID", func(t *testing.T) {
		esperarEstado(t, humaAPI.Get("/api/catalogo?categoria_id=perifericos"), http.StatusUnprocessableEntity)
	})

	t.Run("GET /api/catalogo/{id} responde 200 si existe", func(t *testing.T) {
		esperarEstado(t, humaAPI.Get("/api/catalogo/"+idTeclado), http.StatusOK)
	})

	t.Run("GET /api/catalogo/{id} responde 404 si no existe", func(t *testing.T) {
		esperarEstado(t, humaAPI.Get("/api/catalogo/00000000-0000-4000-8000-000000000000"), http.StatusNotFound)
	})

	t.Run("GET /api/catalogo/{id} responde 422 si el id no es UUID", func(t *testing.T) {
		esperarEstado(t, humaAPI.Get("/api/catalogo/prod-101"), http.StatusUnprocessableEntity)
	})

	t.Run("GET /api/categorias responde 200 con categorias", func(t *testing.T) {
		esperarEstado(t, humaAPI.Get("/api/categorias"), http.StatusOK)
	})
}

func TestCatalogoTraduceErroresDeStock(t *testing.T) {
	casos := []struct {
		err    error
		estado int
	}{
		{fmt.Errorf("%w: timeout", service.ErrDependenciaNoDisponible), http.StatusServiceUnavailable},
		{service.ErrNoAutenticado, http.StatusUnauthorized},
		{service.ErrSinPermiso, http.StatusForbidden},
	}
	for _, caso := range casos {
		t.Run(http.StatusText(caso.estado), func(t *testing.T) {
			humaAPI := nuevaAPI(t, &stockFijo{err: caso.err})
			for _, ruta := range []string{"/api/catalogo", "/api/catalogo/" + idTeclado} {
				resp := humaAPI.Get(ruta)
				esperarEstado(t, resp, caso.estado)
				if tipo := resp.Header().Get("Content-Type"); !strings.HasPrefix(tipo, "application/problem+json") {
					t.Fatalf("%s: Content-Type=%q", ruta, tipo)
				}
				if strings.Contains(resp.Body.String(), "timeout") {
					t.Fatalf("%s: la respuesta expone el detalle interno: %s", ruta, resp.Body.String())
				}
			}
		})
	}
}

type baseDisponible struct{}

func (baseDisponible) Disponible(context.Context) error { return nil }

func TestRegistrarReenviaCredencialesYRequestID(t *testing.T) {
	emisor, validador := identidadDePrueba(t)
	navegador := debe(t).firmar(emisor.TokenDePerfil("operacion", audienciaPrueba))
	servicio := debe(t).firmar(emisor.TokenDePerfil("admin", audienciaPrueba))
	stock := &stockFijo{}
	mux := http.NewServeMux()
	api.Registrar(mux, "test", baseDisponible{}, service.NuevoCatalogo(productosprueba.Fuente{}, stock, todoPublicado(), sinAuditoria{}), validador)

	t.Run("desde la cookie, generando el X-Request-Id", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/catalogo/"+idTeclado, nil)
		req.AddCookie(&http.Cookie{Name: sesion.NombreCookie, Value: navegador})
		resp := httptest.NewRecorder()
		mux.ServeHTTP(resp, req)

		esperarEstado(t, resp, http.StatusOK)
		generado := resp.Header().Get("X-Request-Id")
		if generado == "" {
			t.Fatal("la API debe generar un X-Request-Id si no viene")
		}
		if stock.recibidas.Token != navegador || stock.recibidas.RequestID != generado {
			t.Fatalf("credenciales recibidas por Stock: %+v", stock.recibidas)
		}
	})

	t.Run("desde Authorization, propagando el X-Request-Id", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/catalogo", nil)
		req.Header.Set("Authorization", "Bearer "+servicio)
		req.Header.Set("X-Request-Id", "req-externo")
		resp := httptest.NewRecorder()
		mux.ServeHTTP(resp, req)

		esperarEstado(t, resp, http.StatusOK)
		if resp.Header().Get("X-Request-Id") != "req-externo" {
			t.Fatalf("X-Request-Id devuelto: %q", resp.Header().Get("X-Request-Id"))
		}
		if stock.recibidas.Token != servicio || stock.recibidas.RequestID != "req-externo" {
			t.Fatalf("credenciales recibidas por Stock: %+v", stock.recibidas)
		}
	})
}

func TestContratoMarcaCategoriaComoObsoleta(t *testing.T) {
	humaAPI := nuevaAPI(t, &stockFijo{})
	operacion := humaAPI.OpenAPI().Paths["/api/catalogo"].Get
	obsoletos := map[string]bool{}
	for _, p := range operacion.Parameters {
		obsoletos[p.Name] = p.Deprecated
	}
	if !obsoletos["categoria"] || obsoletos["categoria_id"] {
		t.Fatalf("parámetros obsoletos: %v; solo categoria debe estarlo", obsoletos)
	}
}

func TestAgregarProductoCatalogoEndpoint(t *testing.T) {
	humaAPI := nuevaAPICon(t, &stockFijo{}, &publicaciones{visibles: map[string]bool{}})

	t.Run("POST /api/catalogo responde 201 al agregar producto válido", func(t *testing.T) {
		resp := humaAPI.Post("/api/catalogo", map[string]any{"producto_id": idTeclado, "visible": true})
		esperarEstado(t, resp, http.StatusCreated)

		var item service.ItemCatalogo
		if err := json.Unmarshal(resp.Body.Bytes(), &item); err != nil {
			t.Fatalf("error decodificando respuesta: %v", err)
		}
		if item.ID != idTeclado || item.Precio != 49990 || !item.Disponible {
			t.Fatalf("ítem devuelto inesperado: %+v", item)
		}
	})

	t.Run("POST /api/catalogo responde 409 si el producto ya está publicado", func(t *testing.T) {
		resp := humaAPI.Post("/api/catalogo", map[string]any{"producto_id": idTeclado})
		esperarEstado(t, resp, http.StatusConflict)
	})

	t.Run("POST /api/catalogo acepta el body sin visible", func(t *testing.T) {
		cuerpo := map[string]any{"producto_id": "8a1d4e7b-2c3f-4a5b-8c9d-0e1f2a3b4c5d"}
		esperarEstado(t, humaAPI.Post("/api/catalogo", cuerpo), http.StatusCreated)
	})

	t.Run("POST /api/catalogo rechaza campos que son de Productos", func(t *testing.T) {
		cuerpo := map[string]any{"producto_id": idTeclado, "precio": 52990}
		esperarEstado(t, humaAPI.Post("/api/catalogo", cuerpo), http.StatusUnprocessableEntity)
	})

	t.Run("POST /api/catalogo responde 404 si el producto no existe", func(t *testing.T) {
		cuerpo := map[string]any{
			"producto_id": "00000000-0000-4000-8000-000000000000",
		}
		resp := humaAPI.Post("/api/catalogo", cuerpo)
		esperarEstado(t, resp, http.StatusNotFound)
	})

	t.Run("POST /api/catalogo responde 422 si producto_id no es UUID", func(t *testing.T) {
		cuerpo := map[string]any{
			"producto_id": "no-es-uuid",
		}
		resp := humaAPI.Post("/api/catalogo", cuerpo)
		esperarEstado(t, resp, http.StatusUnprocessableEntity)
	})
}

func TestActualizarYEliminarCatalogoEndpoints(t *testing.T) {
	humaAPI := nuevaAPI(t, &stockFijo{})

	t.Run("PATCH /api/catalogo/{id} responde 200 al cambiar visibilidad", func(t *testing.T) {
		resp := humaAPI.Patch("/api/catalogo/"+idTeclado, map[string]any{"visible": false})
		esperarEstado(t, resp, http.StatusOK)

		var item service.ItemCatalogo
		if err := json.Unmarshal(resp.Body.Bytes(), &item); err != nil {
			t.Fatalf("error decodificando respuesta: %v", err)
		}
		if item.ID != idTeclado || item.Disponible {
			t.Fatalf("ítem devuelto inesperado: %+v", item)
		}
	})

	t.Run("PATCH /api/catalogo/{id} con una versión vieja responde 409", func(t *testing.T) {
		// El subtest anterior ya subió la versión del teclado a 2.
		resp := humaAPI.Patch("/api/catalogo/"+idTeclado, map[string]any{"visible": true, "version": 1})
		esperarEstado(t, resp, http.StatusConflict)
		resp = humaAPI.Patch("/api/catalogo/"+idTeclado, map[string]any{"visible": true, "version": 2})
		esperarEstado(t, resp, http.StatusOK)
		var item service.ItemCatalogo
		if err := json.Unmarshal(resp.Body.Bytes(), &item); err != nil || item.Version != 3 {
			t.Fatalf("versión devuelta: %+v, err=%v", item, err)
		}
		esperarEstado(t, humaAPI.Patch("/api/catalogo/"+idTeclado, map[string]any{"visible": true, "version": 0}), http.StatusUnprocessableEntity)
	})

	t.Run("PATCH /api/catalogo/{id} responde 404 si no está publicado", func(t *testing.T) {
		resp := humaAPI.Patch("/api/catalogo/00000000-0000-4000-8000-000000000000", map[string]any{"visible": true})
		esperarEstado(t, resp, http.StatusNotFound)
	})

	t.Run("PATCH /api/catalogo/{id} responde 422 si falta visible o id no es UUID", func(t *testing.T) {
		esperarEstado(t, humaAPI.Patch("/api/catalogo/"+idTeclado, map[string]any{}), http.StatusUnprocessableEntity)
		esperarEstado(t, humaAPI.Patch("/api/catalogo/no-uuid", map[string]any{"visible": true}), http.StatusUnprocessableEntity)
	})

	t.Run("DELETE /api/catalogo/{id} responde 204 y luego 404", func(t *testing.T) {
		esperarEstado(t, humaAPI.Delete("/api/catalogo/"+idTeclado), http.StatusNoContent)
		esperarEstado(t, humaAPI.Delete("/api/catalogo/"+idTeclado), http.StatusNotFound)
	})

	t.Run("DELETE /api/catalogo/{id} responde 422 si id no es UUID", func(t *testing.T) {
		esperarEstado(t, humaAPI.Delete("/api/catalogo/no-uuid"), http.StatusUnprocessableEntity)
	})
}
