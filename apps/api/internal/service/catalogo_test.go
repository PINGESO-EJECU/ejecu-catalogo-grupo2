package service_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/service"
	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/service/productosprueba"
	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/sesion"
)

const (
	idPerifericos = "6b7c8d9e-0f1a-4b2c-9d3e-4f5a6b7c8d9e"
	idAccesorios  = "1e2f3a4b-5c6d-4e7f-8a9b-0c1d2e3f4a5b"

	idTeclado  = "3f2c9a1e-7b4d-4c8e-9a6f-1d2e3b4c5a60"
	idMouse    = "8a1d4e7b-2c3f-4a5b-8c9d-0e1f2a3b4c5d"
	idHub      = "c5e8f1a2-9b3c-4d6e-a7f8-2b3c4d5e6f70"
	idNoExiste = "00000000-0000-4000-8000-000000000000"
)

// stockFijo simula el Servicio de Stock. Un id ausente del mapa responde
// "no encontrado" y no aparece en el listado; si err no es nil, todas las llamadas
// fallan con ese error.
type stockFijo struct {
	stock    map[string]int64
	err      error
	llamadas atomic.Int32 // llamadas a StockDe
	listados atomic.Int32 // llamadas a Existencias
}

func (s *stockFijo) Existencias(_ context.Context, ids []string) (map[string]service.Existencia, error) {
	s.listados.Add(1)
	if s.err != nil {
		return nil, s.err
	}
	resultado := map[string]service.Existencia{}
	for _, id := range ids {
		if n, ok := s.stock[id]; ok {
			resultado[id] = service.Existencia{Stock: n, ActualizadoEn: time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)}
		}
	}
	return resultado, nil
}

func (s *stockFijo) StockDe(_ context.Context, id string) (service.Existencia, error) {
	s.llamadas.Add(1)
	if s.err != nil {
		return service.Existencia{}, s.err
	}
	n, ok := s.stock[id]
	if !ok {
		return service.Existencia{}, service.ErrProductoNoEncontrado
	}
	return service.Existencia{Stock: n, ActualizadoEn: time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)}, nil
}

// publicacionesFalsas simula la tabla items_catalogo en memoria.
type publicacionesFalsas struct {
	mu        sync.Mutex
	visibles  map[string]bool
	versiones map[string]int32
	err       error
}

// publicados devuelve publicaciones con los ids dados publicados y visibles.
func publicados(ids ...string) *publicacionesFalsas {
	p := sinPublicar()
	for _, id := range ids {
		p.visibles[id] = true
	}
	return p
}

// auditoriaFalsa guarda en memoria lo que se audita.
type auditoriaFalsa struct {
	mu        sync.Mutex
	registros []string
	err       error
}

func (a *auditoriaFalsa) Registrar(_ context.Context, actor, accion string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.err != nil {
		return a.err
	}
	a.registros = append(a.registros, actor+" | "+accion)
	return nil
}

func sinPublicar() *publicacionesFalsas {
	return &publicacionesFalsas{visibles: map[string]bool{}}
}

func (p *publicacionesFalsas) Publicar(_ context.Context, id string, visible bool) (service.Publicacion, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.err != nil {
		return service.Publicacion{}, p.err
	}
	if _, ok := p.visibles[id]; ok {
		return service.Publicacion{}, service.ErrProductoYaEnCatalogo
	}
	p.visibles[id] = visible
	p.fijarVersion(id, 1)
	return service.Publicacion{ProductoID: id, Visible: visible, Version: 1}, nil
}

func (p *publicacionesFalsas) Visibles(context.Context) ([]service.Publicacion, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.err != nil {
		return nil, p.err
	}
	var pubs []service.Publicacion
	for id, visible := range p.visibles {
		if visible {
			pubs = append(pubs, service.Publicacion{ProductoID: id, Visible: true, Version: p.versionDe(id)})
		}
	}
	return pubs, nil
}

