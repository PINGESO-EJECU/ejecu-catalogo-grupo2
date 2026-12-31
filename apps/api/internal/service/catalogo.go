package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/sesion"
)

type Estado struct {
	Servicio string `json:"servicio"`
	Estado   string `json:"estado"`
}

func ConsultarEstado() Estado { return Estado{Servicio: "catalogo", Estado: "base preparada"} }

var (
	// ErrProductoNoEncontrado: el producto no existe, no se puede vender o no tiene stock.
	ErrProductoNoEncontrado = errors.New("producto no encontrado en el catálogo")
	// ErrDependenciaNoDisponible: Productos o Stock no respondió a tiempo o respondió con error.
	ErrDependenciaNoDisponible = errors.New("servicio dependiente no disponible")
	// ErrNoAutenticado: el servicio dependiente rechazó las credenciales (401).
	ErrNoAutenticado = errors.New("credenciales ausentes o inválidas")
	// ErrSinPermiso: el usuario no tiene el permiso que pide el servicio dependiente (403).
	ErrSinPermiso = errors.New("sin permiso para la operación")
	// ErrProductoYaEnCatalogo: el producto ya está publicado en el catálogo (409).
	ErrProductoYaEnCatalogo = errors.New("el producto ya está agregado en el catálogo")
	// ErrVersionDesactualizada: la publicación cambió desde que se leyó (409).
	ErrVersionDesactualizada = errors.New("la publicación cambió desde que se leyó")
)

// ItemCatalogo representa un producto listo para ser comercializado, combinando
// los datos base del producto con su disponibilidad en inventario.
type ItemCatalogo struct {
	ID            string    `json:"id" format:"uuid" example:"3f2c9a1e-7b4d-4c8e-9a6f-1d2e3b4c5a60" doc:"Identificador único del producto (UUID)"`
	SKU           string    `json:"sku" example:"ELEC-001" doc:"Código único de referencia"`
	Nombre        string    `json:"nombre" example:"Teclado Mecánico RGB" doc:"Nombre comercial"`
	Descripcion   string    `json:"descripcion" example:"Switches táctiles y retroiluminación" doc:"Detalle del producto"`
	ImagenURL     *string   `json:"imagen_url" nullable:"true" format:"uri" doc:"URL absoluta y versionada de la imagen principal del producto. Es null si el producto no tiene imagen." example:"http://localhost:5131/api/productos/3fa85f64-5717-4562-b3fc-2c963f66afa6/imagen?v=9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"`
	ImagenAlt     *string   `json:"imagen_alt" nullable:"true" maxLength:"200" doc:"Texto alternativo de la imagen principal. Es null si no hay imagen o no se definió." example:"Café molido 1 kg"`
	CategoriaIDs  []string  `json:"categoria_ids" nullable:"false" example:"[\"6b7c8d9e-0f1a-4b2c-9d3e-4f5a6b7c8d9e\"]" doc:"Identificadores UUID de las categorías a las que pertenece"`
	Categoria     string    `json:"categoria" example:"Periféricos" deprecated:"true" doc:"Obsoleto: usar categoria_ids. Nombre de la categoría; el Servicio de Productos no lo entrega"`
	Precio        int64     `json:"precio" example:"49990" doc:"Precio final de venta en pesos (CLP), IVA incluido"`
	Moneda        string    `json:"moneda" example:"CLP" doc:"Moneda en formato ISO 4217"`
	Stock         int       `json:"stock" example:"15" doc:"Unidades disponibles en inventario"`
	Disponible    bool      `json:"disponible" example:"true" doc:"Indica si tiene stock para compra inmediata"`
	ActualizadoEn time.Time `json:"actualizado_en" doc:"Última actualización de datos"`
	Version       int32     `json:"version" minimum:"1" example:"1" doc:"Versión de la publicación en el catálogo. Se envía en PATCH para rechazar cambios hechos sobre datos viejos"`
	Visible       bool      `json:"visible" example:"true" doc:"Indica si el producto está visible en el catálogo"`
}

