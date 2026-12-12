import { describe, expect, it } from 'vitest'
import { ORIGEN, usarServidorPrueba } from '../../mocks/servidor-prueba'
import { consultarProducto } from './detalle-producto.api'

usarServidorPrueba()
const conexion = { baseUrl: ORIGEN }

describe('consultarProducto', () => {
  it('devuelve el producto publicado', async () => {
    const producto = await consultarProducto(
      conexion,
      '3f2c9a1e-7b4d-4c8e-9a6f-1d2e3b4c5a60',
    )
    expect(producto.nombre).toBe('Teclado Mecánico RGB')
    expect(producto.precio).toBe(49990)
  })

  it('avisa si el producto no está en el catálogo', async () => {
    await expect(
      consultarProducto(conexion, '00000000-0000-4000-8000-000000000000'),
    ).rejects.toThrow('El producto no está disponible en el catálogo')
  })

  it('avisa si el id no es UUID', async () => {
    await expect(consultarProducto(conexion, 'prod-1')).rejects.toThrow('no es válido')
  })
})