func (p *publicacionesFalsas) Todas(_ context.Context) ([]service.Publicacion, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.err != nil {
		return nil, p.err
	}
	resultado := make([]service.Publicacion, 0, len(p.visibles))
	for id, visible := range p.visibles {
		v := p.versiones[id]
		if v == 0 {
			v = 1
		}
		resultado = append(resultado, service.Publicacion{
			ProductoID: id,
			Visible:    visible,
			Version:    v,
		})
	}
	return resultado, nil
}

func (p *publicacionesFalsas) EstaVisible(_ context.Context, id string) (service.Publicacion, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	visible := p.visibles[id]
	return service.Publicacion{ProductoID: id, Visible: visible, Version: p.versionDe(id)}, visible, p.err
}

func (p *publicacionesFalsas) CambiarVisibilidad(_ context.Context, id string, visible bool, version *int32) (service.Publicacion, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.err != nil {
		return service.Publicacion{}, p.err
	}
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
func (p *publicacionesFalsas) versionDe(id string) int32 {
	if v, ok := p.versiones[id]; ok {
		return v
	}
	return 1
}

func (p *publicacionesFalsas) fijarVersion(id string, version int32) {
	if p.versiones == nil {
		p.versiones = map[string]int32{}
	}
	p.versiones[id] = version
}

func (p *publicacionesFalsas) Eliminar(_ context.Context, id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.err != nil {
		return p.err
	}
	if _, ok := p.visibles[id]; !ok {
		return service.ErrProductoNoEncontrado
	}
	delete(p.visibles, id)
	return nil
}

func stockCompleto() *stockFijo {
	return &stockFijo{stock: map[string]int64{idTeclado: 15, idMouse: 32, idHub: 8}}
}

func TestConsultarDevuelveSoloVendibles(t *testing.T) {
	stock := stockCompleto()
	stock.stock[idMouse] = 0
	catalogo := service.NuevoCatalogo(productosprueba.Fuente{}, stock, publicados(idTeclado, idMouse, idHub), &auditoriaFalsa{})

	r, err := catalogo.Consultar(context.Background(), service.Filtro{}, service.Pagina{})
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if r.Total != 2 || len(r.Items) != 2 {
		t.Fatalf("se esperaban 2 vendibles, total=%d items=%d", r.Total, len(r.Items))
	}
	for _, item := range r.Items {
		if item.ID == idMouse {
			t.Fatal("un producto con stock 0 no debe aparecer en el catálogo")
		}
		if !item.Disponible || item.Stock <= 0 {
			t.Fatalf("%s aparece sin stock", item.SKU)
		}
	}
}

func TestConsultarYObtenerPropaganImagen(t *testing.T) {
	const urlImagen = "http://localhost:5131/api/productos/3f2c9a1e-7b4d-4c8e-9a6f-1d2e3b4c5a60/imagen?v=abc123"
	catalogo := service.NuevoCatalogo(productosprueba.Fuente{}, stockCompleto(), publicados(idTeclado, idMouse, idHub), &auditoriaFalsa{})

	r, err := catalogo.Consultar(context.Background(), service.Filtro{}, service.Pagina{})
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	for _, item := range r.Items {
		switch item.ID {
		case idTeclado:
			if item.ImagenURL == nil || *item.ImagenURL != urlImagen || item.ImagenAlt == nil || *item.ImagenAlt != "Teclado Mecánico RGB" {
				t.Fatalf("imagen del teclado en listado: %+v", item)
			}
		case idMouse:
			if item.ImagenURL != nil || item.ImagenAlt != nil {
				t.Fatalf("un producto sin imagen debe quedar null: %+v", item)
			}
		}
	}

	detalle, err := catalogo.Obtener(context.Background(), idTeclado)
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if detalle.ImagenURL == nil || *detalle.ImagenURL != urlImagen || detalle.ImagenAlt == nil || *detalle.ImagenAlt != "Teclado Mecánico RGB" {
		t.Fatalf("imagen del teclado en detalle: %+v", detalle)
	}

	mouse, err := catalogo.Obtener(context.Background(), idMouse)
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if mouse.ImagenURL != nil || mouse.ImagenAlt != nil {
		t.Fatalf("detalle sin imagen debe quedar null: %+v", mouse)
	}
}

func TestConsultarOmiteProductosQueStockNoConoce(t *testing.T) {
	stock := stockCompleto()
	delete(stock.stock, idHub)
	catalogo := service.NuevoCatalogo(productosprueba.Fuente{}, stock, publicados(idTeclado, idMouse, idHub), &auditoriaFalsa{})

	r, err := catalogo.Consultar(context.Background(), service.Filtro{}, service.Pagina{})
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if r.Total != 2 {
		t.Fatalf("se esperaban 2 productos, obtenido %d", r.Total)
	}
}

func TestConsultarFiltraPorCategoriaID(t *testing.T) {
	catalogo := service.NuevoCatalogo(productosprueba.Fuente{}, stockCompleto(), publicados(idTeclado, idMouse, idHub), &auditoriaFalsa{})

	r, err := catalogo.Consultar(context.Background(), service.Filtro{CategoriaID: idAccesorios}, service.Pagina{})
	if err != nil || r.Total != 1 || r.Items[0].ID != idHub {
		t.Fatalf("filtro Accesorios: %+v err=%v", r, err)
	}
	vacio, err := catalogo.Consultar(context.Background(), service.Filtro{CategoriaID: idNoExiste}, service.Pagina{})
	if err != nil || vacio.Items == nil || len(vacio.Items) != 0 {
		t.Fatalf("una categoría sin productos debe devolver una lista vacía: %+v err=%v", vacio, err)
	}
}

func TestConsultarFiltraPorNombreDeCategoriaYDevuelveListaVacia(t *testing.T) {
	catalogo := service.NuevoCatalogo(productosprueba.Fuente{}, stockCompleto(), publicados(idTeclado, idMouse, idHub), &auditoriaFalsa{})

	r, err := catalogo.Consultar(context.Background(), service.Filtro{Categoria: "Periféricos"}, service.Pagina{})
	if err != nil || r.Total != 2 {
		t.Fatalf("filtro Periféricos: total=%d err=%v", r.Total, err)
	}
	vacio, err := catalogo.Consultar(context.Background(), service.Filtro{Categoria: "Inexistente"}, service.Pagina{})
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if vacio.Items == nil || len(vacio.Items) != 0 {
		t.Fatal("un filtro sin resultados debe devolver una lista vacía, no nil")
	}
}

func TestConsultarPagina(t *testing.T) {
	catalogo := service.NuevoCatalogo(productosprueba.Fuente{}, stockCompleto(), publicados(idTeclado, idMouse, idHub), &auditoriaFalsa{})
	casos := []struct {
		pagina service.Pagina
		largo  int
	}{
		{service.Pagina{Numero: 1, Tamano: 2}, 2},
		{service.Pagina{Numero: 2, Tamano: 2}, 1},
		{service.Pagina{Numero: 3, Tamano: 2}, 0},
	}
	for _, caso := range casos {
		r, err := catalogo.Consultar(context.Background(), service.Filtro{}, caso.pagina)
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		if r.Total != 3 || len(r.Items) != caso.largo {
			t.Fatalf("página %+v: total=%d items=%d, se esperaba total=3 items=%d", caso.pagina, r.Total, len(r.Items), caso.largo)
		}
	}
}

func TestConsultarPropagaStockNoDisponible(t *testing.T) {
	falla := fmt.Errorf("%w: timeout", service.ErrDependenciaNoDisponible)
	catalogo := service.NuevoCatalogo(productosprueba.Fuente{}, &stockFijo{err: falla}, publicados(idTeclado, idMouse, idHub), &auditoriaFalsa{})

	_, err := catalogo.Consultar(context.Background(), service.Filtro{}, service.Pagina{})
	if !errors.Is(err, service.ErrDependenciaNoDisponible) {
		t.Fatalf("se esperaba ErrDependenciaNoDisponible, obtenido %v", err)
	}
}

func TestConsultarPropagaSinPermiso(t *testing.T) {
	catalogo := service.NuevoCatalogo(productosprueba.Fuente{}, &stockFijo{err: service.ErrSinPermiso}, publicados(idTeclado, idMouse, idHub), &auditoriaFalsa{})

	_, err := catalogo.Consultar(context.Background(), service.Filtro{}, service.Pagina{})
	if !errors.Is(err, service.ErrSinPermiso) {
		t.Fatalf("se esperaba ErrSinPermiso, obtenido %v", err)
	}
}

type muchosProductos struct{ productosprueba.Fuente }

func idsMuchos() []string {
	ids := make([]string, 40)
	for i := range ids {
		ids[i] = fmt.Sprintf("id-%02d", i)
	}
	return ids
}

func (muchosProductos) ListarProductos(context.Context, service.FiltroProductos) ([]service.ProductoBase, error) {
	productos := make([]service.ProductoBase, 0, 40)
	for _, id := range idsMuchos() {
		productos = append(productos, service.ProductoBase{ID: id, PermiteVenta: true})
	}
	return productos, nil
}

// productosSinFiltrar ignora los filtros, como un Servicio de Productos que no
// los respetara, y guarda el último filtro recibido.
type productosSinFiltrar struct {
	productosprueba.Fuente
	filtro service.FiltroProductos
}

func (p *productosSinFiltrar) ListarProductos(_ context.Context, filtro service.FiltroProductos) ([]service.ProductoBase, error) {
	p.filtro = filtro
	return []service.ProductoBase{
		{ID: idTeclado, PermiteVenta: true},
		{ID: idMouse, PermiteVenta: false},
	}, nil
}

func TestConsultarPideSoloVendiblesYLosVuelveARevisar(t *testing.T) {
	productos := &productosSinFiltrar{}
	catalogo := service.NuevoCatalogo(productos, stockCompleto(), publicados(idTeclado, idMouse, idHub), &auditoriaFalsa{})

	r, err := catalogo.Consultar(context.Background(), service.Filtro{CategoriaID: idPerifericos}, service.Pagina{})
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if productos.filtro != (service.FiltroProductos{CategoriaID: idPerifericos, SoloVendibles: true}) {
		t.Fatalf("filtro enviado a Productos: %+v", productos.filtro)
	}
	if r.Total != 1 || r.Items[0].ID != idTeclado {
		t.Fatalf("un producto con permite_venta = false llegó al catálogo: %+v", r.Items)
	}
}

func TestConsultarPideElStockEnUnaSolaConsulta(t *testing.T) {
	stock := &stockFijo{stock: map[string]int64{}}
	for _, id := range idsMuchos() {
		stock.stock[id] = 1
	}
	delete(stock.stock, "id-07") // Stock no lo lista: queda con stock 0
	catalogo := service.NuevoCatalogo(muchosProductos{}, stock, publicados(idsMuchos()...), &auditoriaFalsa{})

	r, err := catalogo.Consultar(context.Background(), service.Filtro{}, service.Pagina{})
	if err != nil || r.Total != 39 {
		t.Fatalf("total=%d err=%v", r.Total, err)
	}
	if stock.listados.Load() != 1 || stock.llamadas.Load() != 0 {
		t.Fatalf("se esperaba 1 listado y 0 consultas por producto, hubo %d y %d", stock.listados.Load(), stock.llamadas.Load())
	}
}

func TestConsultarSinCandidatosNoLlamaAStock(t *testing.T) {
	stock := stockCompleto()
	catalogo := service.NuevoCatalogo(productosprueba.Fuente{}, stock, sinPublicar(), &auditoriaFalsa{})

	if r, err := catalogo.Consultar(context.Background(), service.Filtro{}, service.Pagina{}); err != nil || r.Total != 0 {
		t.Fatalf("total=%d err=%v", r.Total, err)
	}
	if stock.listados.Load() != 0 {
		t.Fatalf("sin productos publicados no hay que llamar a Stock: %d listados", stock.listados.Load())
	}
}

func TestObtener(t *testing.T) {
	stock := stockCompleto()
	stock.stock[idMouse] = 0
	catalogo := service.NuevoCatalogo(productosprueba.Fuente{}, stock, publicados(idTeclado, idMouse, idHub), &auditoriaFalsa{})
	ctx := context.Background()

	item, err := catalogo.Obtener(ctx, idTeclado)
	if err != nil || item.ID != idTeclado || item.Stock != 15 {
		t.Fatalf("detalle del teclado: %+v, err=%v", item, err)
	}
	if item.Moneda != "CLP" || len(item.CategoriaIDs) != 1 || item.CategoriaIDs[0] != idPerifericos {
		t.Fatalf("moneda o categorías del teclado: %+v", item)
	}
	for _, id := range []string{idMouse, idNoExiste} {
		if _, err := catalogo.Obtener(ctx, id); !errors.Is(err, service.ErrProductoNoEncontrado) {
			t.Fatalf("%s: se esperaba ErrProductoNoEncontrado, obtenido %v", id, err)
		}
	}
}

func TestObtenerPropagaStockNoDisponible(t *testing.T) {
	falla := fmt.Errorf("%w: conexión rechazada", service.ErrDependenciaNoDisponible)
	catalogo := service.NuevoCatalogo(productosprueba.Fuente{}, &stockFijo{err: falla}, publicados(idTeclado, idMouse, idHub), &auditoriaFalsa{})

	if _, err := catalogo.Obtener(context.Background(), idTeclado); !errors.Is(err, service.ErrDependenciaNoDisponible) {
		t.Fatalf("se esperaba ErrDependenciaNoDisponible, obtenido %v", err)
	}
}

func TestCategorias(t *testing.T) {
	catalogo := service.NuevoCatalogo(productosprueba.Fuente{}, stockCompleto(), publicados(idTeclado, idMouse, idHub), &auditoriaFalsa{})

	categorias, err := catalogo.Categorias(context.Background())
	if err != nil || len(categorias) != 2 {
		t.Fatalf("categorías=%d err=%v", len(categorias), err)
	}
}

type productoNoVendible struct{ productosprueba.Fuente }

func (productoNoVendible) ObtenerProducto(_ context.Context, id string) (service.ProductoBase, error) {
	return service.ProductoBase{ID: id, PermiteVenta: false}, nil
}

func TestAgregarProducto(t *testing.T) {
	ctx := context.Background()
	catalogo := service.NuevoCatalogo(productosprueba.Fuente{}, stockCompleto(), sinPublicar(), &auditoriaFalsa{})

	t.Run("agrega un producto válido con los datos de Productos y Stock", func(t *testing.T) {
		item, err := catalogo.AgregarProducto(ctx, service.EntradaAgregarProducto{ProductoID: idTeclado, Visible: true})
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		if item.ID != idTeclado || item.Precio != 49990 || len(item.CategoriaIDs) != 1 || item.CategoriaIDs[0] != idPerifericos || item.Stock != 15 || !item.Disponible {
			t.Fatalf("ítem agregado inesperado: %+v", item)
		}
	})

	t.Run("un producto sin stock se agrega pero queda no disponible", func(t *testing.T) {
		stock := stockCompleto()
		stock.stock[idMouse] = 0
		sinStock := service.NuevoCatalogo(productosprueba.Fuente{}, stock, sinPublicar(), &auditoriaFalsa{})
		item, err := sinStock.AgregarProducto(ctx, service.EntradaAgregarProducto{ProductoID: idMouse, Visible: true})
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		if item.Disponible || item.Stock != 0 {
			t.Fatalf("un producto sin stock debe quedar no disponible: %+v", item)
		}
	})

	t.Run("falla si el producto no existe o no permite venta", func(t *testing.T) {
		if _, err := catalogo.AgregarProducto(ctx, service.EntradaAgregarProducto{ProductoID: idNoExiste}); !errors.Is(err, service.ErrProductoNoEncontrado) {
			t.Fatalf("se esperaba ErrProductoNoEncontrado, obtenido %v", err)
		}

		catNoVendible := service.NuevoCatalogo(productoNoVendible{}, stockCompleto(), sinPublicar(), &auditoriaFalsa{})
		if _, err := catNoVendible.AgregarProducto(ctx, service.EntradaAgregarProducto{ProductoID: idMouse}); !errors.Is(err, service.ErrProductoNoEncontrado) {
			t.Fatalf("se esperaba ErrProductoNoEncontrado para producto no vendible, obtenido %v", err)
		}
	})

	t.Run("propaga error si Stock falla", func(t *testing.T) {
		catError := service.NuevoCatalogo(productosprueba.Fuente{}, &stockFijo{err: service.ErrDependenciaNoDisponible}, sinPublicar(), &auditoriaFalsa{})
		if _, err := catError.AgregarProducto(ctx, service.EntradaAgregarProducto{ProductoID: idTeclado}); !errors.Is(err, service.ErrDependenciaNoDisponible) {
			t.Fatalf("se esperaba ErrDependenciaNoDisponible, obtenido %v", err)
		}
	})
}

func TestAgregarProductoGuardaLaPublicacion(t *testing.T) {
	ctx := context.Background()
	publicaciones := sinPublicar()
	catalogo := service.NuevoCatalogo(productosprueba.Fuente{}, stockCompleto(), publicaciones, &auditoriaFalsa{})

	if _, err := catalogo.AgregarProducto(ctx, service.EntradaAgregarProducto{ProductoID: idTeclado, Visible: true}); err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if _, err := catalogo.AgregarProducto(ctx, service.EntradaAgregarProducto{ProductoID: idTeclado, Visible: true}); !errors.Is(err, service.ErrProductoYaEnCatalogo) {
		t.Fatalf("se esperaba ErrProductoYaEnCatalogo al repetir, obtenido %v", err)
	}
	if _, err := catalogo.AgregarProducto(ctx, service.EntradaAgregarProducto{ProductoID: idHub, Visible: false}); err != nil {
		t.Fatalf("error inesperado: %v", err)
	}

	r, err := catalogo.Consultar(ctx, service.Filtro{}, service.Pagina{})
	if err != nil || r.Total != 1 || r.Items[0].ID != idTeclado {
		t.Fatalf("solo el teclado está publicado y visible: %+v, err=%v", r.Items, err)
	}
	if _, err := catalogo.Obtener(ctx, idHub); !errors.Is(err, service.ErrProductoNoEncontrado) {
		t.Fatalf("un producto oculto no tiene detalle: %v", err)
	}
	if _, err := catalogo.Obtener(ctx, idMouse); !errors.Is(err, service.ErrProductoNoEncontrado) {
		t.Fatalf("un producto sin publicar no tiene detalle: %v", err)
	}
}

func TestPublicacionesNoDisponibles(t *testing.T) {
	ctx := context.Background()
	falla := errors.New("PostgreSQL no responde")
	publicaciones := publicados(idTeclado)
	publicaciones.err = falla
	catalogo := service.NuevoCatalogo(productosprueba.Fuente{}, stockCompleto(), publicaciones, &auditoriaFalsa{})

	if _, err := catalogo.Consultar(ctx, service.Filtro{}, service.Pagina{}); !errors.Is(err, falla) {
		t.Fatalf("Consultar: se esperaba el error de la base, obtenido %v", err)
	}
	if _, err := catalogo.Obtener(ctx, idTeclado); !errors.Is(err, falla) {
		t.Fatalf("Obtener: se esperaba el error de la base, obtenido %v", err)
	}
	if _, err := catalogo.AgregarProducto(ctx, service.EntradaAgregarProducto{ProductoID: idMouse}); !errors.Is(err, falla) {
		t.Fatalf("AgregarProducto: se esperaba el error de la base, obtenido %v", err)
	}
}

func TestAgregarProductoAudita(t *testing.T) {
	ctx := context.Background()
	auditoria := &auditoriaFalsa{}
	catalogo := service.NuevoCatalogo(productosprueba.Fuente{}, stockCompleto(), sinPublicar(), auditoria)

	if _, err := catalogo.AgregarProducto(ctx, service.EntradaAgregarProducto{ProductoID: idTeclado, Visible: true}); err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	conSujeto := sesion.Con(ctx, sesion.Credenciales{Sujeto: "usuario-1"})
	if _, err := catalogo.AgregarProducto(conSujeto, service.EntradaAgregarProducto{ProductoID: idHub, Visible: false}); err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	// Un rechazo (ya publicado o producto inexistente) no se audita.
	_, _ = catalogo.AgregarProducto(ctx, service.EntradaAgregarProducto{ProductoID: idTeclado, Visible: true})
	_, _ = catalogo.AgregarProducto(ctx, service.EntradaAgregarProducto{ProductoID: idNoExiste, Visible: true})

	esperados := []string{
		"anonimo | catalogo.publicar producto_id=" + idTeclado + " visible=true",
		"usuario-1 | catalogo.publicar producto_id=" + idHub + " visible=false",
	}
	if fmt.Sprint(auditoria.registros) != fmt.Sprint(esperados) {
		t.Fatalf("auditoría registrada:\n%v\nse esperaba:\n%v", auditoria.registros, esperados)
	}
}

func TestAgregarProductoNoFallaSiLaAuditoriaFalla(t *testing.T) {
	auditoria := &auditoriaFalsa{err: errors.New("PostgreSQL no responde")}
	catalogo := service.NuevoCatalogo(productosprueba.Fuente{}, stockCompleto(), sinPublicar(), auditoria)

	item, err := catalogo.AgregarProducto(context.Background(), service.EntradaAgregarProducto{ProductoID: idTeclado, Visible: true})
	if err != nil || item.ID != idTeclado {
		t.Fatalf("la publicación no debe fallar por la auditoría: %+v, err=%v", item, err)
	}
}

func TestCambiarVisibilidadYEliminar(t *testing.T) {
	ctx := context.Background()
	publicaciones := publicados(idTeclado, idMouse)
	auditoria := &auditoriaFalsa{}
	catalogo := service.NuevoCatalogo(productosprueba.Fuente{}, stockCompleto(), publicaciones, auditoria)

	item, err := catalogo.CambiarVisibilidad(ctx, idTeclado, false, nil)
	if err != nil || item.ID != idTeclado || item.Disponible {
		t.Fatalf("cambiar visibilidad a false: %+v, err=%v", item, err)
	}
	if _, err := catalogo.Obtener(ctx, idTeclado); !errors.Is(err, service.ErrProductoNoEncontrado) {
		t.Fatalf("producto oculto no debe verse en Obtener: %v", err)
	}

	if err := catalogo.EliminarProducto(ctx, idMouse); err != nil {
		t.Fatalf("error al eliminar mouse: %v", err)
	}
	if err := catalogo.EliminarProducto(ctx, idMouse); !errors.Is(err, service.ErrProductoNoEncontrado) {
		t.Fatalf("eliminar dos veces debe devolver ErrProductoNoEncontrado, obtenido %v", err)
	}
	if _, err := catalogo.CambiarVisibilidad(ctx, idNoExiste, true, nil); !errors.Is(err, service.ErrProductoNoEncontrado) {
		t.Fatalf("cambiar visibilidad de inexistente debe devolver ErrProductoNoEncontrado, obtenido %v", err)
	}

	esperados := []string{
		"anonimo | catalogo.visibilidad producto_id=" + idTeclado + " visible=false version=2",
		"anonimo | catalogo.eliminar producto_id=" + idMouse,
	}
	if fmt.Sprint(auditoria.registros) != fmt.Sprint(esperados) {
		t.Fatalf("auditoría registrada:\n%v\nse esperaba:\n%v", auditoria.registros, esperados)
	}
}

// Modo de falla 19: un cambio hecho con una versión vieja se rechaza y no se audita.
func TestCambiarVisibilidadConVersion(t *testing.T) {
	ctx := context.Background()
	auditoria := &auditoriaFalsa{}
	catalogo := service.NuevoCatalogo(productosprueba.Fuente{}, stockCompleto(), publicados(idTeclado), auditoria)

	leido, err := catalogo.Obtener(ctx, idTeclado)
	if err != nil || leido.Version != 1 {
		t.Fatalf("detalle: %+v, err=%v", leido, err)
	}
	v := leido.Version
	item, err := catalogo.CambiarVisibilidad(ctx, idTeclado, false, &v)
	if err != nil || item.Version != 2 || item.Disponible {
		t.Fatalf("el cambio con la versión leída debe aplicarse: %+v, err=%v", item, err)
	}
	if _, err := catalogo.CambiarVisibilidad(ctx, idTeclado, true, &v); !errors.Is(err, service.ErrVersionDesactualizada) {
		t.Fatalf("una versión vieja debe rechazarse: %v", err)
	}
	if len(auditoria.registros) != 1 {
		t.Fatalf("el rechazo no se audita: %v", auditoria.registros)
	}
}

type productosConError struct {
	productosprueba.Fuente
	err error
}

func (p productosConError) ListarProductos(context.Context, service.FiltroProductos) ([]service.ProductoBase, error) {
	return nil, p.err
}

func TestConsultarIncluyeOcultos(t *testing.T) {
	ctx := context.Background()
	publicaciones := publicados(idTeclado, idMouse)
	if _, err := publicaciones.CambiarVisibilidad(ctx, idMouse, false, nil); err != nil {
		t.Fatalf("error preparando oculto: %v", err)
	}
	stock := stockCompleto()
	stock.stock[idMouse] = 0
	catalogo := service.NuevoCatalogo(productosprueba.Fuente{}, stock, publicaciones, &auditoriaFalsa{})

	r, err := catalogo.Consultar(ctx, service.Filtro{IncluirOcultos: true}, service.Pagina{})
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if r.Total != 2 || len(r.Items) != 2 {
		t.Fatalf("se esperaban 2 productos (visible y oculto), total=%d items=%d", r.Total, len(r.Items))
	}
	var encontroOculto bool
	for _, item := range r.Items {
		if item.ID == idMouse && !item.Visible && !item.Disponible {
			encontroOculto = true
		}
	}
	if !encontroOculto {
		t.Fatalf("el producto oculto debe aparecer con visible=false y disponible=false: %+v", r.Items)
	}
}

func TestListarDisponibles(t *testing.T) {
	ctx := context.Background()

	t.Run("devuelve solo los productos vendibles no publicados", func(t *testing.T) {
		publicaciones := publicados(idTeclado, idMouse)
		if _, err := publicaciones.CambiarVisibilidad(ctx, idMouse, false, nil); err != nil {
			t.Fatalf("error preparando oculto: %v", err)
		}
		catalogo := service.NuevoCatalogo(productosprueba.Fuente{}, stockCompleto(), publicaciones, &auditoriaFalsa{})

		disponibles, err := catalogo.ListarDisponibles(ctx)
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		if len(disponibles) != 1 || disponibles[0].ID != idHub {
			t.Fatalf("se esperaba solo el hub disponible, obtenido: %+v", disponibles)
		}
	})

	t.Run("omite productos con permite_venta en false", func(t *testing.T) {
		catalogo := service.NuevoCatalogo(&productosSinFiltrar{}, stockCompleto(), sinPublicar(), &auditoriaFalsa{})

		disponibles, err := catalogo.ListarDisponibles(ctx)
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		if len(disponibles) != 1 || disponibles[0].ID != idTeclado {
			t.Fatalf("solo debe devolver productos vendibles, obtenido: %+v", disponibles)
		}
	})

	t.Run("propaga error de publicaciones y de productos", func(t *testing.T) {
		falla := errors.New("falla de dependencia")
		pubsError := sinPublicar()
		pubsError.err = falla
		catPubs := service.NuevoCatalogo(productosprueba.Fuente{}, stockCompleto(), pubsError, &auditoriaFalsa{})
		if _, err := catPubs.ListarDisponibles(ctx); !errors.Is(err, falla) {
			t.Fatalf("se esperaba error de publicaciones, obtenido: %v", err)
		}

		catProd := service.NuevoCatalogo(productosConError{err: service.ErrDependenciaNoDisponible}, stockCompleto(), sinPublicar(), &auditoriaFalsa{})
		if _, err := catProd.ListarDisponibles(ctx); !errors.Is(err, service.ErrDependenciaNoDisponible) {
			t.Fatalf("se esperaba ErrDependenciaNoDisponible, obtenido: %v", err)
		}
	})
}
