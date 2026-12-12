import { setupServer } from 'msw/node'
import { afterAll, afterEach, beforeAll } from 'vitest'
import { handlers, reiniciarMocks } from './handlers'

export const ORIGEN = 'http://catalogo.test'

// Levanta MSW en Node para las pruebas de los *.api.ts, con los mismos handlers de
// la app de desarrollo. Cada prueba parte con los tres productos publicados.
export function usarServidorPrueba() {
  const servidor = setupServer(...handlers)
  beforeAll(() => servidor.listen({ onUnhandledRequest: 'error' }))
  afterEach(() => {
    servidor.resetHandlers()
    reiniciarMocks()
  })
  afterAll(() => servidor.close())
  return servidor
}
