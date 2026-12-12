import { describe, expect, it } from 'vitest'
import { ORIGEN, usarServidorPrueba } from '../../mocks/servidor-prueba'
import { consultarPublicados } from './administracion-catalogo.api'
import { ejecutar } from './use-administracion-catalogo'

usarServidorPrueba()
const conexion = { baseUrl: ORIGEN }
const hub = 'c5e8f1a2-9b3c-4d6e-a7f8-2b3c4d5e6f70'
const publicados = async () => (await consultarPublicados(conexion)).map((p) => p.id)

describe('ejecutar', () => {
  it('aplica cada operación contra la API', async () => {
    await ejecutar(conexion, { tipo: 'visibilidad', productoId: hub, visible: false })
    expect(await publicados()).not.toContain(hub)
    await ejecutar(conexion, { tipo: 'quitar', productoId: hub })
    await ejecutar(conexion, { tipo: 'publicar', productoId: hub, visible: true })
    expect(await publicados()).toContain(hub)
  })
})