// Categoria representa las categorías disponibles en el catálogo.
type Categoria struct {
	ID     string `json:"id" format:"uuid" example:"6b7c8d9e-0f1a-4b2c-9d3e-4f5a6b7c8d9e" doc:"Identificador de la categoría (UUID)"`
	Nombre string `json:"nombre" example:"Periféricos" doc:"Nombre visible"`
}

// ProductoBase son los datos que entrega el Servicio de Productos (grupo 3).
// Los montos van en pesos chilenos (CLP).
type ProductoBase struct {
	ID           string
	SKU          string
	Nombre       string
	Descripcion  string
	ImagenURL    *string
	ImagenAlt    *string
	CategoriaIDs []string
	// Categoria es el nombre de la primera categoría. Productos no lo entrega en el
	// producto: el cliente lo busca en GET /api/categorias. En el contrato del
	// catálogo está obsoleto.
	Categoria string
	// Precio es el precio_venta de Productos, en CLP con IVA incluido.
	Precio       int64
	PermiteVenta bool
}

// FiltroProductos son los filtros que acepta el listado del Servicio de Productos
// (GET /api/productos). Un campo vacío o en false no filtra.
type FiltroProductos struct {
	CategoriaID string
	// SoloVendibles pide solo los productos con permite_venta = true.
	SoloVendibles bool
}

// Filtro son los filtros de la consulta del catálogo.
type Filtro struct {
	// CategoriaID filtra por el UUID de una categoría.
	CategoriaID string
	// Categoria filtra por nombre. Obsoleto: Productos no entrega nombres de
	// categoría, así que este filtro se aplica solo en el catálogo.
	Categoria      string
	IncluirOcultos bool
}

// Existencia es el stock de un producto según el Servicio de Stock (grupo 8).
type Existencia struct {
	Stock         int64
	ActualizadoEn time.Time
}

// FuenteProductos entrega los productos y categorías. La implementa el cliente
// del Servicio de Productos (internal/clientes/productos).
type FuenteProductos interface {
	ListarProductos(ctx context.Context, filtro FiltroProductos) ([]ProductoBase, error)
	ObtenerProducto(ctx context.Context, id string) (ProductoBase, error)
	ListarCategorias(ctx context.Context) ([]Categoria, error)
}

// FuenteStock entrega el stock que lleva el Servicio de Stock (grupo 8). La
// implementa el cliente de internal/clientes/stock.
type FuenteStock interface {
	// StockDe devuelve el stock de un producto, o ErrProductoNoEncontrado si Stock
	// no lo conoce. Lo usan el detalle y el POST.
	StockDe(ctx context.Context, productoID string) (Existencia, error)
	// Existencias devuelve el stock de varios productos con el listado paginado de
	// Stock. Los ids que Stock no lista no vienen en el mapa.
	Existencias(ctx context.Context, ids []string) (map[string]Existencia, error)
}

// Publicaciones guarda qué productos publica el catálogo y si están visibles.
// Solo guarda el producto_id: los datos del producto son del Servicio de
// Productos y se piden a su API (dueño único del dato). La implementa
// store.Postgres.
type Publicaciones interface {
	// Publicar guarda la publicación con versión 1. Devuelve
	// ErrProductoYaEnCatalogo si el producto ya estaba publicado.
	Publicar(ctx context.Context, productoID string, visible bool) (Publicacion, error)
	// Visibles devuelve las publicaciones visibles, en orden de publicación.
	Visibles(ctx context.Context) ([]Publicacion, error)
	// EstaVisible devuelve la publicación y si está publicada y visible.
	EstaVisible(ctx context.Context, productoID string) (Publicacion, bool, error)
	// CambiarVisibilidad actualiza si el producto está visible y sube la versión.
	// Si version no es nil y no coincide con la guardada, devuelve
	// ErrVersionDesactualizada. Devuelve ErrProductoNoEncontrado si no está publicado.
	CambiarVisibilidad(ctx context.Context, productoID string, visible bool, version *int32) (Publicacion, error)
	Todas(ctx context.Context) ([]Publicacion, error)
	// Eliminar quita el producto del catálogo. Devuelve ErrProductoNoEncontrado
	// si no estaba publicado.
	Eliminar(ctx context.Context, productoID string) error
}

