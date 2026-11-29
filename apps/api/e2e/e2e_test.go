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
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/service"
	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/store"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

var actualizar = flag.Bool("actualizar", false, "reescribe testdata/base.golden.md con el reporte obtenido")

const (
	rutaGolden = "testdata/base.golden.md"
	apiURL     = "http://localhost:8080"

	idPerifericos = "6b7c8d9e-0f1a-4b2c-9d3e-4f5a6b7c8d9e"
	idAccesorios  = "1e2f3a4b-5c6d-4e7f-8a9b-0c1d2e3f4a5b"
	idTeclado     = "3f2c9a1e-7b4d-4c8e-9a6f-1d2e3b4c5a60"
	idMouse       = "8a1d4e7b-2c3f-4a5b-8c9d-0e1f2a3b4c5d"
	idHub         = "c5e8f1a2-9b3c-4d6e-a7f8-2b3c4d5e6f70"
	// idMonitor está en el catálogo y tiene stock, pero no se puede vender.
	idMonitor = "9d8c7b6a-5f4e-4d3c-8b2a-1f0e9d8c7b6a"
	// idInexistente es un UUID válido que no está en el catálogo.
	idInexistente = "00000000-0000-4000-8000-000000000000"
	// idMalFormado tiene el formato antiguo: el contrato lo rechaza antes del service.
	idMalFormado = "prod-101"
	// insercionesConcurrentes intentan guardar el mismo SKU a la vez.
	insercionesConcurrentes = 8
)

var categoriasSemilla = []service.Categoria{
	{ID: idPerifericos, Nombre: "Periféricos"},
	{ID: idAccesorios, Nombre: "Accesorios"},
}

var itemsSemilla = []store.NuevoItem{
	{ID: idTeclado, SKU: "ELEC-001", Nombre: "Teclado Mecánico RGB", Descripcion: "Teclado retroiluminado con switches táctiles y conexión USB-C", CategoriaID: idPerifericos, Precio: 49990, PermiteVenta: true},
	{ID: idMouse, SKU: "ELEC-002", Nombre: "Mouse Inalámbrico Ergonómico", Descripcion: "Sensor óptico de alta precisión con conectividad Bluetooth", CategoriaID: idPerifericos, Precio: 29990, PermiteVenta: true},
	{ID: idHub, SKU: "ACC-001", Nombre: "Hub USB-C 7 en 1", Descripcion: "Adaptador multipuerto con HDMI 4K y puertos USB 3.0", CategoriaID: idAccesorios, Precio: 21990, PermiteVenta: true},
	{ID: idMonitor, SKU: "ELEC-003", Nombre: "Monitor 27 pulgadas", Descripcion: "Panel IPS QHD, descontinuado", CategoriaID: idPerifericos, Precio: 189990, PermiteVenta: false},
}

// stockFalso responde GET /api/stock/productos/{id} como el Servicio de Stock
// (contracts/externos/stock.yaml) y guarda las credenciales que recibe.
type stockFalso struct {
	mu        sync.Mutex
	recibidas []credenciales
}

type credenciales struct{ autorizacion, requestID string }

var rutaStock = regexp.MustCompile(`^/api/stock/productos/([0-9a-f-]{36})$`)

var existencias = map[string]int{idTeclado: 15, idMouse: 32, idHub: 8, idMonitor: 5}

func (s *stockFalso) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.recibidas = append(s.recibidas, credenciales{r.Header.Get("Authorization"), r.Header.Get("X-Request-Id")})
	s.mu.Unlock()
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
	_ = json.NewEncoder(w).Encode(map[string]any{
		"producto_id":    m[1],
		"stock_actual":   stock,
		"actualizado_en": "2026-11-22T12:00:00Z",
	})
}

func (s *stockFalso) reiniciar() {
	s.mu.Lock()
	s.recibidas = nil
	s.mu.Unlock()
}

func (s *stockFalso) copia() []credenciales {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]credenciales(nil), s.recibidas...)
}

// reporte junta las líneas deterministas que se comparan con el golden.
type reporte struct{ lineas []string }

func (r *reporte) agregar(formato string, args ...any) {
	r.lineas = append(r.lineas, fmt.Sprintf(formato, args...))
}

