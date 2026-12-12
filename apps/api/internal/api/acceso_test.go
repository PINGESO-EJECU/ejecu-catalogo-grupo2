package api_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/api"
	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/autenticacion"
	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/autenticacion/emisorprueba"
	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/service"
	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/service/productosprueba"
)

const (
	emisorPrueba    = "http://identidad.test"
	audienciaPrueba = "catalogo"
	idHub           = "c5e8f1a2-9b3c-4d6e-a7f8-2b3c4d5e6f70"
)

// identidadDePrueba sirve un JWKS con httptest, como el servicio de Identidad, y
// devuelve el emisor de tokens y un validador real que lo consulta.
func identidadDePrueba(t *testing.T) (*emisorprueba.Emisor, *autenticacion.Validador) {
	t.Helper()
	emisor, err := emisorprueba.Nuevo(emisorPrueba)
	if err != nil {
		t.Fatal(err)
	}
	jwks := httptest.NewServer(emisor)
	t.Cleanup(jwks.Close)
	ctx, cancelar := context.WithCancel(context.Background())
	t.Cleanup(cancelar)
	validador, err := autenticacion.Nuevo(ctx, jwks.URL, emisorPrueba, audienciaPrueba)
	if err != nil {
		t.Fatal(err)
	}
	return emisor, validador
}

// debe(t).firmar(emisor.Token(...)) corta la prueba si no se pudo firmar el token.
type firmador struct{ t *testing.T }

func debe(t *testing.T) firmador { return firmador{t} }

func (f firmador) firmar(token string, err error) string {
	f.t.Helper()
	if err != nil {
		f.t.Fatalf("firmar token: %v", err)
	}
	return token
}

// auditoriaEnMemoria guarda los actores que audita el service.
type auditoriaEnMemoria struct {
	mu      sync.Mutex
	actores []string
}

func (a *auditoriaEnMemoria) Registrar(_ context.Context, actor, _ string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.actores = append(a.actores, actor)
	return nil
}

func pedirCon(mux *http.ServeMux, metodo, ruta, token, cuerpo string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(metodo, ruta, strings.NewReader(cuerpo))
	if cuerpo != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp := httptest.NewRecorder()
	mux.ServeHTTP(resp, req)
	return resp
}

