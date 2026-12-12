import { defineConfig } from 'vitest/config'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
export default defineConfig(({ command }) => ({
  plugins: [react(), tailwindcss()],
  // public/ solo tiene el worker de MSW: se sirve en `pnpm dev` y no va al build.
  publicDir: command === 'serve' ? 'public' : false,
  server: { proxy: { '/api': 'http://localhost:5121' } },
  test: { coverage: { provider: 'v8', reporter: ['text', 'lcov'] } },
}))
