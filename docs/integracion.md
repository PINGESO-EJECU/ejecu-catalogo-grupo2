# Integración con Identidad, Productos y Stock

Cómo conectar el Catálogo con los servicios reales de los otros grupos y cómo comprobar que
todo funciona. Para desarrollar sin ellos, el perfil `dev` de `docker-compose.yaml` trae
servicios falsos (`identidad-dev`, `productos-mock` y `stock-mock`).

| Servicio  | Grupo | Repositorio                                   | Qué usa el Catálogo                                                           |
| --------- | ----- | --------------------------------------------- | ----------------------------------------------------------------------------- |
| Identidad | 6     | `PINGESO-EJECU/ejecu-microservicio-BT-grupo6` | JWKS (`/.well-known/jwks.json`) para validar el JWT de la cookie `sesion`     |
| Productos | 3     | `PINGESO-EJECU/ejecu-productos`               | `GET /api/productos`, `GET /api/productos/{id}`, `GET /api/categorias`        |
| Stock     | 8     | `PINGESO-EJECU/stock_pingeso`                 | `GET /api/v1/existencias` (listado paginado) y `GET /api/v1/existencias/{id}` |

## Lo que se acordó con Identidad

- Emisor (`iss`): `base-tecnica-grupo6`. Firma EdDSA (Ed25519) con JWKS.
- Permisos del Catálogo (migración `00006_permisos_catalogo.sql` de Identidad):
  `administrador` tiene `catalogo:operar` y `catalogo:administrar`; `operador` tiene
  `catalogo:operar`. `auditor` e `invitado` no tienen permisos del Catálogo (403).
- El Catálogo reenvía el mismo token a Stock, que exige `stock:consultar`. Los roles
  `administrador`, `operador` y `auditor` lo tienen.
- **Audiencia:** el Catálogo exige `catalogo` en `aud` y Stock exige `stock`. Como el mismo
  token pasa por los dos, Identidad debe levantarse con `JWT_AUDIENCES=stock,catalogo`. Con
  el valor por defecto (`stock`, o vacío), el Catálogo responde 401 a todo.

## Misma máquina

Los cuatro servicios se unen a la red Docker `pingeso-integracion`, que es la que usa
Identidad en su `docker-compose.integracion.yaml`. Dentro de esa red cada uno tiene un
alias: `identidad`, `productos`, `stock` y `catalogo`, todos en el puerto 8080.

1. Crear la red (una sola vez):

   ```sh
   docker network create pingeso-integracion
   ```

2. Identidad, desde su repositorio, con la audiencia de los dos servicios:

   ```sh
   JWT_AUDIENCES=stock,catalogo docker compose -f docker-compose.yaml -f docker-compose.integracion.yaml --profile dev up -d --build
   ```

3. Productos y Stock, desde sus repositorios, como indica cada uno. Luego se conectan a la
   red con su alias (los nombres de contenedor salen de `docker ps`):

   ```sh
   docker network connect --alias productos pingeso-integracion ejecu-productos-backend-1
   docker network connect --alias stock pingeso-integracion stock-grupo-8-backend-1
   ```

   En el `.env` de Stock: `AUTH_JWKS_URL=http://identidad:8080/.well-known/jwks.json`,
   `AUTH_ISSUER=base-tecnica-grupo6` y `AUTH_AUDIENCE=stock`.

4. El Catálogo, sin el perfil `dev` para no levantar los servicios falsos:

   ```sh
   docker compose -f docker-compose.yaml -f docker-compose.integracion.yaml up -d --build
   ```

   `docker-compose.integracion.yaml` reemplaza `AUTH_JWKS_URL`, `AUTH_ISSUER`,
   `AUTH_AUDIENCE`, `PRODUCTOS_URL` y `STOCK_URL` del `.env` por los de la red.

## Otras máquinas

Cada grupo expone su servicio con un túnel HTTPS (Identidad ya tiene el perfil `tunel`, que
solo deja pasar JWKS, sesiones, salud y contrato). Las URL van en el `.env` del Catálogo y
tienen prioridad sobre las de la red:

```sh
INTEGRACION_AUTH_JWKS_URL=https://<tunel-identidad>.trycloudflare.com/.well-known/jwks.json
INTEGRACION_PRODUCTOS_URL=https://<tunel-productos>.trycloudflare.com
INTEGRACION_STOCK_URL=https://<tunel-stock>.trycloudflare.com
```

La URL de un túnel rápido cambia cada vez que se recrea su contenedor.

## Prueba conjunta

`scripts/probar-integracion.mjs` inicia sesión en Identidad, revisa el JWT (`iss`, `aud` y
permisos) y consulta el Catálogo, que a su vez llama a Productos y Stock:

```sh
CORREO=operador@base-tecnica.test CLAVE=<clave de demo> node scripts/probar-integracion.mjs
```

Con una cuenta administradora y `PRODUCTO_ID=<uuid>` también publica ese producto en el
catálogo. Para que aparezca en `GET /api/catalogo`, el producto debe existir en Productos
con `permite_venta` y `precio_venta`, y tener stock mayor a 0 en Stock. Variables
opcionales: `IDENTIDAD_URL` (por defecto `http://127.0.0.1:5161`) y `CATALOGO_URL`
(`http://127.0.0.1:5121`).

Resultado esperado:

```text
OK    Identidad: POST /api/sesiones
OK    JWT: iss = base-tecnica-grupo6
OK    JWT: aud incluye catalogo
OK    JWT: aud incluye stock (el Catálogo reenvía el token a Stock)
OK    JWT: permiso catalogo:operar
OK    JWT: permiso stock:consultar
OK    Catálogo: /readyz
OK    Catálogo → Productos: GET /api/categorias (2 categorías)
OK    Catálogo → Productos y Stock: GET /api/catalogo (1 productos vendibles)
      BEB-000001  Café molido 1 kg  $15990  stock 25
```

Esta salida es de una prueba con los binarios reales de los cuatro servicios (Identidad en
`2c5bd95`, Productos en `faf4642` y Stock en `c47183d`). Con `JWT_AUDIENCES=stock`, el
script marca `aud incluye catalogo` como FALLA y el Catálogo responde 401.

## Si algo falla

| Síntoma                                      | Causa probable                                                                |
| -------------------------------------------- | ----------------------------------------------------------------------------- |
| 401 en todo el Catálogo                      | `aud` sin `catalogo`, `AUTH_ISSUER` distinto o JWKS inalcanzable              |
| 403 en `GET /api/catalogo`                   | La cuenta no tiene `catalogo:operar` (roles `auditor` o `invitado`)           |
| 403 o 401 en el catálogo con el token válido | Stock rechazó el token: falta `stock` en `aud` o el permiso `stock:consultar` |
| 503 en `GET /api/catalogo`                   | Productos o Stock no responden en 5 s: revisar la red o la URL del túnel      |
| `GET /api/catalogo` responde `[]`            | No hay productos publicados, o los publicados no tienen stock o precio        |
| `POST /api/catalogo` responde 404            | El producto no existe en Productos o no se puede vender                       |
