// Stock falso para desarrollo y demos (perfil dev de docker-compose.yaml).
// Responde como el Servicio de Stock (contracts/externos/stock.yaml), pero con el
// stock de los productos simulados de apps/api/internal/service/productos_simulados.go.
// Prism no sirve para esto: responde el listado con un producto_id de ejemplo y el
// catálogo sale vacío. No valida credenciales.
import { createServer } from 'node:http'

const actualizadoEn = '2026-12-01T12:00:00Z'
const existencias = [
  { producto_id: '3f2c9a1e-7b4d-4c8e-9a6f-1d2e3b4c5a60', cantidad: 15 }, // teclado
  { producto_id: '8a1d4e7b-2c3f-4a5b-8c9d-0e1f2a3b4c5d', cantidad: 32 }, // mouse
  { producto_id: 'c5e8f1a2-9b3c-4d6e-a7f8-2b3c4d5e6f70', cantidad: 8 }, // hub
].map((e) => ({ ...e, version: 1, actualizado_en: actualizadoEn }))

const responder = (res, estado, cuerpo, tipo = 'application/json') => {
  res.writeHead(estado, { 'content-type': tipo })
  res.end(JSON.stringify(cuerpo))
}
const problema = (res, estado, titulo) =>
  responder(res, estado, { title: titulo, status: estado }, 'application/problem+json')

// Entero de la query dentro de [minimo, maximo]; null si no es válido.
function entero(valor, porDefecto, minimo, maximo) {
  if (valor === null) return porDefecto
  const n = Number(valor)
  return Number.isInteger(n) && n >= minimo && n <= maximo ? n : null
}

const servidor = createServer((req, res) => {
  const url = new URL(req.url, 'http://stock-demo')
  console.log(JSON.stringify({ metodo: req.method, ruta: url.pathname }))
  if (req.method !== 'GET') return problema(res, 405, 'Method Not Allowed')
  if (url.pathname === '/healthz' || url.pathname === '/readyz') {
    return responder(res, 200, { estado: 'ok' })
  }
  if (url.pathname === '/api/v1/existencias') {
    const limite = entero(url.searchParams.get('limite'), 20, 1, 100)
    const desplazamiento = entero(url.searchParams.get('desplazamiento'), 0, 0, 1_000_000)
    if (limite === null || desplazamiento === null) {
      return problema(res, 422, 'Unprocessable Entity')
    }
    return responder(res, 200, {
      datos: existencias.slice(desplazamiento, desplazamiento + limite),
      total: existencias.length,
    })
  }
  const id = url.pathname.match(/^\/api\/v1\/existencias\/([0-9a-fA-F-]{36})$/)?.[1]
  const existencia = id && existencias.find((e) => e.producto_id === id.toLowerCase())
  if (existencia) return responder(res, 200, existencia)
  return problema(res, 404, 'Not Found')
})

const puerto = Number(process.env.PUERTO ?? 4010)
servidor.listen(puerto, '0.0.0.0', () =>
  console.log(JSON.stringify({ msg: 'stock-demo escuchando', puerto })),
)
