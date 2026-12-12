# Publicación

Cómo se publican las imágenes, el paquete de microcomponentes y las releases del Catálogo
(DAS, sección 8). Todo sale del pipeline: nada se construye ni se sube a mano.

## Qué se publica

| Artefacto                            | Dónde                                                   | Cuándo                         |
| ------------------------------------ | ------------------------------------------------------- | ------------------------------ |
| Imagen `api`                         | `ghcr.io/pingeso-ejecu/ejecu-catalogo-grupo2-api`       | Cada push a `main` (SHA corto) |
| Imagen `migrate`                     | `ghcr.io/pingeso-ejecu/ejecu-catalogo-grupo2-migrate`   | Cada push a `main` (SHA corto) |
| Firma de las imágenes                | Cosign sin llaves, guardada junto a la imagen en GHCR   | Cada push a `main`             |
| Etiqueta de versión `X.Y.Z`          | Las mismas imágenes, sin reconstruir                    | Al empujar el tag `vX.Y.Z`     |
| Paquete `@pingeso-ejecu/catalogo-ui` | GitHub Packages (npm)                                   | Al empujar el tag `vX.Y.Z`     |
| Release                              | GitHub Releases: `openapi.yaml`, SBOM CycloneDX y notas | Al empujar el tag `vX.Y.Z`     |

## En cada push a `main` (`ci.yml`, job `imagen`)

1. Se construyen `api:ci`, `web:ci` y `migrate:ci`.
2. Trivy escanea las tres imágenes (HIGH/CRITICAL con corrección bloquean) y Dockle revisa
   `api`.
3. Solo si todo pasó, `api` y `migrate` se etiquetan con el SHA corto del commit, se suben a
   GHCR y se firman con Cosign v3.1.4 por su digest. La firma usa el OIDC del workflow, así
   que no hay llaves que guardar. El resumen del job lista las imágenes y sus digests.

En un PR no se publica nada: el job solo construye y escanea.

## Publicar una versión (`release.yml`)

Cuando `main` tiene el pipeline en verde:

```sh
git checkout main && git pull
git tag v1.0.0
git push origin v1.0.0
```

El workflow:

1. Comprueba que el tag apunta a un commit de `main`.
2. Busca en GHCR las imágenes de ese commit (`...-api:<sha>` y `...-migrate:<sha>`) y
   verifica con Cosign que las firmó `ci.yml` desde `main`. Si no existen, falla: hay que
   esperar a que termine `ci.yml`.
3. Les agrega la etiqueta `1.0.0` sin reconstruirlas.
4. Genera el SBOM CycloneDX de cada imagen con Trivy v0.76.1.
5. Construye y publica `@pingeso-ejecu/catalogo-ui@1.0.0` en GitHub Packages. El paquete trae
   el `openapi.yaml` de esa versión y lo declara en `contratoApi` del `package.json`.
6. Crea la release `v1.0.0` con el `openapi.yaml`, los dos SBOM y las notas de cambios.

## Usar lo publicado

Imágenes (orden de arranque: primero `migrate`, después `api`):

```sh
docker pull ghcr.io/pingeso-ejecu/ejecu-catalogo-grupo2-migrate:1.0.0
docker pull ghcr.io/pingeso-ejecu/ejecu-catalogo-grupo2-api:1.0.0
cosign verify ghcr.io/pingeso-ejecu/ejecu-catalogo-grupo2-api:1.0.0 \
  --certificate-identity https://github.com/PINGESO-EJECU/ejecu-catalogo-grupo2/.github/workflows/ci.yml@refs/heads/main \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

Paquete npm, en el proyecto del grupo cliente:

```sh
# .npmrc
@pingeso-ejecu:registry=https://npm.pkg.github.com
//npm.pkg.github.com/:_authToken=${NODE_AUTH_TOKEN}
```

```sh
pnpm add @pingeso-ejecu/catalogo-ui@1.0.0 @tanstack/react-query react react-dom
```

`NODE_AUTH_TOKEN` es un token de GitHub con `read:packages` (en Actions, el
`GITHUB_TOKEN` del repositorio con acceso al paquete). Los componentes usan clases de
Tailwind 4: la app que compone agrega el paquete a su CSS con
`@source "../node_modules/@pingeso-ejecu/catalogo-ui/paquete";`. Las props de cada
componente están en el README del Catálogo.

`react`, `react-dom` y `@tanstack/react-query` son `peerDependencies` con rango `^`, para
que la app que compone use una sola instancia. Las dependencias propias del paquete van con
versión exacta.

## Configuración del repositorio

- Las imágenes y el paquete quedan con la visibilidad del repositorio. Para que otros
  repositorios de la organización los descarguen, en GitHub: paquete → Package settings →
  Manage Actions access, agregar el repositorio del grupo cliente con rol Read.
- Los workflows usan solo el `GITHUB_TOKEN`: no hay secretos nuevos que cargar.
