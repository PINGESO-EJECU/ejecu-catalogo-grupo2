import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { ORIGEN, usarServidorPrueba } from '../../mocks/servidor-prueba'
import {
  cambiarVisibilidad,
  consultarPublicados,
  publicarProducto,
  quitarProducto,
} from './administracion-catalogo.api'

const servidor = usarServidorPrueba()
const conexion = { baseUrl: ORIGEN, token: 'jwt-admin' }
const teclado = '3f2c9a1e-7b4d-4c8e-9a6f-1d2e3b4c5a60'

const ids = async () => (await consultarPublicados(conexion)).map((p) => p.id)

describe('administración del catálogo', () => {
  it('oculta, vuelve a mostrar, quita y publica de nuevo', async () => {
    expect(await ids()).toContain(teclado)

    await cambiarVisibilidad(conexion, teclado, false)
    const trasOcultar = await consultarPublicados(conexion)
    expect(trasOcultar.find((p) => p.id === teclado)?.visible).toBe(false)

    await cambiarVisibilidad(conexion, teclado, true)
    expect(await ids()).toContain(teclado)

    await quitarProducto(conexion, teclado)
    expect(await ids()).not.toContain(teclado)

    const item = await publicarProducto(conexion, teclado, true)
    expect(item.id).toBe(teclado)
    expect(await ids()).toContain(teclado)
  })

  it('rechaza el cambio hecho sobre una versión vieja', async () => {
    const [item] = await consultarPublicados(conexion)
    expect(item.version).toBe(1)
    await cambiarVisibilidad(conexion, item.id, false, item.version)
    await expect(
      cambiarVisibilidad(conexion, item.id, true, item.version),
    ).rejects.toThrow('Otra persona cambió este producto')
    await cambiarVisibilidad(conexion, item.id, true, item.version + 1)
    const actual = (await consultarPublicados(conexion)).find((p) => p.id === item.id)
    expect(actual?.version).toBe(3)
  })

  it('avisa si el producto ya está publicado', async () => {
    await expect(publicarProducto(conexion, teclado, true)).rejects.toThrow(
      'El producto ya está en el catálogo',
    )
  })

  it('avisa si el producto no está en el catálogo', async () => {
    const otro = '00000000-0000-4000-8000-000000000000'
    await expect(quitarProducto(conexion, otro)).rejects.toThrow('no existe en Productos')
    await expect(cambiarVisibilidad(conexion, otro, true)).rejects.toThrow(
      'no existe en Productos',
    )
  })

  it('explica el 403 por falta de permiso', async () => {
    let autorizacion: string | null = null
    servidor.use(
      http.post(`${ORIGEN}/api/catalogo`, ({ request }) => {
        autorizacion = request.headers.get('Authorization')
        return HttpResponse.json({}, { status: 403 })
      }),
    )
    await expect(publicarProducto(conexion, teclado, true)).rejects.toThrow(
      'catalogo:administrar',
    )
    expect(autorizacion).toBe('Bearer jwt-admin')
  })

  it('usa un mensaje genérico para estados no previstos', async () => {
    servidor.use(
      http.get(`${ORIGEN}/api/catalogo`, () => HttpResponse.json({}, { status: 500 })),
    )
    await expect(consultarPublicados(conexion)).rejects.toThrow(
      'No se pudo consultar el catálogo',
    )
  })
})
