import { QueryClient } from '@tanstack/react-query'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { categoriasDemo, productosDemo } from '../../mocks/datos'
import { ListadoCatalogo, VistaListadoCatalogo } from './listado-catalogo'

const ORIGEN = 'http://catalogo.test'
const nada = () => undefined
const vista = {
  items: productosDemo,
  total: 3,
  pagina: 1,
  paginas: 1,
  cargando: false,
  categorias: categoriasDemo,
  categoriaId: '',
  elegirCategoria: nada,
  irAPagina: nada,
}

describe('ListadoCatalogo', () => {
  it('muestra los productos y categorías del caché de React Query', () => {
    const cliente = new QueryClient()
    cliente.setQueryData(
      ['catalogo', ORIGEN, { categoriaId: '', pagina: 1, tamano: 12 }],
      {
        items: productosDemo,
        total: 3,
      },
    )
    cliente.setQueryData(['categorias', ORIGEN], categoriasDemo)
    const html = renderToStaticMarkup(
      <ListadoCatalogo baseUrl={ORIGEN} queryClient={cliente} alSeleccionar={nada} />,
    )
    expect(html).toContain('Teclado Mecánico RGB')
    expect(html).toContain('$49.990')
    expect(html).toContain('3 productos')
    expect(html).toContain(
      '<option value="1e2f3a4b-5c6d-4e7f-8a9b-0c1d2e3f4a5b">Accesorios</option>',
    )
    expect(html).toContain('Ver detalle')
  })

  it('muestra la carga mientras no hay datos', () => {
    const html = renderToStaticMarkup(<ListadoCatalogo baseUrl={ORIGEN} />)
    expect(html).toContain('Cargando catálogo…')
  })
})

describe('VistaListadoCatalogo', () => {
  it('muestra el error de la API', () => {
    const html = renderToStaticMarkup(
      <VistaListadoCatalogo
        {...vista}
        items={[]}
        total={0}
        error="El catálogo no está disponible"
      />,
    )
    expect(html).toContain('role="alert"')
    expect(html).not.toContain('No hay productos disponibles')
  })

  it('avisa cuando no hay productos', () => {
    const html = renderToStaticMarkup(
      <VistaListadoCatalogo {...vista} items={[]} total={0} />,
    )
    expect(html).toContain('No hay productos disponibles.')
    expect(html).toContain('0 productos')
  })

  it('pagina cuando hay más de una página', () => {
    const html = renderToStaticMarkup(
      <VistaListadoCatalogo {...vista} total={1} pagina={2} paginas={3} />,
    )
    expect(html).toContain('Página 2 de 3')
    expect(html).toContain('1 producto<')
    expect(html).not.toContain('Ver detalle')
  })
})
