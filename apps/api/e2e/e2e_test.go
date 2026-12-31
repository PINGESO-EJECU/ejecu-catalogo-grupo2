//go:build e2e

// Package e2e prueba el binario real de la API contra PostgreSQL real
// (Testcontainers o TEST_DATABASE_URL) y compara un reporte determinista con
// testdata/base.golden.md. Se ejecuta con `pnpm test:e2e:api`.
package e2e

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/autenticacion/emisorprueba"
	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/service"
	"github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
)

var actualizar = flag.Bool("actualizar", false, "reescribe testdata/base.golden.md con el reporte obtenido")

const (
	rutaGolden = "testdata/base.golden.md"
	apiURL     = "http://localhost:8080"

	// Productos y categorías que sirve productosFalso (Servicio de Productos).
	idAccesorios = "1e2f3a4b-5c6d-4e7f-8a9b-0c1d2e3f4a5b"
	idTeclado    = "3f2c9a1e-7b4d-4c8e-9a6f-1d2e3b4c5a60"
	idMouse      = "8a1d4e7b-2c3f-4a5b-8c9d-0e1f2a3b4c5d"
	idHub        = "c5e8f1a2-9b3c-4d6e-a7f8-2b3c4d5e6f70"
	// idInexistente es un UUID válido que no está en el catálogo.
	idInexistente = "00000000-0000-4000-8000-000000000000"
	// idMalFormado tiene el formato antiguo: el contrato lo rechaza antes del service.
	idMalFormado = "prod-101"
	// publicacionesConcurrentes intentan publicar el mismo producto a la vez.
	publicacionesConcurrentes = 8

	// Emisor y audiencia del JWT que valida la API (AUTH_ISSUER, AUTH_AUDIENCE).
	emisorJWT    = "http://identidad.e2e"
	audienciaJWT = "catalogo"
)

// stockFalso responde como el Servicio de Stock (contracts/externos/stock.yaml)
// GET /api/v1/existencias/{id} y el listado paginado GET /api/v1/existencias, y
// guarda las credenciales y las páginas que recibe.
type stockFalso struct {
	mu        sync.Mutex
	recibidas []credenciales
	paginas   []string
}

type credenciales struct{ autorizacion, requestID string }

var rutaStock = regexp.MustCompile(`^/api/v1/existencias/([0-9a-f-]{36})$`)

var existencias = map[string]int{idTeclado: 15, idMouse: 32, idHub: 8}

// listadoStock es el listado que entrega el stockFalso: 150 existencias de otros
// productos y al final las del catálogo, para que la API tenga que pedir dos
// páginas de 100 para encontrarlas.
var listadoStock = func() []map[string]any {
	var listado []map[string]any
	for i := range 150 {
		listado = append(listado, existencia(fmt.Sprintf("10000000-0000-4000-8000-%012d", i), 1))
	}
	for _, id := range []string{idTeclado, idMouse, idHub} {
		listado = append(listado, existencia(id, existencias[id]))
	}
	return listado
}()

func existencia(id string, cantidad int) map[string]any {
	return map[string]any{"producto_id": id, "cantidad": cantidad, "version": 1, "actualizado_en": "2026-11-22T12:00:00Z"}
}

