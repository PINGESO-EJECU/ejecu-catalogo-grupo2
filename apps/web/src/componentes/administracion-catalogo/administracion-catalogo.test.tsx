import { QueryClient } from '@tanstack/react-query'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { productosDemo, productosDisponiblesDemo } from '../../mocks/datos'
import {
  AdministracionCatalogo,
  VistaAdministracionCatalogo,
} from './administracion-catalogo'

const ORIGEN = 'http://catalogo.test'
const accion = () => Promise.resolve()
const vista = {
  publicados: productosDemo,
  disponibles: productosDisponiblesDemo,
  cargando: false,
  ocupado: false,
  publicar: accion,
  mostrar: accion,
  ocultar: accion,
  quitar: accion,
}

describe('AdministracionCatalogo', () => {
  it('lista los productos publicados con sus acciones', () => {
    const cliente = new QueryClient()
    cliente.setQueryData(['catalogo', ORIGEN, 'administracion'], productosDemo)
    cliente.setQueryData(['catalogo', ORIGEN, 'disponibles'], productosDisponiblesDemo)
    const html = renderToStaticMarkup(
      <AdministracionCatalogo baseUrl={ORIGEN} queryClient={cliente} />,
    )
    expect(html).toContain('ELEC-000001')
    expect(html).toContain('Hub USB-C 7 en 1')
    expect(html.match(/>Ocultar</g)).toHaveLength(3)
    expect(html).toContain('Publicar producto')
    expect(html).toContain('ELEC-000010')
  })

  it('muestra la carga mientras no hay datos', () => {
    const html = renderToStaticMarkup(<AdministracionCatalogo baseUrl={ORIGEN} />)
    expect(html).toContain('Cargando productos publicados…')
  })
})

describe('VistaAdministracionCatalogo', () => {
  it('muestra el aviso de una operación exitosa', () => {
    const html = renderToStaticMarkup(
      <VistaAdministracionCatalogo {...vista} aviso="Producto publicado" />,
    )
    expect(html).toContain('Producto publicado')
  })

  it('el error tiene prioridad sobre el aviso', () => {
    const html = renderToStaticMarkup(
      <VistaAdministracionCatalogo
        {...vista}
        aviso="Producto publicado"
        error="El producto ya está en el catálogo"
        errorConsulta="Tu cuenta no tiene el permiso catalogo:administrar"
      />,
    )
    expect(html).toContain('El producto ya está en el catálogo')
    expect(html).toContain('catalogo:administrar')
    expect(html).not.toContain('Producto publicado')
  })

  it('deshabilita las acciones mientras hay una operación en curso', () => {
    const html = renderToStaticMarkup(<VistaAdministracionCatalogo {...vista} ocupado />)
    expect(html.match(/disabled=""/g)?.length).toBeGreaterThanOrEqual(5)
  })
})
