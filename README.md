# Catálogo · Grupo 2

Microservicio Catálogo del grupo 2, construido con las reglas del [DAS](docs/DAS.md). Decide qué productos del Servicio de Productos (grupo 3) se publican y los muestra con el stock del Servicio de Stock (grupo 8). Incluye consulta paginada, `POST /api/catalogo` guardado en PostgreSQL, validación del JWT con permisos por operación, logs JSON por request y auditoría de los cambios.

## Requisitos

Go 1.26.11, Node 22.22.0, pnpm 10.13.1, Docker Desktop iniciado y Gitleaks 8.30.1. Las versiones se fijan exactamente; los parches de seguridad respecto al DAS original se registran en [actualizaciones de dependencias](docs/actualizaciones-dependencias.md).

## Preparación

```sh
pnpm install --frozen-lockfile
pnpm exec lefthook install
cd apps/api
go mod download
cd ../..
```

Copiar `.env.example` a `.env`, reemplazar usuario, contraseña, base y URLs. Los valores de DATABASE_URL deben coincidir con POSTGRES_USER, POSTGRES_PASSWORD y POSTGRES_DB. No subir `.env` al repositorio.

```sh
docker compose --profile dev up -d --build
```

El perfil `dev` agrega los servicios simulados que la API necesita en local: `stock-mock` (Stock falso con los productos simulados) e `identidad-dev` (JWKS y tokens de prueba). Sin ese perfil, las consultas responden 503 (Stock no responde) o 401 (no hay JWKS).

Web: http://localhost:5120. API: http://localhost:5121. Documentación: http://localhost:5121/api/docs. Los puertos 5120/5121 son provisionales: confirmar el número N del servicio con el profesor.

## Validación

```sh
pnpm verify
pnpm codegen
pnpm test:e2e:api
```

El E2E (`apps/api/e2e/`) levanta PostgreSQL con Testcontainers, o usa `TEST_DATABASE_URL`, aplica las migraciones goose en una base nueva, inicia el binario real, valida el JWT contra un JWKS falso (401 sin token, 403 sin permiso), publica productos con `POST /api/catalogo` (incluidas publicaciones simultáneas del mismo producto), revisa la tabla `auditoria` y compara el reporte con `apps/api/e2e/testdata/base.golden.md`. Para regenerar el golden: `pnpm test:e2e:api:golden`. La cobertura Go se obtiene del binario compilado con `-cover` y de la propia prueba, y la del frontend de Vitest.

`pnpm codegen` genera `contracts/openapi.yaml` y `apps/web/src/api/schema.d.ts`; ambos se commitean. `make generate` en `apps/api` genera el repositorio SQL con sqlc. La API sigue Handler → Service → Store. `/api/estado` solo informa que el servicio está arriba; no expone datos del catálogo.

## Microcomponentes

`apps/web` entrega el frontend del Catálogo como microcomponentes React (DAS, sección 3),
exportados desde `apps/web/src/index.ts` para que los compongan los grupos cliente:

| Componente               | Qué hace                                                                 | Permiso                |
| ------------------------ | ------------------------------------------------------------------------ | ---------------------- |
| `ListadoCatalogo`        | Productos vendibles, filtro por categoría y paginación (`X-Total-Count`) | `catalogo:operar`      |
| `DetalleProducto`        | Ficha de un producto con precio, stock y fecha de actualización          | `catalogo:operar`      |
| `AdministracionCatalogo` | Publicar, ocultar, volver a mostrar y quitar productos, con confirmación | `catalogo:administrar` |
| `EstadoCatalogo`         | Indica si la API responde                                                | Ninguno                |

Todos reciben por props `baseUrl` (origen de la API; vacío para el mismo origen) y,
opcionalmente, `token` (se envía como `Authorization: Bearer`; sin token viaja la cookie
`sesion`) y `queryClient` (el de React Query de la app que compone, para que un cambio en
Administración actualice el listado). `ListadoCatalogo` acepta `alSeleccionar(id)` para abrir
el detalle con el router de quien compone. Los errores de la API (401, 403, 404, 409, 503) se
muestran como mensajes para la persona.

```tsx
<ListadoCatalogo baseUrl="https://catalogo.example" alSeleccionar={(id) => navegar(`/productos/${id}`)} />
<AdministracionCatalogo baseUrl="https://catalogo.example" token={jwt} />
```

Cada uno vive en `src/componentes/<nombre>/` con la vista (`<nombre>.tsx`), el cliente
tipado con openapi-fetch (`<nombre>.api.ts`, único lugar con `fetch`) y el estado con React
Query (`use-<nombre>.ts`). Ninguno importa a otro. Los estilos son clases de Tailwind: la app
que compone debe incluir el paquete en su `@source` de Tailwind.