func (s *stockFalso) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.recibidas = append(s.recibidas, credenciales{r.Header.Get("Authorization"), r.Header.Get("X-Request-Id")})
	s.mu.Unlock()
	if r.URL.Path == "/api/v1/existencias" {
		s.listar(w, r)
		return
	}
	m := rutaStock.FindStringSubmatch(r.URL.Path)
	if m == nil {
		http.NotFound(w, r)
		return
	}
	stock, ok := existencias[m[1]]
	if !ok {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"title":"Not Found","status":404}`)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(existencia(m[1], stock))
}

// listar responde una página del listado según `limite` y `desplazamiento`.
func (s *stockFalso) listar(w http.ResponseWriter, r *http.Request) {
	limite, err1 := strconv.Atoi(r.URL.Query().Get("limite"))
	desde, err2 := strconv.Atoi(r.URL.Query().Get("desplazamiento"))
	if err1 != nil || err2 != nil || limite < 1 || limite > 100 || desde < 0 {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = io.WriteString(w, `{"title":"Unprocessable Entity","status":422}`)
		return
	}
	s.mu.Lock()
	s.paginas = append(s.paginas, fmt.Sprintf("limite=%d desplazamiento=%d", limite, desde))
	s.mu.Unlock()
	datos := []map[string]any{}
	if desde < len(listadoStock) {
		datos = listadoStock[desde:min(desde+limite, len(listadoStock))]
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"datos": datos, "total": len(listadoStock)})
}

func (s *stockFalso) reiniciar() {
	s.mu.Lock()
	s.recibidas = nil
	s.paginas = nil
	s.mu.Unlock()
}

func (s *stockFalso) paginasPedidas() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.paginas)
}

func (s *stockFalso) copia() []credenciales {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]credenciales(nil), s.recibidas...)
}

// productosFalso responde como el Servicio de Productos
// (contracts/externos/productos.yaml): GET /api/productos, GET /api/productos/{id}
// y GET /api/categorias. Guarda las credenciales que recibe.
type productosFalso struct {
	mu        sync.Mutex
	recibidas []credenciales
}

var rutaProducto = regexp.MustCompile(`^/api/productos/([0-9a-f-]{36})$`)

const (
	idPerifericos  = "6b7c8d9e-0f1a-4b2c-9d3e-4f5a6b7c8d9e"
	idDepartamento = "1b4e28ba-2fa1-11d2-883f-0016d3cca427"
)

var catalogoProductos = []map[string]any{
	producto(idTeclado, "ELEC-000001", "Teclado Mecánico RGB", idPerifericos, 49990),
	producto(idMouse, "ELEC-000002", "Mouse Inalámbrico Ergonómico", idPerifericos, 29990),
	producto(idHub, "ACC-000001", "Hub USB-C 7 en 1", idAccesorios, 21990),
}

var categoriasProductos = []map[string]any{
	{"id": idPerifericos, "nombre": "Periféricos"},
	{"id": idAccesorios, "nombre": "Accesorios"},
}

func producto(id, sku, nombre, categoria string, precio int64) map[string]any {
	var imagenURL, imagenAlt any
	if id == idTeclado {
		imagenURL = "http://localhost:5131/api/productos/" + id + "/imagen?v=abc123"
		imagenAlt = nombre
	}
	return map[string]any{
		"id": id, "sku": sku, "departamento_id": idDepartamento, "nombre": nombre, "descripcion": nombre,
		"imagen_url": imagenURL, "imagen_alt": imagenAlt,
		"categoria_ids": []string{categoria}, "costo_unitario": precio / 2, "precio_venta": precio,
		"tipo_impuesto": "IVA", "permite_venta": true, "activo": true,
		"creado_en": "2026-12-01T12:00:00Z", "actualizado_en": "2026-12-01T12:00:00Z",
	}
}

func (p *productosFalso) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	p.recibidas = append(p.recibidas, credenciales{r.Header.Get("Authorization"), r.Header.Get("X-Request-Id")})
	p.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.URL.Path == "/api/categorias":
		_ = json.NewEncoder(w).Encode(map[string]any{"categorias": categoriasProductos, "total": len(categoriasProductos)})
		return
	case r.URL.Path == "/api/productos":
		lista := []map[string]any{}
		for _, prod := range catalogoProductos {
			if c := r.URL.Query().Get("categoria_id"); c != "" && !slices.Contains(prod["categoria_ids"].([]string), c) {
				continue
			}
			lista = append(lista, prod)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"productos": lista, "total": len(lista)})
		return
	}
	if m := rutaProducto.FindStringSubmatch(r.URL.Path); m != nil {
		for _, prod := range catalogoProductos {
			if prod["id"] == m[1] {
				_ = json.NewEncoder(w).Encode(prod)
				return
			}
		}
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(http.StatusNotFound)
	_, _ = io.WriteString(w, `{"title":"Not Found","status":404}`)
}

func (p *productosFalso) reiniciar() {
	p.mu.Lock()
	p.recibidas = nil
	p.mu.Unlock()
}

func (p *productosFalso) copia() []credenciales {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]credenciales(nil), p.recibidas...)
}

// productosURL es la URL del productosFalso (PRODUCTOS_URL de la API).
var productosURL string

// identidadFalsa hace de servicio de Identidad: sirve el JWKS (AUTH_JWKS_URL) y
// firma los tokens de cada perfil. tokens["admin"] es el que usan pedir y enviar
// por defecto.
var (
	jwksURL string
	tokens  = map[string]string{}
)

func identidadFalsa(t *testing.T) {
	t.Helper()
	emisor, err := emisorprueba.Nuevo(emisorJWT)
	if err != nil {
		t.Fatal(err)
	}
	servidor := httptest.NewServer(emisor)
	t.Cleanup(servidor.Close)
	jwksURL = servidor.URL + "/.well-known/jwks.json"
	for perfil := range emisorprueba.Perfiles {
		if tokens[perfil], err = emisor.TokenDePerfil(perfil, audienciaJWT); err != nil {
			t.Fatal(err)
		}
	}
	if tokens["expirado"], err = emisor.Token(emisorprueba.Sujetos["admin"], audienciaJWT, emisorprueba.Perfiles["admin"], -time.Minute); err != nil {
		t.Fatal(err)
	}
}

// reporte junta las líneas deterministas que se comparan con el golden.
type reporte struct{ lineas []string }

func (r *reporte) agregar(formato string, args ...any) {
	r.lineas = append(r.lineas, fmt.Sprintf(formato, args...))
}

func TestCatalogo(t *testing.T) {
	ctx := context.Background()
	binario := compilarAPI(t)
	binarioMigrar = compilar(t, "./cmd/migrar", "migrar")
	servidor := servidorPostgres(t)
	var rep reporte

	db := nuevaBase(t, servidor)
	migrar(t, db, &rep)

	stock := &stockFalso{}
	servidorStock := httptest.NewServer(stock)
	t.Cleanup(servidorStock.Close)
	productos := &productosFalso{}
	servidorProductos := httptest.NewServer(productos)
	t.Cleanup(servidorProductos.Close)
	productosURL = servidorProductos.URL
	identidadFalsa(t)

	api := arrancar(t, binario, entorno("test", db, servidorStock.URL))
	for _, ruta := range []string{"/healthz", "/readyz", "/api/estado", "/api/docs"} {
		r := pedir(t, ruta, nil)
		esperar(t, r.estado == http.StatusOK, "%s respondió %d", ruta, r.estado)
		if ruta == "/api/estado" {
			var estado service.Estado
			decodificar(t, r, &estado)
			esperar(t, estado.Servicio == "catalogo", "servicio %q", estado.Servicio)
		}
		rep.agregar("%s: %d", ruta, r.estado)
	}
	revisarAcceso(t, &rep)
	publicar(t, &rep)
	revisarTabla(t, ctx, db, &rep)
	revisarCatalogo(t, stock, &rep)
	revisarReenvioProductos(t, productos, &rep)
	api.detener(t)

	api = arrancar(t, binario, entorno("prod", db, servidorStock.URL))
	for _, ruta := range []string{"/api/docs", "/api/openapi.yaml"} {
		r := pedir(t, ruta, nil)
		esperar(t, r.estado == http.StatusNotFound, "prod %s respondió %d", ruta, r.estado)
		rep.agregar("prod %s: %d", ruta, r.estado)
	}
	api.detener(t)

	// Modo de falla 2: configuración incompleta.
	sinDB := entorno("test", db, servidorStock.URL)
	delete(sinDB, "DATABASE_URL")
	codigo := codigoSalida(t, binario, sinDB)
	esperar(t, codigo == 1, "sin DATABASE_URL terminó con %d", codigo)
	rep.agregar("Configuración incompleta (sin DATABASE_URL): código %d", codigo)

	// Modo de falla 12: Stock caído responde 503 rápido, sin colgar la request.
	api = arrancar(t, binario, entorno("test", db, "http://127.0.0.1:1"))
	inicio := time.Now()
	r := pedir(t, "/api/catalogo", nil)
	esperar(t, r.estado == http.StatusServiceUnavailable && r.esProblema(), "Stock caído: %d %s", r.estado, r.tipo)
	esperar(t, time.Since(inicio) < 6*time.Second, "la request quedó colgada")
	rep.agregar("Stock no disponible: %d problem+json", r.estado)
	api.detener(t)

	// Modo de falla 12: Productos caído responde 503 rápido, sin colgar la request.
	sinProductos := entorno("test", db, servidorStock.URL)
	sinProductos["PRODUCTOS_URL"] = "http://127.0.0.1:1"
	api = arrancar(t, binario, sinProductos)
	inicio = time.Now()
	r = pedir(t, "/api/catalogo", nil)
	esperar(t, r.estado == http.StatusServiceUnavailable && r.esProblema(), "Productos caído: %d %s", r.estado, r.tipo)
	esperar(t, time.Since(inicio) < 6*time.Second, "la request quedó colgada")
	esperar(t, !detalleInterno.Match(r.cuerpo), "el error expone detalles internos: %s", r.cuerpo)
	rep.agregar("Productos no disponible: %d problem+json", r.estado)
	api.detener(t)

	// /readyz exige la base migrada, no solo que PostgreSQL conteste.
	api = arrancar(t, binario, entorno("test", nuevaBase(t, servidor), servidorStock.URL))
	r = pedir(t, "/readyz", nil)
	esperar(t, r.estado == http.StatusServiceUnavailable, "/readyz sin migraciones respondió %d", r.estado)
	rep.agregar("PostgreSQL sin migraciones: /readyz %d", r.estado)
	api.detener(t)

	api = arrancar(t, binario, entorno("test", "postgres://postgres:prueba@127.0.0.1:1/postgres?sslmode=disable", servidorStock.URL))
	r = pedir(t, "/readyz", nil)
	esperar(t, r.estado == http.StatusServiceUnavailable, "/readyz sin PostgreSQL respondió %d", r.estado)
	rep.agregar("PostgreSQL no disponible: /readyz %d", r.estado)
	api.detener(t)

	revisarSeed(t, nuevaBase(t, servidor), &rep)

	compararGolden(t, rep)
}

// revisarSeed aplica dos veces el seed del perfil dev (db/seed/dev.sql) sobre una
// base migrada: debe dejar las tres publicaciones de demo sin duplicarlas.
func revisarSeed(t *testing.T, db string, rep *reporte) {
	t.Helper()
	migrar(t, db, &reporte{})
	seed, err := os.ReadFile("../db/seed/dev.sql")
	if err != nil {
		t.Fatal(err)
	}
	conexion, err := sql.Open("pgx", db)
	if err != nil {
		t.Fatal(err)
	}
	defer conexion.Close()
	for range 2 {
		if _, err := conexion.Exec(string(seed)); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	var total, visibles int
	if err := conexion.QueryRow("SELECT count(*), count(*) FILTER (WHERE visible) FROM items_catalogo").Scan(&total, &visibles); err != nil {
		t.Fatal(err)
	}
	esperar(t, total == 3 && visibles == 3, "seed: %d publicaciones, %d visibles", total, visibles)
	rep.agregar("Seed de desarrollo aplicado dos veces: %d publicaciones visibles, sin duplicados", total)
}

// migrar aplica las migraciones con el binario real de la imagen migrate
// (cmd/migrar): up, reset (todas las Down) y up de nuevo.
func migrar(t *testing.T, db string, rep *reporte) {
	t.Helper()
	for _, comando := range []string{"up", "reset", "up"} {
		cmd := exec.Command(binarioMigrar, "-dir", "../db/migrations", comando)
		e := map[string]string{"GOOSE_DBSTRING": db}
		if dir := os.Getenv("E2E_GOCOVERDIR"); dir != "" {
			e["GOCOVERDIR"] = dir
		}
		cmd.Env = variables(e)
		if salida, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("migrar %s: %v\n%s", comando, err, salida)
		}
	}
	rep.agregar("Migraciones goose: up, down a 0 y up de nuevo sin errores")
}

// revisarAcceso cubre el modo de falla 18 con el binario real: sin token o con
// un token inválido responde 401, y sin el permiso de la operación, 403.
func revisarAcceso(t *testing.T, rep *reporte) {
	t.Helper()
	casos := []struct {
		caso         string
		metodo, auth string
		estado       int
	}{
		{"GET /api/catalogo sin token", http.MethodGet, "", http.StatusUnauthorized},
		{"GET /api/catalogo con token expirado", http.MethodGet, "Bearer " + tokens["expirado"], http.StatusUnauthorized},
		{"GET /api/catalogo perfil operacion", http.MethodGet, "Bearer " + tokens["operacion"], http.StatusOK},
		{"POST /api/catalogo perfil operacion", http.MethodPost, "Bearer " + tokens["operacion"], http.StatusForbidden},
		{"GET /api/catalogo perfil sin-permisos", http.MethodGet, "Bearer " + tokens["sin-permisos"], http.StatusForbidden},
	}
	for _, c := range casos {
		var r respuesta
		if c.metodo == http.MethodPost {
			var err error
			r, err = enviarComo(c.auth, map[string]any{"producto_id": idTeclado})
			if err != nil {
				t.Fatalf("%s: %v", c.caso, err)
			}
		} else {
			r = pedir(t, "/api/catalogo", map[string]string{"Authorization": c.auth})
		}
		esperar(t, r.estado == c.estado, "%s: %d %s", c.caso, r.estado, r.cuerpo)
		if r.estado >= 400 {
			esperar(t, r.esProblema(), "%s: Content-Type %q", c.caso, r.tipo)
			esperar(t, !detalleInterno.Match(r.cuerpo), "el error expone detalles internos: %s", r.cuerpo)
			rep.agregar("%s: %d problem+json", c.caso, r.estado)
		} else {
			rep.agregar("%s: %d", c.caso, r.estado)
		}
	}
}

// publicar arma el catálogo por la API, como lo haría un administrador, y prueba
// los rechazos de POST /api/catalogo.
func publicar(t *testing.T, rep *reporte) {
	t.Helper()
	var vacio []service.ItemCatalogo
	r := pedir(t, "/api/catalogo", nil)
	decodificar(t, r, &vacio)
	esperar(t, r.estado == http.StatusOK && len(vacio) == 0, "sin publicaciones: %d %s", r.estado, r.cuerpo)
	rep.agregar("/api/catalogo sin publicaciones: %d, lista vacía", r.estado)

	r = enviar(t, map[string]any{"producto_id": idTeclado, "visible": true})
	esperar(t, r.estado == http.StatusCreated, "publicar teclado: %d %s", r.estado, r.cuerpo)
	rep.agregar("POST /api/catalogo: %d", r.estado)

	r = enviar(t, map[string]any{"producto_id": idMouse})
	esperar(t, r.estado == http.StatusCreated, "publicar mouse sin visible: %d %s", r.estado, r.cuerpo)
	rep.agregar("POST /api/catalogo sin visible: %d", r.estado)

	// Varias publicaciones simultáneas del mismo producto: la clave primaria de
	// items_catalogo deja pasar solo una, sin importar el orden en que lleguen.
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		estados  = map[int]int{}
		problema = true
		fallas   []error
		partida  = make(chan struct{})
	)
	for range publicacionesConcurrentes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-partida
			r, err := enviarCuerpo(map[string]any{"producto_id": idHub, "visible": true})
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				fallas = append(fallas, err)
				return
			}
			estados[r.estado]++
			if r.estado == http.StatusConflict && !r.esProblema() {
				problema = false
			}
		}()
	}
	close(partida)
	wg.Wait()
	esperar(t, len(fallas) == 0, "POST simultáneos fallaron: %v", fallas)
	esperar(t, estados[http.StatusCreated] == 1 && estados[http.StatusConflict] == publicacionesConcurrentes-1 && problema,
		"publicaciones simultáneas: %v", estados)
	rep.agregar("%d POST simultáneos del mismo producto: %d con 201, %d con 409 problem+json",
		publicacionesConcurrentes, estados[http.StatusCreated], estados[http.StatusConflict])

	rechazos := []struct {
		caso   string
		cuerpo map[string]any
		estado int
	}{
		{"producto ya publicado", map[string]any{"producto_id": idTeclado}, http.StatusConflict},
		{"producto inexistente", map[string]any{"producto_id": idInexistente}, http.StatusNotFound},
		{"producto_id no UUID", map[string]any{"producto_id": idMalFormado}, http.StatusUnprocessableEntity},
		{"precio (dato de Productos)", map[string]any{"producto_id": idTeclado, "precio": 52990}, http.StatusUnprocessableEntity},
	}
	for _, c := range rechazos {
		r := enviar(t, c.cuerpo)
		esperar(t, r.estado == c.estado && r.esProblema(), "%s: %d %s", c.caso, r.estado, r.cuerpo)
		esperar(t, !detalleInterno.Match(r.cuerpo), "el error expone detalles internos: %s", r.cuerpo)
		rep.agregar("POST /api/catalogo %s: %d problem+json", c.caso, r.estado)
	}
}

// revisarTabla confirma en la base que el catálogo guarda solo sus
// publicaciones y no copia datos del Servicio de Productos (dueño único del dato).
func revisarTabla(t *testing.T, ctx context.Context, db string, rep *reporte) {
	t.Helper()
	conexion, err := pgx.Connect(ctx, db)
	if err != nil {
		t.Fatalf("conectar a la base del catálogo: %v", err)
	}
	defer conexion.Close(ctx)
	filas, err := conexion.Query(ctx, `SELECT table_name || '.' || column_name FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name <> 'goose_db_version' ORDER BY table_name, ordinal_position`)
	if err != nil {
		t.Fatalf("columnas de la base: %v", err)
	}
	columnas, err := pgx.CollectRows(filas, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("leer columnas: %v", err)
	}
	rep.agregar("Columnas propias del catálogo: %s", strings.Join(columnas, ", "))

	var publicadas, visibles int
	if err := conexion.QueryRow(ctx, "SELECT count(*), count(*) FILTER (WHERE visible) FROM items_catalogo").Scan(&publicadas, &visibles); err != nil {
		t.Fatalf("contar publicaciones: %v", err)
	}
	rep.agregar("items_catalogo: %d publicaciones, %d visibles", publicadas, visibles)

	// Cada publicación que funcionó deja quién, qué y cuándo; los rechazos (409 de
	// los POST simultáneos, 404, 422) no dejan registro. Se ordena por acción para
	// que el reporte no dependa de qué POST simultáneo ganó.
	filas, err = conexion.Query(ctx, "SELECT actor || ' | ' || accion FROM auditoria WHERE fecha IS NOT NULL ORDER BY accion")
	if err != nil {
		t.Fatalf("leer auditoría: %v", err)
	}
	auditoria, err := pgx.CollectRows(filas, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("leer auditoría: %v", err)
	}
	esperar(t, len(auditoria) == publicadas, "auditoría con %d registros para %d publicaciones: %v", len(auditoria), publicadas, auditoria)
	for _, registro := range auditoria {
		rep.agregar("auditoria: %s", registro)
	}
}

// revisarCatalogo cubre los modos de falla 5 a 11 y 17 de docs/modos-de-falla.md.
func revisarCatalogo(t *testing.T, stock *stockFalso, rep *reporte) {
	t.Helper()
	var items []service.ItemCatalogo
	r := pedir(t, "/api/catalogo", nil)
	esperar(t, r.estado == http.StatusOK, "/api/catalogo respondió %d", r.estado)
	decodificar(t, r, &items)
	esperar(t, len(items) > 0, "catálogo vacío")
	for _, item := range items {
		esperar(t, item.Disponible && item.Stock > 0, "%s no es vendible", item.SKU)
		esperar(t, item.Moneda == "CLP" && item.Precio > 0, "%s tiene precio %d %s", item.SKU, item.Precio, item.Moneda)
		if item.ID == idTeclado {
			esperar(t, item.ImagenURL != nil && *item.ImagenURL == "http://localhost:5131/api/productos/"+idTeclado+"/imagen?v=abc123" && item.ImagenAlt != nil && *item.ImagenAlt == "Teclado Mecánico RGB", "%s no propaga su imagen: %+v", item.SKU, item)
		}
	}
	rep.agregar("/api/catalogo: %d, %d productos vendibles", r.estado, len(items))

	// Modo de falla 11: paginación, con el total en X-Total-Count.
	r = pedir(t, "/api/catalogo?pagina=2&tamano=2", nil)
	decodificar(t, r, &items)
	esperar(t, r.estado == http.StatusOK && len(items) == 1, "página 2: %d con %d ítems", r.estado, len(items))
	total := r.encabezados.Get("X-Total-Count")
	esperar(t, total == "3", "X-Total-Count %q", total)
	rep.agregar("/api/catalogo?pagina=2&tamano=2: %d, %d de %s productos", r.estado, len(items), total)

	categoria := "Periféricos"
	r = pedir(t, "/api/catalogo?categoria="+url.QueryEscape(categoria), nil)
	decodificar(t, r, &items)
	for _, item := range items {
		esperar(t, item.Categoria == categoria, "%s es de %q", item.SKU, item.Categoria)
	}
	rep.agregar("/api/catalogo?categoria=%s: %d, %d productos", categoria, r.estado, len(items))

	// categoria_id reemplaza al filtro por nombre, que queda obsoleto.
	r = pedir(t, "/api/catalogo?categoria_id="+idAccesorios, nil)
	decodificar(t, r, &items)
	esperar(t, len(items) > 0, "sin productos en Accesorios")
	for _, item := range items {
		esperar(t, len(item.CategoriaIDs) == 1 && item.CategoriaIDs[0] == idAccesorios, "%s tiene categorías %v", item.SKU, item.CategoriaIDs)
	}
	rep.agregar("/api/catalogo?categoria_id={id}: %d, %d productos", r.estado, len(items))

	r = pedir(t, "/api/catalogo?categoria=Inexistente", nil)
	esperar(t, r.estado == http.StatusOK && strings.TrimSpace(string(r.cuerpo)) == "[]", "un filtro sin resultados debe devolver []: %s", r.cuerpo)
	rep.agregar("/api/catalogo?categoria=Inexistente: %d, lista vacía", r.estado)

	var detalle service.ItemCatalogo
	r = pedir(t, "/api/catalogo/"+idTeclado, nil)
	decodificar(t, r, &detalle)
	esperar(t, r.estado == http.StatusOK && detalle.ID == idTeclado && detalle.Precio == 49990, "detalle: %d %+v", r.estado, detalle)
	esperar(t, detalle.ImagenURL != nil && *detalle.ImagenURL == "http://localhost:5131/api/productos/"+idTeclado+"/imagen?v=abc123" && detalle.ImagenAlt != nil && *detalle.ImagenAlt == "Teclado Mecánico RGB", "el detalle no propaga la imagen: %+v", detalle)
	rep.agregar("/api/catalogo/{id} existente: %d", r.estado)

	for _, caso := range []struct{ nombre, id string }{{"inexistente", idInexistente}} {
		r = pedir(t, "/api/catalogo/"+caso.id, nil)
		esperar(t, r.estado == http.StatusNotFound && r.esProblema(), "%s: %d %s", caso.nombre, r.estado, r.tipo)
		esperar(t, !detalleInterno.Match(r.cuerpo), "el error expone detalles internos: %s", r.cuerpo)
		rep.agregar("/api/catalogo/{id} %s: %d problem+json", caso.nombre, r.estado)
	}

	// Modo de falla 10: id que no es UUID.
	r = pedir(t, "/api/catalogo/"+idMalFormado, nil)
	esperar(t, r.estado == http.StatusUnprocessableEntity && r.esProblema(), "id no UUID: %d %s", r.estado, r.tipo)
	rep.agregar("/api/catalogo/{id} no UUID: %d problem+json", r.estado)

	var categorias []service.Categoria
	r = pedir(t, "/api/categorias", nil)
	decodificar(t, r, &categorias)
	esperar(t, r.estado == http.StatusOK && len(categorias) > 0, "categorías: %d %v", r.estado, categorias)
	rep.agregar("/api/categorias: %d, %d categorías", r.estado, len(categorias))

	// El catálogo pide el stock con el listado paginado de Stock (de a 100), no con
	// una llamada por producto, y también reenvía el JWT y el X-Request-Id.
	stock.reiniciar()
	r = pedir(t, "/api/catalogo", map[string]string{"X-Request-Id": "e2e-listado"})
	esperar(t, r.estado == http.StatusOK, "catálogo: %d", r.estado)
	paginas := stock.paginasPedidas()
	esperar(t, slices.Equal(paginas, []string{"limite=100 desplazamiento=0", "limite=100 desplazamiento=100"}), "páginas pedidas a Stock: %v", paginas)
	listados := stock.copia()
	esperar(t, len(listados) == 2 && listados[0] == credenciales{"Bearer " + tokens["admin"], "e2e-listado"}, "Stock recibió %+v", listados)
	rep.agregar("Listado de Stock: %d páginas de 100 para encontrar los %d productos, sin consultas por producto", len(paginas), len(existencias))

	// Modo de falla 17: el JWT y el X-Request-Id llegan a Stock.
	stock.reiniciar()
	r = pedir(t, "/api/catalogo/"+idTeclado, map[string]string{"Cookie": "sesion=" + tokens["operacion"], "X-Request-Id": "e2e-req-1"})
	esperar(t, r.estado == http.StatusOK, "detalle con sesión: %d", r.estado)
	esperar(t, r.encabezados.Get("X-Request-Id") == "e2e-req-1", "X-Request-Id devuelto %q", r.encabezados.Get("X-Request-Id"))
	recibidas := stock.copia()
	esperar(t, len(recibidas) == 1 && recibidas[0] == credenciales{"Bearer " + tokens["operacion"], "e2e-req-1"}, "Stock recibió %+v", recibidas)
	rep.agregar("Reenvío a Stock: Bearer y X-Request-Id propagados")

	// PATCH /api/catalogo/{id}: ocultar el mouse y volver a mostrarlo.
	r = enviarMetodo(t, http.MethodPatch, "/api/catalogo/"+idMouse, map[string]any{"visible": false})
	esperar(t, r.estado == http.StatusOK, "PATCH ocultar mouse: %d %s", r.estado, r.cuerpo)
	rep.agregar("PATCH /api/catalogo/{id} ocultar: %d", r.estado)

	r = pedir(t, "/api/catalogo/"+idMouse, nil)
	esperar(t, r.estado == http.StatusNotFound, "mouse oculto en GET: %d", r.estado)

	var conOcultos []service.ItemCatalogo
	r = pedir(t, "/api/catalogo?incluir_ocultos=true", nil)
	decodificar(t, r, &conOcultos)
	esperar(t, r.estado == http.StatusOK && len(conOcultos) == 3, "catálogo con ocultos: %d, %d ítems", r.estado, len(conOcultos))
	rep.agregar("/api/catalogo?incluir_ocultos=true: %d, %d productos", r.estado, len(conOcultos))

	r = enviarMetodo(t, http.MethodPatch, "/api/catalogo/"+idMouse, map[string]any{"visible": true})
	esperar(t, r.estado == http.StatusOK, "PATCH mostrar mouse: %d %s", r.estado, r.cuerpo)
	rep.agregar("PATCH /api/catalogo/{id} mostrar: %d", r.estado)

	revisarVersion(t, rep)

	r = enviarMetodo(t, http.MethodPatch, "/api/catalogo/"+idInexistente, map[string]any{"visible": false})
	esperar(t, r.estado == http.StatusNotFound && r.esProblema(), "PATCH inexistente: %d %s", r.estado, r.cuerpo)
	rep.agregar("PATCH /api/catalogo/{id} inexistente: %d problem+json", r.estado)

	r = enviarMetodo(t, http.MethodPatch, "/api/catalogo/"+idMalFormado, map[string]any{"visible": false})
	esperar(t, r.estado == http.StatusUnprocessableEntity && r.esProblema(), "PATCH no UUID: %d %s", r.estado, r.cuerpo)
	rep.agregar("PATCH /api/catalogo/{id} no UUID: %d problem+json", r.estado)

	// DELETE /api/catalogo/{id}: eliminar el hub y confirmar 204 y luego 404.
	r = enviarMetodo(t, http.MethodDelete, "/api/catalogo/"+idHub, nil)
	esperar(t, r.estado == http.StatusNoContent && len(r.cuerpo) == 0, "DELETE hub: %d %s", r.estado, r.cuerpo)
	rep.agregar("DELETE /api/catalogo/{id}: %d", r.estado)

	r = pedir(t, "/api/catalogo/"+idHub, nil)
	esperar(t, r.estado == http.StatusNotFound, "hub eliminado en GET: %d", r.estado)

	var disponibles []service.ProductoDisponible
	r = pedir(t, "/api/catalogo/disponibles", nil)
	decodificar(t, r, &disponibles)
	esperar(t, r.estado == http.StatusOK && len(disponibles) == 1 && disponibles[0].ID == idHub, "disponibles: %d %+v", r.estado, disponibles)
	rep.agregar("/api/catalogo/disponibles: %d, %d disponible", r.estado, len(disponibles))

	r = enviarMetodo(t, http.MethodDelete, "/api/catalogo/"+idHub, nil)
	esperar(t, r.estado == http.StatusNotFound && r.esProblema(), "DELETE repetido: %d %s", r.estado, r.cuerpo)
	rep.agregar("DELETE /api/catalogo/{id} inexistente: %d problem+json", r.estado)

	r = enviarMetodo(t, http.MethodDelete, "/api/catalogo/"+idMalFormado, nil)
	esperar(t, r.estado == http.StatusUnprocessableEntity && r.esProblema(), "DELETE no UUID: %d %s", r.estado, r.cuerpo)
	rep.agregar("DELETE /api/catalogo/{id} no UUID: %d problem+json", r.estado)
}

// revisarReenvioProductos cubre el modo de falla 17 hacia Productos: el JWT y el
// X-Request-Id de la request original llegan en cada llamada.
func revisarReenvioProductos(t *testing.T, productos *productosFalso, rep *reporte) {
	t.Helper()
	productos.reiniciar()
	r := pedir(t, "/api/catalogo/"+idTeclado, map[string]string{"Cookie": "sesion=" + tokens["operacion"], "X-Request-Id": "e2e-productos"})
	esperar(t, r.estado == http.StatusOK, "detalle con sesión: %d", r.estado)
	recibidas := productos.copia()
	esperar(t, len(recibidas) > 0, "Productos no recibió llamadas")
	for _, c := range recibidas {
		esperar(t, c == credenciales{"Bearer " + tokens["operacion"], "e2e-productos"}, "Productos recibió %+v", c)
	}
	rep.agregar("Reenvío a Productos: Bearer y X-Request-Id propagados")
}

// revisarVersion cubre el modo de falla 19: dos administradores cambian la misma
// publicación a la vez con la versión que leyeron, y solo uno de los cambios se aplica.
func revisarVersion(t *testing.T, rep *reporte) {
	t.Helper()
	var leido service.ItemCatalogo
	r := pedir(t, "/api/catalogo/"+idMouse, nil)
	decodificar(t, r, &leido)
	esperar(t, r.estado == http.StatusOK && leido.Version > 0, "detalle del mouse: %d %+v", r.estado, leido)

	estados := make(chan int, publicacionesConcurrentes)
	var grupo sync.WaitGroup
	for range publicacionesConcurrentes {
		grupo.Go(func() {
			r, err := pedirComoAdmin(http.MethodPatch, "/api/catalogo/"+idMouse, map[string]any{"visible": true, "version": leido.Version})
			if err != nil || (r.estado == http.StatusConflict && !r.esProblema()) {
				estados <- 0
				return
			}
			estados <- r.estado
		})
	}
	grupo.Wait()
	close(estados)
	conteo := map[int]int{}
	for e := range estados {
		conteo[e]++
	}
	esperar(t, conteo[http.StatusOK] == 1 && conteo[http.StatusConflict] == publicacionesConcurrentes-1,
		"PATCH simultáneos con la misma versión: %v", conteo)
	rep.agregar("%d PATCH simultáneos con la misma versión: 1 con 200, %d con 409 problem+json",
		publicacionesConcurrentes, conteo[http.StatusConflict])

	r = enviarMetodo(t, http.MethodPatch, "/api/catalogo/"+idMouse, map[string]any{"visible": false, "version": leido.Version})
	esperar(t, r.estado == http.StatusConflict && r.esProblema(), "PATCH con versión vieja: %d %s", r.estado, r.cuerpo)
	rep.agregar("PATCH /api/catalogo/{id} con versión vieja: %d problem+json", r.estado)

	var actual service.ItemCatalogo
	decodificar(t, pedir(t, "/api/catalogo/"+idMouse, nil), &actual)
	esperar(t, actual.Version == leido.Version+1, "versión después del cambio: %d, antes %d", actual.Version, leido.Version)
	rep.agregar("Versión después de un cambio aceptado: +1")
}

var detalleInterno = regexp.MustCompile(`(?i)goroutine|\.go:\d|select |insert |pgx|sqlstate`)

// binarioMigrar es cmd/migrar compilado con -cover: lo usa migrar.
var binarioMigrar string

// compilarAPI construye cmd/api con -cover. Si E2E_GOCOVERDIR está definida, el
// binario deja ahí su cobertura para SonarQube.
func compilarAPI(t *testing.T) string {
	t.Helper()
	return compilar(t, "./cmd/api", "catalogo")
}

// compilar construye un comando del módulo con -cover en una carpeta temporal.
func compilar(t *testing.T, paquete, nombre string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		nombre += ".exe"
	}
	binario := filepath.Join(t.TempDir(), nombre)
	cmd := exec.Command("go", "build", "-cover", "-o", binario, paquete)
	cmd.Dir = ".."
	if salida, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compilar %s: %v\n%s", paquete, err, salida)
	}
	return binario
}

// nuevaBase crea una base vacía en el servidor y la borra al terminar la prueba.
func nuevaBase(t *testing.T, servidor string) string {
	t.Helper()
	ctx := context.Background()
	nombre := fmt.Sprintf("catalogo_e2e_%d", time.Now().UnixNano())
	admin, err := pgx.Connect(ctx, servidor)
	if err != nil {
		t.Fatalf("conectar a PostgreSQL: %v", err)
	}
	defer admin.Close(ctx)
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{nombre}.Sanitize()); err != nil {
		t.Fatalf("crear base %s: %v", nombre, err)
	}
	t.Cleanup(func() {
		admin, err := pgx.Connect(ctx, servidor)
		if err != nil {
			t.Errorf("conectar para borrar %s: %v", nombre, err)
			return
		}
		defer admin.Close(ctx)
		if _, err := admin.Exec(ctx, "DROP DATABASE "+pgx.Identifier{nombre}.Sanitize()+" WITH (FORCE)"); err != nil {
			t.Errorf("borrar base %s: %v", nombre, err)
		}
	})
	u, err := url.Parse(servidor)
	if err != nil || u.Scheme == "" {
		t.Fatalf("TEST_DATABASE_URL debe ser una URL postgres://: %v", err)
	}
	u.Path = "/" + nombre
	return u.String()
}

func entorno(api, db, stockURL string) map[string]string {
	e := map[string]string{
		"API_ENV":       api,
		"API_PORT":      "8080",
		"DATABASE_URL":  db,
		"AUTH_JWKS_URL": jwksURL,
		"AUTH_ISSUER":   emisorJWT,
		"AUTH_AUDIENCE": audienciaJWT,
		"FRONTEND_URL":  "http://localhost:5120",
		"PRODUCTOS_URL": productosURL,
		"STOCK_URL":     stockURL,
		"TZ":            "America/Santiago",
	}
	if dir := os.Getenv("E2E_GOCOVERDIR"); dir != "" {
		e["GOCOVERDIR"] = dir
	}
	return e
}

// variables arma el entorno del proceso: el del sistema sin las variables de la
// API, más las indicadas.
func variables(e map[string]string) []string {
	propias := map[string]bool{"GOCOVERDIR": true}
	for _, n := range []string{"API_ENV", "API_PORT", "DATABASE_URL", "AUTH_JWKS_URL", "AUTH_ISSUER", "AUTH_AUDIENCE", "FRONTEND_URL", "PRODUCTOS_URL", "STOCK_URL", "TZ"} {
		propias[n] = true
	}
	var salida []string
	for _, v := range os.Environ() {
		if nombre, _, _ := strings.Cut(v, "="); !propias[nombre] {
			salida = append(salida, v)
		}
	}
	for n, v := range e {
		salida = append(salida, n+"="+v)
	}
	return salida
}

type procesoAPI struct {
	cmd       *exec.Cmd
	salida    *bytes.Buffer
	fin       chan error
	terminado bool
}

// arrancar inicia la API y espera a que /healthz responda.
func arrancar(t *testing.T, binario string, e map[string]string) *procesoAPI {
	t.Helper()
	p := &procesoAPI{cmd: exec.Command(binario), salida: &bytes.Buffer{}, fin: make(chan error, 1)}
	p.cmd.Env = variables(e)
	p.cmd.Stdout = p.salida
	p.cmd.Stderr = p.salida
	if err := p.cmd.Start(); err != nil {
		t.Fatalf("iniciar la API: %v", err)
	}
	go func() { p.fin <- p.cmd.Wait() }()
	t.Cleanup(func() { p.detener(t) })
	cliente := http.Client{Timeout: time.Second}
	for range 100 {
		select {
		case err := <-p.fin:
			p.fin <- err
			t.Fatalf("la API terminó al iniciar: %v\n%s", err, p.salida)
		default:
		}
		if res, err := cliente.Get(apiURL + "/healthz"); err == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return p
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("la API no inició en 10 s\n%s", p.salida)
	return nil
}

// detener pide a la API terminar ordenadamente para que escriba su cobertura.
func (p *procesoAPI) detener(t *testing.T) {
	t.Helper()
	if p.terminado {
		return
	}
	p.terminado = true
	if runtime.GOOS == "windows" || p.cmd.Process.Signal(os.Interrupt) != nil {
		_ = p.cmd.Process.Kill()
	}
	select {
	case err := <-p.fin:
		p.fin <- err
	case <-time.After(10 * time.Second):
		_ = p.cmd.Process.Kill()
		t.Errorf("la API no terminó en 10 s")
	}
}

// codigoSalida ejecuta la API y devuelve su código de salida, o -1 si no
// terminó en 5 segundos.
func codigoSalida(t *testing.T, binario string, e map[string]string) int {
	t.Helper()
	ctx, cancelar := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelar()
	cmd := exec.CommandContext(ctx, binario)
	cmd.Env = variables(e)
	err := cmd.Run()
	var salida *exec.ExitError
	switch {
	case err == nil:
		return 0
	case ctx.Err() != nil:
		return -1
	case errors.As(err, &salida):
		return salida.ExitCode()
	}
	t.Fatalf("ejecutar la API: %v", err)
	return -1
}

type respuesta struct {
	estado      int
	tipo        string
	cuerpo      []byte
	encabezados http.Header
}

func (r respuesta) esProblema() bool { return strings.HasPrefix(r.tipo, "application/problem+json") }

func pedir(t *testing.T, ruta string, encabezados map[string]string) respuesta {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, apiURL+ruta, nil)
	if err != nil {
		t.Fatalf("request %s: %v", ruta, err)
	}
	// Sin credenciales explícitas va el token admin. Una Authorization vacía
	// prueba la request sin token.
	_, conAuth := encabezados["Authorization"]
	if _, conCookie := encabezados["Cookie"]; !conAuth && !conCookie {
		req.Header.Set("Authorization", "Bearer "+tokens["admin"])
	}
	for n, v := range encabezados {
		if v != "" {
			req.Header.Set(n, v)
		}
	}
	cliente := http.Client{Timeout: 15 * time.Second}
	res, err := cliente.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", ruta, err)
	}
	defer res.Body.Close()
	cuerpo, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("leer %s: %v", ruta, err)
	}
	return respuesta{res.StatusCode, res.Header.Get("Content-Type"), cuerpo, res.Header}
}

// enviar hace POST /api/catalogo con el cuerpo en JSON.
func enviar(t *testing.T, cuerpo map[string]any) respuesta {
	t.Helper()
	r, err := enviarCuerpo(cuerpo)
	if err != nil {
		t.Fatalf("POST /api/catalogo: %v", err)
	}
	return r
}

// enviarCuerpo es enviar sin testing.T, para usarlo desde otras goroutines. Usa
// el token admin.
func enviarCuerpo(cuerpo map[string]any) (respuesta, error) {
	return enviarComo("Bearer "+tokens["admin"], cuerpo)
}

// enviarComo hace POST /api/catalogo con la Authorization dada.
func enviarComo(autorizacion string, cuerpo map[string]any) (respuesta, error) {
	datos, err := json.Marshal(cuerpo)
	if err != nil {
		return respuesta{}, err
	}
	req, err := http.NewRequest(http.MethodPost, apiURL+"/api/catalogo", bytes.NewReader(datos))
	if err != nil {
		return respuesta{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if autorizacion != "" {
		req.Header.Set("Authorization", autorizacion)
	}
	cliente := http.Client{Timeout: 15 * time.Second}
	res, err := cliente.Do(req)
	if err != nil {
		return respuesta{}, err
	}
	defer res.Body.Close()
	leido, err := io.ReadAll(res.Body)
	if err != nil {
		return respuesta{}, err
	}
	return respuesta{res.StatusCode, res.Header.Get("Content-Type"), leido, res.Header}, nil
}

// enviarMetodo envía una request HTTP con método y cuerpo JSON opcional usando el token admin.
func enviarMetodo(t *testing.T, metodo, ruta string, cuerpo map[string]any) respuesta {
	t.Helper()
	r, err := pedirComoAdmin(metodo, ruta, cuerpo)
	if err != nil {
		t.Fatalf("%s %s: %v", metodo, ruta, err)
	}
	return r
}

// pedirComoAdmin es enviarMetodo sin *testing.T, para usarlo desde goroutines.
func pedirComoAdmin(metodo, ruta string, cuerpo map[string]any) (respuesta, error) {
	var body io.Reader
	if cuerpo != nil {
		datos, err := json.Marshal(cuerpo)
		if err != nil {
			return respuesta{}, err
		}
		body = bytes.NewReader(datos)
	}
	req, err := http.NewRequest(metodo, apiURL+ruta, body)
	if err != nil {
		return respuesta{}, err
	}
	req.Header.Set("Authorization", "Bearer "+tokens["admin"])
	if cuerpo != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	cliente := http.Client{Timeout: 15 * time.Second}
	res, err := cliente.Do(req)
	if err != nil {
		return respuesta{}, err
	}
	defer res.Body.Close()
	leido, err := io.ReadAll(res.Body)
	if err != nil {
		return respuesta{}, err
	}
	return respuesta{res.StatusCode, res.Header.Get("Content-Type"), leido, res.Header}, nil
}

func decodificar(t *testing.T, r respuesta, destino any) {
	t.Helper()
	if err := json.Unmarshal(r.cuerpo, destino); err != nil {
		t.Fatalf("JSON inválido (%d): %v\n%s", r.estado, err, r.cuerpo)
	}
}

func esperar(t *testing.T, condicion bool, formato string, args ...any) {
	t.Helper()
	if !condicion {
		t.Fatalf(formato, args...)
	}
}

// compararGolden compara el reporte con el golden, o lo reescribe con -actualizar.
func compararGolden(t *testing.T, rep reporte) {
	t.Helper()
	obtenido := strings.Join(rep.lineas, "\n") + "\n"
	if *actualizar {
		if err := os.WriteFile(rutaGolden, []byte(obtenido), 0o644); err != nil {
			t.Fatalf("escribir %s: %v", rutaGolden, err)
		}
		return
	}
	esperado, err := os.ReadFile(rutaGolden)
	if err != nil {
		t.Fatalf("leer %s: %v", rutaGolden, err)
	}
	if string(esperado) != obtenido {
		t.Fatalf("el reporte no coincide con %s (regenerar con -actualizar):\n--- esperado\n%s--- obtenido\n%s", rutaGolden, esperado, obtenido)
	}
}
