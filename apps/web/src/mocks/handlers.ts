import { http, HttpResponse } from 'msw'
import {
  categoriasDemo,
  productosDemo,
  productosDisponiblesDemo,
  type ItemCatalogo,
} from './datos'

// Handlers MSW con el comportamiento del contrato del Catálogo. Los usan la app de
// desarrollo (src/mocks/navegador.ts) y las pruebas. Guardan en memoria qué
// productos están publicados y visibles, y la versión de cada publicación;
// `reiniciarMocks` vuelve al estado inicial.
const publicados = new Map<string, boolean>()
const versiones = new Map<string, number>()

export function reiniciarMocks() {
  publicados.clear()
  versiones.clear()
  for (const p of productosDemo) {
    publicados.set(p.id, true)
    versiones.set(p.id, 1)
  }
}
reiniciarMocks()

const problema = (status: number, title: string, detail: string) =>
  HttpResponse.json(
    { title, status, detail },
    { status, headers: { 'Content-Type': 'application/problem+json' } },
  )

const todosLosProductos: ItemCatalogo[] = [
  ...productosDemo,
  ...productosDisponiblesDemo.map((p) => ({
    id: p.id,
    sku: p.sku,
    nombre: p.nombre,
    descripcion: '',
    categoria_ids: [categoriasDemo[0].id],
    categoria: categoriasDemo[0].nombre,
    imagen_url: null,
    imagen_alt: null,
    precio: p.precio,
    moneda: 'CLP',
    stock: 10,
    disponible: true,
    visible: false,
    actualizado_en: '2026-12-01T12:00:00Z',
    version: 1,
  })),
]

const conVersion = (p: ItemCatalogo): ItemCatalogo => {
  const visible = publicados.get(p.id) ?? false
  return {
    ...p,
    visible,
    disponible: visible && p.stock > 0,
    version: versiones.get(p.id) ?? 1,
  }
}

const listar = (incluirOcultos: boolean) =>
  todosLosProductos
    .filter((p) =>
      incluirOcultos
        ? publicados.has(p.id)
        : publicados.get(p.id) === true && p.stock > 0,
    )
    .map(conVersion)

const buscar = (id: string) => todosLosProductos.find((p) => p.id === id)
const esUUID = (id: string) =>
  /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(id)

export const handlers = [
  http.get('*/api/estado', () =>
    HttpResponse.json({ servicio: 'catalogo', estado: 'mocks MSW' }),
  ),
  http.get('*/api/categorias', () => HttpResponse.json(categoriasDemo)),
  http.get('*/api/catalogo', ({ request }) => {
    const url = new URL(request.url)
    const categoriaId = url.searchParams.get('categoria_id')
    const incluirOcultos = url.searchParams.get('incluir_ocultos') === 'true'
    const pagina = Number(url.searchParams.get('pagina') ?? 1)
    const tamano = Number(url.searchParams.get('tamano') ?? 20)
    if (tamano > 100) return problema(422, 'Unprocessable Entity', 'tamano máximo 100')
    const lista = listar(incluirOcultos).filter(
      (p) => !categoriaId || p.categoria_ids.includes(categoriaId),
    )
    const desde = (pagina - 1) * tamano
    return HttpResponse.json(lista.slice(desde, desde + tamano), {
      headers: { 'X-Total-Count': String(lista.length) },
    })
  }),
  http.get('*/api/catalogo/disponibles', () => {
    const disponibles = todosLosProductos
      .filter((p) => !publicados.has(p.id))
      .map((p) => ({
        id: p.id,
        sku: p.sku,
        nombre: p.nombre,
        precio: p.precio,
      }))
    return HttpResponse.json(disponibles)
  }),
  http.get('*/api/catalogo/:id', ({ params }) => {
    const id = String(params.id)
    if (!esUUID(id)) return problema(422, 'Unprocessable Entity', 'id debe ser UUID')
    const producto = buscar(id)
    if (!producto || !publicados.get(id)) {
      return problema(404, 'Not Found', 'producto no encontrado en el catálogo')
    }
    return HttpResponse.json(conVersion(producto))
  }),
  http.post('*/api/catalogo', async ({ request }) => {
    const cuerpo = (await request.json()) as { producto_id: string; visible?: boolean }
    if (!esUUID(cuerpo.producto_id)) {
      return problema(422, 'Unprocessable Entity', 'producto_id debe ser UUID')
    }
    const producto = buscar(cuerpo.producto_id)
    if (!producto) return problema(404, 'Not Found', 'producto no encontrado')
    if (publicados.has(producto.id)) {
      return problema(409, 'Conflict', 'el producto ya está agregado en el catálogo')
    }
    publicados.set(producto.id, cuerpo.visible ?? true)
    versiones.set(producto.id, 1)
    return HttpResponse.json(conVersion(producto), { status: 201 })
  }),
  http.patch('*/api/catalogo/:id', async ({ params, request }) => {
    const id = String(params.id)
    const { visible, version } = (await request.json()) as {
      visible: boolean
      version?: number
    }
    const producto = buscar(id)
    if (!producto || !publicados.has(id)) {
      return problema(404, 'Not Found', 'producto no encontrado en el catálogo')
    }
    if (version !== undefined && version !== versiones.get(id)) {
      return problema(409, 'Conflict', 'la publicación cambió desde que se leyó')
    }
    publicados.set(id, visible)
    versiones.set(id, (versiones.get(id) ?? 1) + 1)
    return HttpResponse.json(conVersion(producto))
  }),
  http.delete('*/api/catalogo/:id', ({ params }) => {
    const id = String(params.id)
    if (!publicados.delete(id)) {
      return problema(404, 'Not Found', 'producto no encontrado en el catálogo')
    }
    return new HttpResponse(null, { status: 204 })
  }),
]
