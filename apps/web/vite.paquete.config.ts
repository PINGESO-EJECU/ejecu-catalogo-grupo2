import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// Build del paquete npm de microcomponentes (DAS, sección 3): solo src/index.ts, sin
// la app de desarrollo ni los mocks. React, React DOM y React Query quedan como
// peerDependencies para que la app que compone comparta una sola instancia.
const externas = [
  'react',
  'react-dom',
  'react/jsx-runtime',
  '@tanstack/react-query',
  'openapi-fetch',
  'react-hook-form',
  /^@base-ui\/react/,
]

export default defineConfig({
  plugins: [react()],
  publicDir: false,
  build: {
    outDir: 'paquete',
    emptyOutDir: true,
    sourcemap: true,
    lib: { entry: 'src/index.ts', formats: ['es'], fileName: () => 'catalogo-ui.js' },
    rolldownOptions: { external: externas },
  },
})
