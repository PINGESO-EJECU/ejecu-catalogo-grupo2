import { defineConfig, devices } from '@playwright/test'

// Pruebas de los microcomponentes en un navegador real, sobre la app de desarrollo
// con los mocks MSW (pnpm dev). No necesitan la API ni PostgreSQL.
// PLAYWRIGHT_CHROME permite usar un Chrome ya instalado en vez del de Playwright.
const puerto = 5179

export default defineConfig({
  testDir: 'e2e',
  testMatch: '**/*.e2e.ts',
  fullyParallel: false,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? [['list'], ['html', { open: 'never' }]] : 'list',
  use: {
    baseURL: `http://127.0.0.1:${puerto}`,
    locale: 'es-CL',
    timezoneId: 'America/Santiago',
    trace: 'retain-on-failure',
  },
  projects: [
    {
      name: 'chromium',
      use: {
        ...devices['Desktop Chrome'],
        launchOptions: process.env.PLAYWRIGHT_CHROME
          ? { executablePath: process.env.PLAYWRIGHT_CHROME }
          : {},
      },
    },
  ],
  webServer: {
    command: `vite --host 127.0.0.1 --port ${puerto} --strictPort`,
    url: `http://127.0.0.1:${puerto}`,
    reuseExistingServer: !process.env.CI,
    timeout: 60_000,
  },
})
