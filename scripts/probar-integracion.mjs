// Prueba conjunta con los servicios reales: inicia sesión en Identidad (grupo 6),
// revisa el JWT y consulta el Catálogo, que a su vez llama a Productos (grupo 3) y
// Stock (grupo 8). Ver docs/integracion.md.
//
//   CORREO=operador@base-tecnica.test CLAVE=... node scripts/probar-integracion.mjs
//
// Variables opcionales: IDENTIDAD_URL (por defecto http://127.0.0.1:5161),
// CATALOGO_URL (http://127.0.0.1:5121) y PRODUCTO_ID (un producto de Productos que
// Stock conozca: con una cuenta administradora, lo publica en el catálogo).
const identidad = (process.env.IDENTIDAD_URL ?? 'http://127.0.0.1:5161').replace(
  /\/$/,
  '',
)
const catalogo = (process.env.CATALOGO_URL ?? 'http://127.0.0.1:5121').replace(/\/$/, '')
const { CORREO: correo, CLAVE: clave, PRODUCTO_ID: productoId } = process.env

let fallas = 0
const ok = (mensaje) => console.log(`OK    ${mensaje}`)
const falla = (mensaje) => {
  fallas++
  console.log(`FALLA ${mensaje}`)
}
const revisar = (condicion, mensaje, detalle = '') =>
  condicion ? ok(mensaje) : falla(detalle ? `${mensaje}: ${detalle}` : mensaje)

if (!correo || !clave) {
  console.error('Definir CORREO y CLAVE de una cuenta de Identidad.')
  process.exit(2)
}

async function pedir(url, opciones = {}) {
  try {
    const respuesta = await fetch(url, {
      ...opciones,
      signal: AbortSignal.timeout(10_000),
    })
    const texto = await respuesta.text()
    let cuerpo = texto
    try {
      cuerpo = JSON.parse(texto)
    } catch {
      // cuerpo no JSON
    }
    return { estado: respuesta.status, encabezados: respuesta.headers, cuerpo }
  } catch (error) {
    return { estado: 0, cuerpo: String(error.cause?.code ?? error.message) }
  }
}

// 1. Identidad: login y contenido del JWT.
const login = await pedir(`${identidad}/api/sesiones`, {
  method: 'POST',
  headers: { 'content-type': 'application/json' },
  body: JSON.stringify({ correo, clave }),
})
revisar(login.estado === 200, `Identidad: POST /api/sesiones`, `HTTP ${login.estado}`)
const cookie = (login.encabezados?.getSetCookie?.() ?? []).find((c) =>
  c.startsWith('sesion='),
)
const token = cookie?.split(';')[0].slice('sesion='.length)
if (!token) {
  falla('Identidad no entregó la cookie `sesion`')
  process.exit(1)
}
const claims = JSON.parse(Buffer.from(token.split('.')[1], 'base64url').toString())
const audiencias = [claims.aud ?? []].flat()
const permisos = claims.permisos ?? []
revisar(
  claims.iss === 'base-tecnica-grupo6',
  'JWT: iss = base-tecnica-grupo6',
  claims.iss,
)
revisar(
  audiencias.includes('catalogo'),
  'JWT: aud incluye catalogo',
  `aud=${JSON.stringify(claims.aud)}; Identidad debe usar JWT_AUDIENCES=stock,catalogo`,
)
revisar(
  audiencias.includes('stock'),
  'JWT: aud incluye stock (el Catálogo reenvía el token a Stock)',
  `aud=${JSON.stringify(claims.aud)}`,
)
revisar(
  permisos.includes('catalogo:operar'),
  'JWT: permiso catalogo:operar',
  permisos.join(','),
)
revisar(
  permisos.includes('stock:consultar'),
  'JWT: permiso stock:consultar',
  permisos.join(','),
)

// 2. Catálogo con el token real.
const auth = { authorization: `Bearer ${token}`, 'x-request-id': 'prueba-integracion' }
const listo = await pedir(`${catalogo}/readyz`)
revisar(listo.estado === 200, 'Catálogo: /readyz', `HTTP ${listo.estado}`)

const categorias = await pedir(`${catalogo}/api/categorias`, { headers: auth })
revisar(
  categorias.estado === 200,
  `Catálogo → Productos: GET /api/categorias (${Array.isArray(categorias.cuerpo) ? categorias.cuerpo.length : 0} categorías)`,
  `HTTP ${categorias.estado} ${JSON.stringify(categorias.cuerpo)}`,
)

if (productoId && permisos.includes('catalogo:administrar')) {
  const publicar = await pedir(`${catalogo}/api/catalogo`, {
    method: 'POST',
    headers: { ...auth, 'content-type': 'application/json' },
    body: JSON.stringify({ producto_id: productoId, visible: true }),
  })
  revisar(
    publicar.estado === 201 || publicar.estado === 409,
    `Catálogo → Productos y Stock: publicar ${productoId} (HTTP ${publicar.estado})`,
    JSON.stringify(publicar.cuerpo),
  )
}

const lista = await pedir(`${catalogo}/api/catalogo`, { headers: auth })
revisar(
  lista.estado === 200,
  `Catálogo → Productos y Stock: GET /api/catalogo (${lista.encabezados?.get('x-total-count') ?? 0} productos vendibles)`,
  `HTTP ${lista.estado} ${JSON.stringify(lista.cuerpo)}`,
)
if (lista.estado === 200 && Array.isArray(lista.cuerpo)) {
  for (const item of lista.cuerpo.slice(0, 5)) {
    console.log(`      ${item.sku}  ${item.nombre}  $${item.precio}  stock ${item.stock}`)
  }
}

console.log(fallas ? `\n${fallas} revisión(es) fallaron.` : '\nIntegración completa.')
process.exit(fallas ? 1 : 0)
