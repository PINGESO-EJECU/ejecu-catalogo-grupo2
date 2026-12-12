import { expect, test } from '@playwright/test'

// Recorrido de los microcomponentes sobre la app de desarrollo con mocks MSW. Los
// mocks guardan el estado en memoria del navegador: cada prueba recarga la página y
// parte con los tres productos publicados.

const teclado = '3f2c9a1e-7b4d-4c8e-9a6f-1d2e3b4c5a60'
const mouse = '8a1d4e7b-2c3f-4a5b-8c9d-0e1f2a3b4c5d'
const hub = 'c5e8f1a2-9b3c-4d6e-a7f8-2b3c4d5e6f70'

test('el listado filtra por categoría y abre el detalle', async ({ page }) => {
  await page.goto('/')
  const catalogo = page.getByRole('region', { name: 'Catálogo' })
  await expect(catalogo.getByRole('heading', { level: 3 })).toHaveText([
    'Teclado Mecánico RGB',
    'Mouse Inalámbrico Ergonómico',
    'Hub USB-C 7 en 1',
  ])
  await expect(catalogo.getByText('3 productos')).toBeVisible()

  await catalogo.getByLabel('Categoría').selectOption({ label: 'Accesorios' })
  await expect(catalogo.getByRole('heading', { level: 3 })).toHaveText([
    'Hub USB-C 7 en 1',
  ])
  await expect(catalogo.getByText('1 producto', { exact: true })).toBeVisible()

  await catalogo.getByLabel('Categoría').selectOption({ label: 'Todas' })
  await catalogo.getByRole('button', { name: 'Ver detalle' }).first().click()
  await expect(page).toHaveURL(`/productos/${teclado}`)
  const ficha = page.getByRole('article')
  await expect(ficha.getByRole('heading', { name: 'Teclado Mecánico RGB' })).toBeVisible()
  await expect(ficha).toContainText('$49.990')
  await expect(ficha).toContainText('Disponible: 15 unidades')
  await expect(ficha).toContainText('Actualizado: 01-12-2026, 09:00')
})

test('un producto que no está en el catálogo muestra el aviso', async ({ page }) => {
  await page.goto('/productos/00000000-0000-4000-8000-000000000000')
  await expect(page.getByRole('alert')).toHaveText(
    'El producto no está disponible en el catálogo',
  )
})

test('administración: ocultar, quitar con confirmación, publicar y mostrar', async ({
  page,
}) => {
  await page.goto('/')
  await page.getByRole('link', { name: 'Administración' }).click()
  const admin = page.getByRole('region', { name: 'Administración del catálogo' })
  const filas = admin.locator('tbody tr')
  await expect(filas).toHaveCount(3)

  // Ocultar el mouse: sale de la tabla de visibles.
  await filas
    .filter({ hasText: 'ELEC-000002' })
    .getByRole('button', { name: 'Ocultar' })
    .click()
  await expect(admin.getByRole('status')).toHaveText('Visibilidad actualizada')
  await expect(filas).toHaveCount(2)

  // Quitar el hub: cancelar no cambia nada; confirmar lo quita.
  const filaHub = filas.filter({ hasText: 'ACC-000001' })
  await filaHub.getByRole('button', { name: 'Quitar' }).click()
  const dialogo = page.getByRole('alertdialog')
  await expect(dialogo).toContainText('Hub USB-C 7 en 1 deja de publicarse')
  await dialogo.getByRole('button', { name: 'Cancelar' }).click()
  await expect(dialogo).toBeHidden()
  await expect(filas).toHaveCount(2)
  await filaHub.getByRole('button', { name: 'Quitar' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Quitar' }).click()
  await expect(admin.getByRole('status')).toHaveText('Producto quitado del catálogo')
  await expect(filas).toHaveCount(1)

  // Publicar: valida el UUID, publica y avisa si ya estaba publicado.
  const publicar = admin.getByRole('form', { name: 'Publicar producto' })
  const campo = publicar.getByLabel('Producto (UUID en Productos)')
  await campo.fill('no-es-uuid')
  await publicar.getByRole('button', { name: 'Publicar' }).click()
  await expect(publicar).toContainText('Debe ser un UUID')
  await campo.fill(hub)
  await publicar.getByRole('button', { name: 'Publicar' }).click()
  await expect(admin.getByRole('status')).toHaveText('Producto publicado')
  await expect(filas).toHaveCount(2)
  await campo.fill(hub)
  await publicar.getByRole('button', { name: 'Publicar' }).click()
  await expect(admin.getByRole('alert')).toHaveText('El producto ya está en el catálogo')

  // Mostrar el mouse oculto.
  const mostrar = admin.getByRole('form', { name: 'Mostrar producto oculto' })
  await mostrar.getByLabel('Producto oculto (UUID)').fill(mouse)
  await mostrar.getByRole('button', { name: 'Mostrar' }).click()
  await expect(admin.getByRole('status')).toHaveText('Visibilidad actualizada')
  await expect(filas).toHaveCount(3)

  // El listado refleja los cambios (comparte el cliente de React Query).
  await page.getByRole('link', { name: 'Catálogo' }).click()
  await expect(
    page.getByRole('region', { name: 'Catálogo' }).getByRole('heading', { level: 3 }),
  ).toHaveCount(3)
})

test('administración: una versión vieja se rechaza y la lista se recarga', async ({
  page,
}) => {
  await page.goto('/administracion')
  const admin = page.getByRole('region', { name: 'Administración del catálogo' })
  const filas = admin.locator('tbody tr')
  await expect(filas).toHaveCount(3)

  // Otra persona oculta el teclado y lo vuelve a mostrar (versión 1 → 3) sin que
  // esta pantalla se entere.
  await page.evaluate(async (id) => {
    for (const [visible, version] of [
      [false, 1],
      [true, 2],
    ] as const) {
      await fetch(`/api/catalogo/${id}`, {
        method: 'PATCH',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ visible, version }),
      })
    }
  }, teclado)

  await filas
    .filter({ hasText: 'ELEC-000001' })
    .getByRole('button', { name: 'Ocultar' })
    .click()
  await expect(admin.getByRole('alert')).toContainText(
    'Otra persona cambió este producto',
  )
  await expect(filas).toHaveCount(3)

  // Con la lista recargada, el segundo intento usa la versión actual.
  await filas
    .filter({ hasText: 'ELEC-000001' })
    .getByRole('button', { name: 'Ocultar' })
    .click()
  await expect(admin.getByRole('status')).toHaveText('Visibilidad actualizada')
  await expect(filas).toHaveCount(2)
})