// Publicacion es lo que guarda el catálogo de un producto publicado.
type Publicacion struct {
	ProductoID string
	Visible    bool
	Version    int32
}

// Auditoria registra quién hizo qué en las operaciones que cambian datos del
// catálogo (DAS, sección 6). La fecha la pone la base. La implementa store.Postgres.
type Auditoria interface {
	Registrar(ctx context.Context, actor, accion string) error
}

// actorAnonimo es el actor de la auditoría mientras el JWT no se valide.
const actorAnonimo = "anonimo"

// Pagina indica qué parte de la lista se pide. Numero parte en 1.
type Pagina struct {
	Numero int
	Tamano int
}

// Resultado es una página del catálogo y el total de productos vendibles.
type Resultado struct {
	Items []ItemCatalogo
	Total int
}

// Catalogo combina las publicaciones propias con Productos y Stock. No conoce
// HTTP ni SQL.
type Catalogo struct {
	productos     FuenteProductos
	stock         FuenteStock
	publicaciones Publicaciones
	auditoria     Auditoria
}

// NuevoCatalogo arma el service con sus dos fuentes, las publicaciones y la auditoría.
func NuevoCatalogo(productos FuenteProductos, stock FuenteStock, publicaciones Publicaciones, auditoria Auditoria) *Catalogo {
	return &Catalogo{productos: productos, stock: stock, publicaciones: publicaciones, auditoria: auditoria}
}

// Consultar devuelve los productos publicados, visibles y vendibles (permite_venta y stock mayor a 0), filtrados por categoría si se indica, y la página pedida.
// Si filtro.IncluirOcultos es true, incluye también los productos ocultos (uso de administración).
func (c *Catalogo) Consultar(ctx context.Context, filtro Filtro, pagina Pagina) (Resultado, error) {
	var pubs []Publicacion
	var err error
	if filtro.IncluirOcultos {
		pubs, err = c.publicaciones.Todas(ctx)
	} else {
		pubs, err = c.publicaciones.Visibles(ctx)
	}
	if err != nil {
		return Resultado{}, err
	}
	publicados := make(map[string]Publicacion, len(pubs))
	for _, pub := range pubs {
		publicados[pub.ProductoID] = pub
	}
	productos, err := c.productos.ListarProductos(ctx, FiltroProductos{CategoriaID: filtro.CategoriaID, SoloVendibles: true})
	if err != nil {
		return Resultado{}, err
	}
	candidatos := make([]ProductoBase, 0, len(productos))
	for _, p := range productos {
		// permite_venta se revisa aunque Productos ya lo filtre: un producto que no
		// se puede vender nunca debe llegar al catálogo (modo de falla 5).
		if _, ok := publicados[p.ID]; ok && p.PermiteVenta && (filtro.Categoria == "" || p.Categoria == filtro.Categoria) {
			candidatos = append(candidatos, p)
		}
	}
	ids := make([]string, len(candidatos))
	for i, p := range candidatos {
		ids[i] = p.ID
	}
	existencias, err := c.existencias(ctx, ids)
	if err != nil {
		return Resultado{}, err
	}
	vendibles := make([]ItemCatalogo, 0, len(candidatos))
	for _, p := range candidatos {
		if e, ok := existencias[p.ID]; ok && (filtro.IncluirOcultos || e.Stock > 0) {
			pub := publicados[p.ID]
			vendibles = append(vendibles, armarItem(p, e, pub.Version, pub.Visible))
		}
	}
	return Resultado{Items: recortar(vendibles, pagina), Total: len(vendibles)}, nil
}