// TestAccesoPorRol es la matriz de acceso del modo de falla 18: por cada perfil y
// endpoint, el estado esperado.
func TestAccesoPorRol(t *testing.T) {
	const idMouse = "8a1d4e7b-2c3f-4a5b-8c9d-0e1f2a3b4c5d"

	emisor, validador := identidadDePrueba(t)
	otraLlave, err := emisorprueba.Nuevo(emisorPrueba)
	if err != nil {
		t.Fatal(err)
	}
	permisosAdmin := emisorprueba.Perfiles["admin"]
	auditoria := &auditoriaEnMemoria{}
	publicadas := &publicaciones{visibles: map[string]bool{idTeclado: true, idMouse: true}}
	mux := http.NewServeMux()
	api.Registrar(mux, "test", baseDisponible{}, service.NuevoCatalogo(productosprueba.Fuente{}, &stockFijo{}, publicadas, auditoria), validador)

	tokens := map[string]string{
		"admin":               debe(t).firmar(emisor.TokenDePerfil("admin", audienciaPrueba)),
		"operacion":           debe(t).firmar(emisor.TokenDePerfil("operacion", audienciaPrueba)),
		"sin-permisos":        debe(t).firmar(emisor.TokenDePerfil("sin-permisos", audienciaPrueba)),
		"sin token":           "",
		"token expirado":      debe(t).firmar(emisor.Token(emisorprueba.Sujetos["admin"], audienciaPrueba, permisosAdmin, -time.Minute)),
		"firma de otra llave": debe(t).firmar(otraLlave.TokenDePerfil("admin", audienciaPrueba)),
		"otra audiencia":      debe(t).firmar(emisor.Token(emisorprueba.Sujetos["admin"], "stock", permisosAdmin, time.Hour)),
		"no es un JWT":        "abc.def.ghi",
	}
	endpoints := []struct{ nombre, metodo, ruta, cuerpo string }{
		{"GET /api/catalogo", http.MethodGet, "/api/catalogo", ""},
		{"GET /api/catalogo/{id}", http.MethodGet, "/api/catalogo/" + idTeclado, ""},
		{"GET /api/categorias", http.MethodGet, "/api/categorias", ""},
		{"POST /api/catalogo", http.MethodPost, "/api/catalogo", `{"producto_id":"` + idHub + `"}`},
		{"PATCH /api/catalogo/{id}", http.MethodPatch, "/api/catalogo/" + idMouse, `{"visible":false}`},
		{"DELETE /api/catalogo/{id}", http.MethodDelete, "/api/catalogo/" + idMouse, ""},
	}
	// Estados por endpoint, en el orden de `endpoints`.
	matriz := []struct {
		perfil  string
		estados [6]int
	}{
		{"admin", [6]int{200, 200, 200, 201, 200, 204}},
		{"operacion", [6]int{200, 200, 200, 403, 403, 403}},
		{"sin-permisos", [6]int{403, 403, 403, 403, 403, 403}},
		{"sin token", [6]int{401, 401, 401, 401, 401, 401}},
		{"token expirado", [6]int{401, 401, 401, 401, 401, 401}},
		{"firma de otra llave", [6]int{401, 401, 401, 401, 401, 401}},
		{"otra audiencia", [6]int{401, 401, 401, 401, 401, 401}},
		{"no es un JWT", [6]int{401, 401, 401, 401, 401, 401}},
	}
	for _, fila := range matriz {
		for i, e := range endpoints {
			t.Run(fila.perfil+" "+e.nombre, func(t *testing.T) {
				resp := pedirCon(mux, e.metodo, e.ruta, tokens[fila.perfil], e.cuerpo)
				esperarEstado(t, resp, fila.estados[i])
				if resp.Code >= 400 && !strings.HasPrefix(resp.Header().Get("Content-Type"), "application/problem+json") {
					t.Fatalf("el %d debe ser problem+json, Content-Type %q", resp.Code, resp.Header().Get("Content-Type"))
				}
			})
		}
	}

	// La auditoría del POST, PATCH y DELETE usa el `sub` del token como actor, no "anonimo".
	adminSub := emisorprueba.Sujetos["admin"]
	if len(auditoria.actores) != 3 || auditoria.actores[0] != adminSub || auditoria.actores[1] != adminSub || auditoria.actores[2] != adminSub {
		t.Fatalf("actores auditados: %v", auditoria.actores)
	}
}

func TestAccesoSinXPermisoNoPideToken(t *testing.T) {
	_, validador := identidadDePrueba(t)
	mux := http.NewServeMux()
	api.Registrar(mux, "test", baseDisponible{}, service.NuevoCatalogo(productosprueba.Fuente{}, &stockFijo{}, todoPublicado(), sinAuditoria{}), validador)

	for _, ruta := range []string{"/api/estado", "/api/openapi.yaml", "/healthz"} {
		esperarEstado(t, pedirCon(mux, http.MethodGet, ruta, "", ""), http.StatusOK)
	}
}

func TestAccesoFallaCerradaSinValidador(t *testing.T) {
	emisor, _ := identidadDePrueba(t)
	mux := http.NewServeMux()
	api.Registrar(mux, "test", baseDisponible{}, service.NuevoCatalogo(productosprueba.Fuente{}, &stockFijo{}, todoPublicado(), sinAuditoria{}), nil)

	token := debe(t).firmar(emisor.TokenDePerfil("admin", audienciaPrueba))
	esperarEstado(t, pedirCon(mux, http.MethodGet, "/api/catalogo", token, ""), http.StatusUnauthorized)
}

func TestAccesoConJWKSCaidoResponde401(t *testing.T) {
	emisor, err := emisorprueba.Nuevo(emisorPrueba)
	if err != nil {
		t.Fatal(err)
	}
	// La API arranca aunque el JWKS no responda, y rechaza los tokens con 401.
	validador, err := autenticacion.Nuevo(context.Background(), "http://127.0.0.1:1/jwks.json", emisorPrueba, audienciaPrueba)
	if err != nil {
		t.Fatalf("un JWKS caído no debe impedir arrancar: %v", err)
	}
	mux := http.NewServeMux()
	api.Registrar(mux, "test", baseDisponible{}, service.NuevoCatalogo(productosprueba.Fuente{}, &stockFijo{}, todoPublicado(), sinAuditoria{}), validador)

	token := debe(t).firmar(emisor.TokenDePerfil("admin", audienciaPrueba))
	esperarEstado(t, pedirCon(mux, http.MethodGet, "/api/catalogo", token, ""), http.StatusUnauthorized)
}
