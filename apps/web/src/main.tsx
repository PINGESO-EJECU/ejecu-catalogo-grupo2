import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { App } from './app'
import './estilos.css'

// App de desarrollo: monta los microcomponentes. Con `pnpm dev` usa los mocks MSW
// (src/mocks/handlers.ts); con VITE_MOCKS=off usa la API real por el proxy de Vite.
// No se publica: el paquete exporta solo src/index.ts.
async function iniciar() {
  if (import.meta.env.DEV && import.meta.env.VITE_MOCKS !== 'off') {
    const { worker } = await import('./mocks/navegador')
    await worker.start({ onUnhandledRequest: 'bypass' })
  }
  createRoot(document.getElementById('root')!).render(
    <StrictMode>
      <App />
    </StrictMode>,
  )
}

void iniciar()