// Obtener devuelve un producto vendible. Si no está publicado y visible, no existe, no se puede vender o no tiene stock, devuelve ErrProductoNoEncontrado.
func (c *Catalogo) Obtener(ctx context.Context, id string) (ItemCatalogo, error) {
	pub, visible, err := c.publicaciones.EstaVisible(ctx, id)
	if err != nil {
		return ItemCatalogo{}, err
	}
	if !visible {
		return ItemCatalogo{}, ErrProductoNoEncontrado
	}
	p, err := c.productos.ObtenerProducto(ctx, id)
	if err != nil {
		return ItemCatalogo{}, err
	}
	if !p.PermiteVenta {
		return ItemCatalogo{}, ErrProductoNoEncontrado
	}
	e, err := c.stock.StockDe(ctx, id)
	if err != nil {
		return ItemCatalogo{}, err
	}
	if e.Stock <= 0 {
		return ItemCatalogo{}, ErrProductoNoEncontrado
	}

	return armarItem(p, e, pub.Version, pub.Visible), nil
}

// Categorias devuelve las categorías del catálogo.
func (c *Catalogo) Categorias(ctx context.Context) ([]Categoria, error) {
	return c.productos.ListarCategorias(ctx)
}

// EntradaAgregarProducto define los datos para publicar un producto existente en el catálogo.
// Los datos del producto (nombre, precio, categorías) se consumen directamente desde la api
// el catálogo solo decide qué productos publica.
type EntradaAgregarProducto struct {
	ProductoID string
	Visible    bool
}

// AgregarProducto verifica que el producto exista en Productos, que se pueda vender y
// que Stock lo conozca, guarda la publicación y devuelve el ítem como se verá en el
// catálogo. Si el producto ya estaba publicado devuelve ErrProductoYaEnCatalogo: la
// clave primaria de la tabla lo garantiza aunque lleguen dos pedidos a la vez.
func (c *Catalogo) AgregarProducto(ctx context.Context, entrada EntradaAgregarProducto) (ItemCatalogo, error) {
	p, err := c.productos.ObtenerProducto(ctx, entrada.ProductoID)
	if err != nil {
		return ItemCatalogo{}, err
	}
	if !p.PermiteVenta {
		return ItemCatalogo{}, ErrProductoNoEncontrado
	}
	e, err := c.stock.StockDe(ctx, entrada.ProductoID)
	if err != nil {
		return ItemCatalogo{}, err
	}
	pub, err := c.publicaciones.Publicar(ctx, entrada.ProductoID, entrada.Visible)
	if err != nil {
		return ItemCatalogo{}, err
	}
	c.auditar(ctx, fmt.Sprintf("catalogo.publicar producto_id=%s visible=%t", entrada.ProductoID, entrada.Visible))

	return armarItem(p, e, pub.Version, entrada.Visible), nil
}

// CambiarVisibilidad actualiza si un producto publicado se muestra en el catálogo,
// audita el cambio y devuelve el detalle actualizado del ítem. Si se indica la
// versión leída y la publicación cambió desde entonces, devuelve
// ErrVersionDesactualizada sin modificar nada (modo de falla 19).
func (c *Catalogo) CambiarVisibilidad(ctx context.Context, id string, visible bool, version *int32) (ItemCatalogo, error) {
	pub, err := c.publicaciones.CambiarVisibilidad(ctx, id, visible, version)
	if err != nil {
		return ItemCatalogo{}, err
	}
	c.auditar(ctx, fmt.Sprintf("catalogo.visibilidad producto_id=%s visible=%t version=%d", id, visible, pub.Version))
	p, err := c.productos.ObtenerProducto(ctx, id)
	if err != nil {
		return ItemCatalogo{}, err
	}
	e, err := c.stock.StockDe(ctx, id)
	if err != nil {
		return ItemCatalogo{}, err
	}

	return armarItem(p, e, pub.Version, visible), nil
}

// EliminarProducto quita un producto publicado del catálogo y registra la auditoría.
func (c *Catalogo) EliminarProducto(ctx context.Context, id string) error {
	if err := c.publicaciones.Eliminar(ctx, id); err != nil {
		return err
	}
	c.auditar(ctx, fmt.Sprintf("catalogo.eliminar producto_id=%s", id))
	return nil
}