func TestCatalogo(t *testing.T) {
	ctx := context.Background()
	binario := compilarAPI(t)
	servidor := servidorPostgres(t)
	var rep reporte

	db := nuevaBase(t, servidor)
	migrar(t, db, &rep)
	pool, err := pgxpool.New(ctx, db)
	if err != nil {
		t.Fatalf("pool de PostgreSQL: %v", err)
	}
	t.Cleanup(pool.Close)
	revisarStore(t, store.Postgres{Pool: pool}, &rep)

	stock := &stockFalso{}
	servidorStock := httptest.NewServer(stock)
	t.Cleanup(servidorStock.Close)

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
	revisarCatalogo(t, stock, &rep)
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

	compararGolden(t, rep)
}

// migrar aplica las migraciones goose, las revierte todas y las vuelve a
// aplicar, para probar también las secciones Down.
func migrar(t *testing.T, db string, rep *reporte) {
	t.Helper()
	ctx := context.Background()
	conexion, err := sql.Open("pgx", db)
	if err != nil {
		t.Fatalf("abrir base para goose: %v", err)
	}
	defer conexion.Close()
	proveedor, err := goose.NewProvider(goose.DialectPostgres, conexion, os.DirFS("../db/migrations"))
	if err != nil {
		t.Fatalf("migraciones goose: %v", err)
	}
	if _, err := proveedor.Up(ctx); err != nil {
		t.Fatalf("goose up: %v", err)
	}
	if _, err := proveedor.DownTo(ctx, 0); err != nil {
		t.Fatalf("goose down: %v", err)
	}
	if _, err := proveedor.Up(ctx); err != nil {
		t.Fatalf("goose up después de down: %v", err)
	}
	rep.agregar("Migraciones goose: up, down a 0 y up de nuevo sin errores")
}

