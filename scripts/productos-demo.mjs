// Productos falso para desarrollo y demos (perfil dev de docker-compose.yaml).
// Responde como el Servicio de Productos (contracts/externos/productos.yaml) con los
// mismos tres productos a los que scripts/stock-demo.mjs les da stock. Para usar el
// Productos real del grupo 3, ver docker-compose.integracion.yaml. No valida credenciales.
import { createServer } from 'node:http'

const fecha = '2026-12-01T12:00:00Z'
const departamento = '1b4e28ba-2fa1-11d2-883f-0016d3cca427'
const categorias = [
  { id: '6b7c8d9e-0f1a-4b2c-9d3e-4f5a6b7c8d9e', nombre: 'Periféricos' },
  { id: '1e2f3a4b-5c6d-4e7f-8a9b-0c1d2e3f4a5b', nombre: 'Accesorios' },
]
const producto = (id, sku, nombre, descripcion, categoria, precio) => ({
  id,
  sku,
  departamento_id: departamento,
  nombre,
  descripcion,
  categoria_ids: [categoria],
  costo_unitario: Math.round(precio * 0.6),
  precio_venta: precio,
  tipo_impuesto: 'IVA',
  permite_venta: true,
  activo: true,
  creado_en: fecha,
  actualizado_en: fecha,
})
const productos = [
  producto(
    '3f2c9a1e-7b4d-4c8e-9a6f-1d2e3b4c5a60',
    'ELEC-000001',
    'Teclado Mecánico RGB',
    'Teclado retroiluminado con switches táctiles y conexión USB-C',
    categorias[0].id,
    49990,
  ),
  producto(
    '8a1d4e7b-2c3f-4a5b-8c9d-0e1f2a3b4c5d',
    'ELEC-000002',
    'Mouse Inalámbrico Ergonómico',
    'Sensor óptico de alta precisión con conectividad Bluetooth',
    categorias[0].id,
    29990,
  ),
  producto(
    'c5e8f1a2-9b3c-4d6e-a7f8-2b3c4d5e6f70',
    'ACC-000001',
    'Hub USB-C 7 en 1',
    'Adaptador multipuerto con HDMI 4K y puertos USB 3.0',
    categorias[1].id,
    21990,
  ),
]

const responder = (res, estado, cuerpo, tipo = 'application/json') => {
  res.writeHead(estado, { 'content-type': tipo })
  res.end(JSON.stringify(cuerpo))
}
const problema = (res, estado, titulo) =>
  responder(res, estado, { title: titulo, status: estado }, 'application/problem+json')

const servidor = createServer((req, res) => {
  const url = new URL(req.url, 'http://productos-demo')
  console.log(JSON.stringify({ metodo: req.method, ruta: url.pathname }))
  if (req.method !== 'GET') return problema(res, 405, 'Method Not Allowed')
  if (url.pathname === '/healthz' || url.pathname === '/readyz') {
    return responder(res, 200, { estado: 'ok' })
  }
  if (url.pathname === '/api/categorias') {
    return responder(res, 200, { categorias, total: categorias.length })
  }
  if (url.pathname === '/api/productos') {
    const categoria = url.searchParams.get('categoria_id')
    const venta = url.searchParams.get('permite_venta')
    const lista = productos.filter(
      (p) =>
        (!categoria || p.categoria_ids.includes(categoria)) &&
        (venta === null || String(p.permite_venta) === venta),
    )
    return responder(res, 200, { productos: lista, total: lista.length })
  }
  const id = url.pathname.match(/^\/api\/productos\/([0-9a-fA-F-]{36})$/)?.[1]
  const encontrado = id && productos.find((p) => p.id === id.toLowerCase())
  if (encontrado) return responder(res, 200, encontrado)
  return problema(res, 404, 'Not Found')
})

const puerto = Number(process.env.PUERTO ?? 4020)
servidor.listen(puerto, '0.0.0.0', () =>
  console.log(JSON.stringify({ msg: 'productos-demo escuchando', puerto })),
)
