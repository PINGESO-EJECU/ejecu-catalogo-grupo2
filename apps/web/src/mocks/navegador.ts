import { setupWorker } from 'msw/browser'
import { handlers } from './handlers'

// Worker de MSW para la app de desarrollo (`pnpm dev`). No se incluye en el paquete
// de microcomponentes.
export const worker = setupWorker(...handlers)
