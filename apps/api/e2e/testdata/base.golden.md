Migraciones goose: up, down a 0 y up de nuevo sin errores
/healthz: 200
/readyz: 200
/api/estado: 200
/api/docs: 200
GET /api/catalogo sin token: 401 problem+json
GET /api/catalogo con token expirado: 401 problem+json
GET /api/catalogo perfil operacion: 200
POST /api/catalogo perfil operacion: 403 problem+json
GET /api/catalogo perfil sin-permisos: 403 problem+json
/api/catalogo sin publicaciones: 200, lista vacía
POST /api/catalogo: 201
POST /api/catalogo sin visible: 201
8 POST simultáneos del mismo producto: 1 con 201, 7 con 409 problem+json
POST /api/catalogo producto ya publicado: 409 problem+json
POST /api/catalogo producto inexistente: 404 problem+json
POST /api/catalogo producto_id no UUID: 422 problem+json
POST /api/catalogo precio (dato de Productos): 422 problem+json
Columnas propias del catálogo: auditoria.id, auditoria.actor, auditoria.accion, auditoria.fecha, items_catalogo.producto_id, items_catalogo.visible, items_catalogo.creado_en, items_catalogo.actualizado_en, items_catalogo.version
items_catalogo: 3 publicaciones, 3 visibles
auditoria: a0000000-0000-4000-8000-000000000001 | catalogo.publicar producto_id=3f2c9a1e-7b4d-4c8e-9a6f-1d2e3b4c5a60 visible=true
auditoria: a0000000-0000-4000-8000-000000000001 | catalogo.publicar producto_id=8a1d4e7b-2c3f-4a5b-8c9d-0e1f2a3b4c5d visible=true
auditoria: a0000000-0000-4000-8000-000000000001 | catalogo.publicar producto_id=c5e8f1a2-9b3c-4d6e-a7f8-2b3c4d5e6f70 visible=true
/api/catalogo: 200, 3 productos vendibles
/api/catalogo?pagina=2&tamano=2: 200, 1 de 3 productos
/api/catalogo?categoria=Periféricos: 200, 2 productos
/api/catalogo?categoria_id={id}: 200, 1 productos
/api/catalogo?categoria=Inexistente: 200, lista vacía
/api/catalogo/{id} existente: 200
/api/catalogo/{id} inexistente: 404 problem+json
/api/catalogo/{id} no UUID: 422 problem+json
/api/categorias: 200, 2 categorías
Listado de Stock: 2 páginas de 100 para encontrar los 3 productos, sin consultas por producto
Reenvío a Stock: Bearer y X-Request-Id propagados
PATCH /api/catalogo/{id} ocultar: 200
/api/catalogo?incluir_ocultos=true: 200, 3 productos
PATCH /api/catalogo/{id} mostrar: 200
8 PATCH simultáneos con la misma versión: 1 con 200, 7 con 409 problem+json
PATCH /api/catalogo/{id} con versión vieja: 409 problem+json
Versión después de un cambio aceptado: +1
PATCH /api/catalogo/{id} inexistente: 404 problem+json
PATCH /api/catalogo/{id} no UUID: 422 problem+json
DELETE /api/catalogo/{id}: 204
/api/catalogo/disponibles: 200, 1 disponible
DELETE /api/catalogo/{id} inexistente: 404 problem+json
DELETE /api/catalogo/{id} no UUID: 422 problem+json
Reenvío a Productos: Bearer y X-Request-Id propagados
prod /api/docs: 404
prod /api/openapi.yaml: 404
Configuración incompleta (sin DATABASE_URL): código 1
Stock no disponible: 503 problem+json
Productos no disponible: 503 problem+json
PostgreSQL sin migraciones: /readyz 503
PostgreSQL no disponible: /readyz 503
Seed de desarrollo aplicado dos veces: 3 publicaciones visibles, sin duplicados
