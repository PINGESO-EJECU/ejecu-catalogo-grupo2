import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { ORIGEN, usarServidorPrueba } from '../../mocks/servidor-prueba'
import { consultarCatalogo, consultarCategorias } from './listado-catalogo.api'

const servidor = usarServidorPrueba()
const conexion = { baseUrl: ORIGEN }

describe('consultarCatalogo', () => {
  it('devuelve la página pedida y el total de X-Total-Count', async () => {
    const pagina = await consultarCatalogo(conexion, { pagina: 2, tamano: 2 })
    expect(pagina.total).toBe(3)
    expect(pagina.items.map((i) => i.sku)).toEqual(['ACC-000001'])
  })

  it('filtra por categoría', async () => {
    const pagina = await consultarCatalogo(conexion, {
      categoriaId: '1e2f3a4b-5c6d-4e7f-8a9b-0c1d2e3f4a5b',
      pagina: 1,
      tamano: 12,
    })
    expect(pagina.items.map((i) => i.nombre)).toEqual(['Hub USB-C 7 en 1'])
  })

  it('envía la cookie y, si hay token, Authorization Bearer', async () => {
    let autorizacion: string | null = null
    let credenciales: RequestCredentials | undefined
    servidor.use(
      http.get(`${ORIGEN}/api/catalogo`, ({ request }) => {
        autorizacion = request.headers.get('Authorization')
        credenciales = request.credentials
        return HttpResponse.json([])
      }),
    )
    const pagina = await consultarCatalogo(
      { baseUrl: ORIGEN, token: 'jwt' },
      { pagina: 1, tamano: 12 },
    )
    expect(pagina).toEqual({ items: [], total: 0 })
    expect(autorizacion).toBe('Bearer jwt')
    expect(credenciales).toBe('include')
  })

  it.each([
    [401, 'Inicia sesión para ver el catálogo'],
    [403, 'No tienes permiso para ver el catálogo'],
    [503, 'El catálogo no está disponible en este momento'],
    [500, 'No se pudo consultar el catálogo'],
  ])('traduce un %i a un mensaje para la persona', async (estado, mensaje) => {
    servidor.use(
      http.get(`${ORIGEN}/api/catalogo`, () => HttpResponse.json({}, { status: estado })),
    )
    await expect(consultarCatalogo(conexion, { pagina: 1, tamano: 12 })).rejects.toThrow(
      mensaje,
    )
  })
})

describe('consultarCategorias', () => {
  it('devuelve las categorías', async () => {
    const categorias = await consultarCategorias(conexion)
    expect(categorias.map((c) => c.nombre)).toEqual(['Periféricos', 'Accesorios'])
  })

  it('rechaza si la API falla', async () => {
    servidor.use(
      http.get(`${ORIGEN}/api/categorias`, () => HttpResponse.json({}, { status: 503 })),
    )
    await expect(consultarCategorias(conexion)).rejects.toThrow('no está disponible')
  })
})