La app de desarrollo (`pnpm dev`, http://127.0.0.1:5173) monta los cuatro con React Router y
mocks MSW (`src/mocks/handlers.ts`), que guardan en memoria las publicaciones. Con
`VITE_MOCKS=off pnpm dev` usa la API real en `localhost:5121` por el proxy de Vite. Los
mismos handlers sirven en las pruebas (`msw/node`). El worker de MSW
(`public/mockServiceWorker.js`) solo se sirve en desarrollo y no entra al build.

Diferencias con el DAS: los componentes usan `@base-ui/react` directamente (diálogo de
confirmación) en vez de los generados por la CLI de shadcn, y aún no hay pruebas Playwright.

## Publicación

En cada push a `main`, el job `imagen` sube `api` y `migrate` a GHCR con el SHA corto y las
firma con Cosign, después de que pasan Trivy y Dockle. Un tag `vX.Y.Z` en `main` publica la
versión: reetiqueta esas imágenes sin reconstruirlas, publica
`@pingeso-ejecu/catalogo-ui` en GitHub Packages y crea la release con el `openapi.yaml` y
los SBOM CycloneDX. Detalle y uso desde otros repositorios: [publicación](docs/publicacion.md).

## Servicios externos

Catálogo combina Productos (grupo 3) y Stock (grupo 8). Sus contratos se copian sin
modificar en `contracts/externos/` y el cliente Go se genera desde ahí:

```sh
cd apps/api
make clientes
go mod tidy
```

`make clientes` crea `internal/clientes/stock/stock.gen.go` con oapi-codegen v2.8.2. No se
edita a mano: si Stock publica un contrato nuevo, se reemplaza `contracts/externos/stock.yaml`
y se vuelve a generar. El adaptador `internal/clientes/stock/fuente.go` reenvía el JWT
como `Authorization: Bearer` y el `X-Request-Id`, con timeout de 5 s.

`GET /api/catalogo` pide el stock con el listado paginado de Stock
(`GET /api/v1/existencias`, de a 100), no con una llamada por producto. Deja de paginar
apenas encuentra todos los productos pedidos, y los que Stock no lista quedan con stock 0
(no aparecen). El detalle y el `POST` siguen usando `GET /api/v1/existencias/{id}`.

`STOCK_URL` es obligatoria. Con `docker compose --profile dev up`, el servicio
`stock-mock` corre `scripts/stock-demo.mjs` en `http://stock-mock:4010`: responde como el
contrato de Stock (listado paginado y detalle), con el stock de los tres productos
simulados (teclado 15, mouse 32, hub 8). No valida credenciales. Antes se usaba Prism, pero
Prism responde el listado con el `producto_id` de ejemplo del contrato y el catálogo
salía vacío.

Productos sigue simulado (`internal/service/productos_simulados.go`) hasta tener su
contrato.

## Autenticación y autorización

La API valida el JWT de Identidad (cookie `sesion` o `Authorization: Bearer`) contra
`AUTH_JWKS_URL`, con `AUTH_ISSUER`, `AUTH_AUDIENCE` y `exp` obligatorios y firma EdDSA o
RS256 (`internal/autenticacion`). Cada operación declara su permiso en `x-permiso`:

| Endpoint                                                             | Permiso                |
| -------------------------------------------------------------------- | ---------------------- |
| `GET /api/catalogo`, `GET /api/catalogo/{id}`, `GET /api/categorias` | `catalogo:operar`      |
| `POST /api/catalogo`                                                 | `catalogo:administrar` |

Sin token o con un token inválido responde 401; con un token válido sin el permiso, 403
(ambos `application/problem+json`). Los permisos van explícitos en el claim `permisos`:
`catalogo:administrar` no implica `catalogo:operar`. `/api/estado`, `/api/docs`,
`/healthz` y `/readyz` no piden token. Si el JWKS no responde, la API arranca igual y
responde 401 hasta que vuelva. El `sub` del token queda como actor en la tabla `auditoria`.

La matriz de acceso por rol está en `apps/api/internal/api/acceso_test.go`:

```sh
cd apps/api && go test ./internal/api -run Acceso -v
```

Mientras Identidad (grupo 6) no entregue su servicio, `docker compose --profile dev up`
levanta `identidad-dev`, que firma tokens de prueba con una llave generada al arrancar.
Con los valores de `.env.example`:

```sh
TOKEN=$(curl -s "http://localhost:8090/dev/token?perfil=admin")
curl -i -H "Authorization: Bearer $TOKEN" http://localhost:5121/api/catalogo
```

Perfiles: `admin` (`catalogo:operar` y `catalogo:administrar`), `operacion` (solo
`catalogo:operar`) y `sin-permisos`. El contrato no declara `Security` en las operaciones
(oasdiff lo marca como cambio incompatible), así que en `/api/docs` el token se agrega a
mano como encabezado `Authorization`.

Pendiente con Identidad: URL del JWKS, emisor, audiencia y nombres de claims y permisos.
Al reenviar a Stock, el token del usuario trae `aud: "catalogo"` y Stock exige
`aud: "stock"`: falta acordar tokens con varias audiencias o un intercambio de token.

## Logs y auditoría

Cada request a la API deja una línea JSON en stdout (`internal/api/logs.go`):

```json
{
  "level": "INFO",
  "msg": "request",
  "servicio": "catalogo",
  "version": "dev",
  "request_id": "6928bfd9…",
  "metodo": "POST",
  "ruta": "/api/catalogo",
  "estado": 201,
  "duracion_ms": 1.2
}
```

`ruta` es la plantilla de la operación (`/api/catalogo/{id}`), no la URL con el id. También
quedan los 401 y 403. Nunca se registran encabezados, cookies, el token ni el cuerpo.
`/healthz` y `/readyz` no se registran porque son sondas. El `request_id` es el
`X-Request-Id` recibido o uno generado, y se devuelve en la respuesta y se reenvía a Stock.

Cada operación que cambia datos registra quién, qué y cuándo en la tabla `auditoria`
(`Catalogo.auditar` en el service). El actor es el `sub` del JWT y la acción sigue el
formato `catalogo.<verbo> clave=valor`, por ejemplo
`catalogo.publicar producto_id=<uuid> visible=true`. Solo se audita lo que se guardó: un
409 o un 404 no dejan registro. Si la auditoría falla, queda en el log y la operación no
se cae.

## Demo local

Con `.env` creado desde `.env.example` y `docker compose --profile dev up -d --build`:

```sh
# 1. Sin token: 401 problem+json
curl -i http://localhost:5121/api/catalogo

# 2. Perfil operacion haciendo POST: 403
TOKEN_OPERACION=$(curl -s "http://localhost:8090/dev/token?perfil=operacion")
curl -i -X POST -H "Authorization: Bearer $TOKEN_OPERACION" -H 'Content-Type: application/json' \
  -d '{"producto_id":"3f2c9a1e-7b4d-4c8e-9a6f-1d2e3b4c5a60"}' http://localhost:5121/api/catalogo

# 3. Perfil admin publicando un producto: 201
TOKEN=$(curl -s "http://localhost:8090/dev/token?perfil=admin")
curl -i -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"producto_id":"3f2c9a1e-7b4d-4c8e-9a6f-1d2e3b4c5a60"}' http://localhost:5121/api/catalogo

# 4. La línea JSON de cada request en el log de la API
docker compose logs backend | grep '"msg":"request"'

# 5. La fila en la tabla auditoria (usa el usuario y la base del contenedor)
docker compose exec postgres sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SELECT actor, accion, fecha FROM auditoria ORDER BY fecha DESC LIMIT 5"'

# 6. La matriz de acceso por rol
cd apps/api && go test ./internal/api -run Acceso -v
```

Los productos simulados son `3f2c9a1e-7b4d-4c8e-9a6f-1d2e3b4c5a60` (teclado),
`8a1d4e7b-2c3f-4a5b-8c9d-0e1f2a3b4c5d` (mouse) y `c5e8f1a2-9b3c-4d6e-a7f8-2b3c4d5e6f70`
(hub). Publicar dos veces el mismo responde 409. La primera vez que se levanta,
`identidad-dev` tarda un poco porque compila con `go run`.

## GitHub y SonarQube Cloud

El análisis corre en SonarQube Cloud (https://sonarcloud.io), organización `valecit-a`, proyecto `valecit-a_catalogo-grupo-2`. Ya no hace falta levantar SonarQube local ni el túnel: `compose.sonarqube.yaml` y `scripts/preparar-sonarqube.ps1` quedan solo como alternativa local.

El proyecto se creó a mano en una organización personal de SonarQube Cloud, como los demás grupos de `PINGESO-EJECU`: importar la organización del curso requiere ser administrador de ella en GitHub. Por eso el análisis es solo desde la CI (no hay Automatic Analysis).

Configuración, una sola vez:

1. En sonarcloud.io, en el proyecto, definir New Code (Previous version) y el Quality Gate del DAS.
2. Generar un token (My Account > Security) y cargarlo como secret `SONAR_TOKEN` en GitHub Actions y en Dependabot. El secret `SONAR_HOST_URL` ya no se usa.

La CI exige `calidad`, `seguridad` e `imagen`. Si falta `SONAR_TOKEN`, calidad queda bloqueado. El scan espera el Quality Gate y falla si queda rojo.

Después del primer push, configurar protección de `main`: PR obligatorio, al menos una aprobación de otra persona y los tres checks requeridos. No habilitar bypass para integrar PR con fallas.

## Pendientes del Hito 0

- Confirmar número del servicio, alcance y dependencias con el documento de componentes.
- Cargar SONAR_TOKEN de SonarQube Cloud en GitHub Actions Secrets y en Dependabot Secrets.
- Confirmar la clave SonarQube propuesta y definir New Code y Quality Gate.
- Agregar seed de datos de demo en el perfil `dev`.
- Acordar con Identidad (grupo 6) la URL del JWKS, el emisor, la audiencia y los nombres de claims y permisos, y reemplazar `identidad-dev`.
- Ejecutar Docker, escáneres y pipeline; guardar los enlaces de evidencia y proteger main.

Reglas completas: [DAS](docs/DAS.md). Modos de falla: [documento](docs/modos-de-falla.md).
