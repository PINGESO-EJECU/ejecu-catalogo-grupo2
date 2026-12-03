import { execFileSync } from 'node:child_process'
import { mkdirSync, rmSync } from 'node:fs'
import { resolve } from 'node:path'

// E2E de la API (apps/api/e2e): binario real contra PostgreSQL real, con
// Testcontainers o TEST_DATABASE_URL. Junta la cobertura del binario y de la
// prueba en coverage.out para SonarQube. Con --actualizar reescribe el golden.
const cobertura = resolve('.tmp/cobertura')
rmSync(cobertura, { recursive: true, force: true })
mkdirSync(cobertura, { recursive: true })
const args = [
  'test',
  '-count=1',
  '-tags=e2e',
  '-cover',
  '-coverpkg=./...',
  '-timeout=10m',
  './e2e',
  '-args',
  `-test.gocoverdir=${cobertura}`,
]
if (process.argv.includes('--actualizar')) args.push('-actualizar')
execFileSync('go', args, {
  cwd: 'apps/api',
  stdio: 'inherit',
  env: { ...process.env, E2E_GOCOVERDIR: cobertura },
})
execFileSync(
  'go',
  ['tool', 'covdata', 'textfmt', '-i', cobertura, '-o', resolve('coverage.out')],
  { stdio: 'inherit' },
)