// revisarStore carga la semilla y prueba las restricciones de las tablas.
func revisarStore(t *testing.T, db store.Postgres, rep *reporte) {
	t.Helper()
	ctx := context.Background()
	for _, c := range categoriasSemilla {
		if _, err := db.InsertarCategoria(ctx, c); err != nil {
			t.Fatalf("insertar categoría %s: %v", c.Nombre, err)
		}
	}
	for _, item := range itemsSemilla {
		guardado, err := db.InsertarItem(ctx, item)
		if err != nil {
			t.Fatalf("insertar %s: %v", item.SKU, err)
		}
		esperar(t, guardado.ID == item.ID && guardado.Precio == item.Precio, "%s se guardó distinto: %+v", item.SKU, guardado)
	}
	rep.agregar("Store: %d categorías y %d ítems insertados", len(categoriasSemilla), len(itemsSemilla))

	// Varias inserciones simultáneas del mismo SKU: la restricción UNIQUE deja
	// pasar solo una, sin importar el orden en que lleguen.
	var (
		wg                    sync.WaitGroup
		mu                    sync.Mutex
		aceptadas, duplicadas int
		otrosErrores          []error
		partida               = make(chan struct{})
	)
	for i := range insercionesConcurrentes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-partida
			_, err := db.InsertarItem(ctx, store.NuevoItem{
				ID:          fmt.Sprintf("00000000-0000-4000-8000-%012d", i+1),
				SKU:         "CONC-001",
				Nombre:      "Ítem concurrente",
				CategoriaID: idAccesorios,
				Precio:      1000,
			})
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				aceptadas++
			case errors.Is(err, store.ErrDuplicado):
				duplicadas++
			default:
				otrosErrores = append(otrosErrores, err)
			}
		}()
	}
	close(partida)
	wg.Wait()
	esperar(t, len(otrosErrores) == 0, "errores inesperados: %v", otrosErrores)
	esperar(t, aceptadas == 1, "se aceptaron %d inserciones del mismo SKU", aceptadas)
	rep.agregar("Store: %d inserciones simultáneas del mismo SKU: %d aceptada, %d rechazadas por duplicado", insercionesConcurrentes, aceptadas, duplicadas)

	rechazos := []struct {
		caso     string
		item     store.NuevoItem
		esperado error
	}{
		{"precio 0", store.NuevoItem{ID: "00000000-0000-4000-8000-000000000101", SKU: "MAL-001", Nombre: "Sin precio", CategoriaID: idAccesorios}, store.ErrDatoInvalido},
		{"SKU vacío", store.NuevoItem{ID: "00000000-0000-4000-8000-000000000102", SKU: "  ", Nombre: "Sin SKU", CategoriaID: idAccesorios, Precio: 1000}, store.ErrDatoInvalido},
		{"categoría inexistente", store.NuevoItem{ID: "00000000-0000-4000-8000-000000000103", SKU: "MAL-003", Nombre: "Huérfano", CategoriaID: idInexistente, Precio: 1000}, store.ErrCategoriaInexistente},
		{"id repetido", store.NuevoItem{ID: idTeclado, SKU: "MAL-004", Nombre: "Copia", CategoriaID: idAccesorios, Precio: 1000}, store.ErrDuplicado},
		{"id no UUID", store.NuevoItem{ID: idMalFormado, SKU: "MAL-005", Nombre: "Id antiguo", CategoriaID: idAccesorios, Precio: 1000}, store.ErrDatoInvalido},
	}
	for _, r := range rechazos {
		_, err := db.InsertarItem(ctx, r.item)
		esperar(t, errors.Is(err, r.esperado), "%s: se esperaba %v, obtenido %v", r.caso, r.esperado, err)
		rep.agregar("Store: ítem con %s rechazado: %v", r.caso, r.esperado)
	}
	_, err := db.InsertarCategoria(ctx, service.Categoria{ID: "00000000-0000-4000-8000-000000000201", Nombre: "Periféricos"})
	esperar(t, errors.Is(err, store.ErrDuplicado), "categoría repetida: %v", err)
	rep.agregar("Store: categoría con nombre repetido rechazada: %v", store.ErrDuplicado)

	_, err = db.ObtenerProducto(ctx, idInexistente)
	esperar(t, errors.Is(err, service.ErrProductoNoEncontrado), "id inexistente: %v", err)
	rep.agregar("Store: id inexistente: %v", err)

	vendibles, err := db.ListarProductos(ctx, service.FiltroProductos{SoloVendibles: true})
	esperar(t, err == nil, "listar vendibles: %v", err)
	todos, err := db.ListarProductos(ctx, service.FiltroProductos{})
	esperar(t, err == nil, "listar todos: %v", err)
	rep.agregar("Store: catálogo con %d ítems, %d con permite_venta", len(todos), len(vendibles))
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
		esperar(t, item.ID != idMonitor, "%s no se puede vender y apareció en el catálogo", item.SKU)
		esperar(t, item.Moneda == "CLP" && item.Precio > 0, "%s tiene precio %d %s", item.SKU, item.Precio, item.Moneda)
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
	rep.agregar("/api/catalogo/{id} existente: %d", r.estado)

	// Modo de falla 5: un producto que no se puede vender no se muestra aunque tenga stock.
	for _, caso := range []struct{ nombre, id string }{{"no vendible", idMonitor}, {"inexistente", idInexistente}} {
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

	// Modo de falla 17: el JWT y el X-Request-Id llegan a Stock.
	stock.reiniciar()
	r = pedir(t, "/api/catalogo/"+idTeclado, map[string]string{"Cookie": "sesion=jwt-e2e", "X-Request-Id": "e2e-req-1"})
	esperar(t, r.estado == http.StatusOK, "detalle con sesión: %d", r.estado)
	esperar(t, r.encabezados.Get("X-Request-Id") == "e2e-req-1", "X-Request-Id devuelto %q", r.encabezados.Get("X-Request-Id"))
	recibidas := stock.copia()
	esperar(t, len(recibidas) == 1 && recibidas[0] == credenciales{"Bearer jwt-e2e", "e2e-req-1"}, "Stock recibió %+v", recibidas)
	rep.agregar("Reenvío a Stock: Bearer y X-Request-Id propagados")
}

var detalleInterno = regexp.MustCompile(`(?i)goroutine|\.go:\d|select |insert |pgx|sqlstate`)

// compilarAPI construye cmd/api con -cover. Si E2E_GOCOVERDIR está definida, el
// binario deja ahí su cobertura para SonarQube.
func compilarAPI(t *testing.T) string {
	t.Helper()
	nombre := "catalogo"
	if runtime.GOOS == "windows" {
		nombre += ".exe"
	}
	binario := filepath.Join(t.TempDir(), nombre)
	cmd := exec.Command("go", "build", "-cover", "-o", binario, "./cmd/api")
	cmd.Dir = ".."
	if salida, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compilar la API: %v\n%s", err, salida)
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
		"AUTH_JWKS_URL": "http://identidad.invalid/jwks",
		"FRONTEND_URL":  "http://localhost:5120",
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
	for _, n := range []string{"API_ENV", "API_PORT", "DATABASE_URL", "AUTH_JWKS_URL", "FRONTEND_URL", "STOCK_URL", "TZ"} {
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
	for n, v := range encabezados {
		req.Header.Set(n, v)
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
