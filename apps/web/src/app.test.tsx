import { renderToStaticMarkup } from 'react-dom/server'
import { MemoryRouter } from 'react-router'
import { describe, expect, it } from 'vitest'
import { Aplicacion } from './app'

const en = (ruta: string) =>
  renderToStaticMarkup(
    <MemoryRouter initialEntries={[ruta]}>
      <Aplicacion />
    </MemoryRouter>,
  )

describe('app de desarrollo', () => {
  it('monta el listado en la portada', () => {
    const html = en('/')
    expect(html).toContain('Catálogo · Grupo 2')
    expect(html).toContain('aria-label="Catálogo"')
  })

  it('monta el detalle de un producto', () => {
    expect(en('/productos/3f2c9a1e-7b4d-4c8e-9a6f-1d2e3b4c5a60')).toContain(
      'Cargando producto…',
    )
  })

  it('monta la administración', () => {
    expect(en('/administracion')).toContain('aria-label="Administración del catálogo"')
  })
})