// auditar registra quién hizo qué. Si falla, lo deja en el log y no tumba la operación.
// El actor es el `sub` del JWT validado; mientras no se valide, "anonimo". Formato de
// la acción: "catalogo.<verbo> clave=valor ...", por ejemplo
// "catalogo.publicar producto_id=<uuid> visible=true".
func (c *Catalogo) auditar(ctx context.Context, accion string) {
	actor := sesion.De(ctx).Sujeto
	if actor == "" {
		actor = actorAnonimo
	}
	if err := c.auditoria.Registrar(ctx, actor, accion); err != nil {
		slog.ErrorContext(ctx, "No se pudo registrar la auditoría", "accion", accion, "error", err)
	}
}

// existencias pide a Stock el stock de los candidatos en una sola consulta al listado
// paginado, en vez de una llamada por producto. Un id que Stock no lista queda con
// stock 0, así que no aparece en el catálogo.
func (c *Catalogo) existencias(ctx context.Context, ids []string) (map[string]Existencia, error) {
	if len(ids) == 0 {
		return map[string]Existencia{}, nil
	}
	listadas, err := c.stock.Existencias(ctx, ids)
	if err != nil {
		return nil, err
	}
	resultado := make(map[string]Existencia, len(ids))
	for _, id := range ids {
		resultado[id] = listadas[id]
	}
	return resultado, nil
}

// monedaCLP es la moneda de todos los montos: Productos los entrega en pesos chilenos.
const monedaCLP = "CLP"

func armarItem(p ProductoBase, e Existencia, version int32, visible bool) ItemCatalogo {
	return ItemCatalogo{
		ID:            p.ID,
		SKU:           p.SKU,
		Nombre:        p.Nombre,
		Descripcion:   p.Descripcion,
		ImagenURL:     p.ImagenURL,
		ImagenAlt:     p.ImagenAlt,
		CategoriaIDs:  append([]string{}, p.CategoriaIDs...), // nunca null en el JSON
		Categoria:     p.Categoria,
		Precio:        p.Precio,
		Moneda:        monedaCLP,
		Stock:         int(e.Stock),
		Disponible:    visible && e.Stock > 0,
		Visible:       visible,
		ActualizadoEn: e.ActualizadoEn,
		Version:       version,
	}
}

func recortar(items []ItemCatalogo, pagina Pagina) []ItemCatalogo {
	if pagina.Numero < 1 || pagina.Tamano < 1 {
		return items
	}
	inicio := (pagina.Numero - 1) * pagina.Tamano
	if inicio >= len(items) {
		return []ItemCatalogo{}
	}
	return items[inicio:min(inicio+pagina.Tamano, len(items))]
}

// ProductoDisponible representa un producto vendible en Productos que aún no está publicado en el catálogo.
type ProductoDisponible struct {
	ID     string `json:"id" format:"uuid" doc:"Identificador único del producto (UUID)"`
	SKU    string `json:"sku" example:"ELEC-000001" doc:"Código SKU"`
	Nombre string `json:"nombre" example:"Teclado Mecánico RGB" doc:"Nombre del producto"`
	Precio int64  `json:"precio" example:"49990" doc:"Precio de venta en CLP"`
}

// ListarDisponibles devuelve los productos con permite_venta = true que aún no están publicados en items_catalogo.
func (c *Catalogo) ListarDisponibles(ctx context.Context) ([]ProductoDisponible, error) {
	pubs, err := c.publicaciones.Todas(ctx)
	if err != nil {
		return nil, err
	}
	yaPublicados := make(map[string]struct{}, len(pubs))
	for _, pub := range pubs {
		yaPublicados[pub.ProductoID] = struct{}{}
	}
	productos, err := c.productos.ListarProductos(ctx, FiltroProductos{SoloVendibles: true})
	if err != nil {
		return nil, err
	}
	disponibles := make([]ProductoDisponible, 0, len(productos))
	for _, p := range productos {
		if _, ok := yaPublicados[p.ID]; ok || !p.PermiteVenta {
			continue
		}
		disponibles = append(disponibles, ProductoDisponible{
			ID:     p.ID,
			SKU:    p.SKU,
			Nombre: p.Nombre,
			Precio: p.Precio,
		})
	}
	return disponibles, nil
}
