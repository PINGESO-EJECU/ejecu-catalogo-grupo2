import { QueryClient } from '@tanstack/react-query'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { productosDemo } from '../../mocks/datos'
import { DetalleProducto, VistaDetalleProducto } from './detalle-producto'

const ORIGEN = 'http://catalogo.test'
const teclado = productosDemo[0]

describe('DetalleProducto', () => {
  it('muestra el producto del caché', () => {
    const cliente = new QueryClient()
    cliente.setQueryData(['catalogo', ORIGEN, 'detalle', teclado.id], teclado)
    const html = renderToStaticMarkup(
      <DetalleProducto baseUrl={ORIGEN} productoId={teclado.id} queryClient={cliente} />,
    )
    expect(html).toContain('Teclado Mecánico RGB')
    expect(html).toContain('$49.990')
    expect(html).toContain('Disponible: 15 unidades')
  })

  it('muestra la carga mientras no hay datos', () => {
    const html = renderToStaticMarkup(
      <DetalleProducto baseUrl={ORIGEN} productoId={teclado.id} />,
    )
    expect(html).toContain('Cargando producto…')
  })
})

describe('VistaDetalleProducto', () => {
  it('muestra el error', () => {
    const html = renderToStaticMarkup(
      <VistaDetalleProducto cargando={false} error="El producto no está disponible" />,
    )
    expect(html).toContain('role="alert"')
  })

  it('indica cuando no hay stock', () => {
    const html = renderToStaticMarkup(
      <VistaDetalleProducto
        cargando={false}
        producto={{ ...teclado, stock: 0, disponible: false }}
      />,
    )
    expect(html).toContain('Sin stock')
  })

  it('muestra la fecha en hora de Santiago, sin importar la zona del equipo', () => {
    const html = renderToStaticMarkup(
      <VistaDetalleProducto cargando={false} producto={teclado} />,
    )
    // 2026-12-01T12:00:00Z es 09:00 en Santiago (UTC-3 en verano).
    expect(html).toContain('Actualizado: 01-12-2026, 09:00')
  })
})
