Migraciones goose: up, down a 0 y up de nuevo sin errores
Store: 2 categorías y 4 ítems insertados
Store: 8 inserciones simultáneas del mismo SKU: 1 aceptada, 7 rechazadas por duplicado
Store: ítem con precio 0 rechazado: dato inválido
Store: ítem con SKU vacío rechazado: dato inválido
Store: ítem con categoría inexistente rechazado: categoría inexistente
Store: ítem con id repetido rechazado: registro duplicado
Store: ítem con id no UUID rechazado: dato inválido
Store: categoría con nombre repetido rechazada: registro duplicado
Store: id inexistente: producto no encontrado en el catálogo
Store: catálogo con 5 ítems, 3 con permite_venta
/healthz: 200
/readyz: 200
/api/estado: 200
/api/docs: 200
/api/catalogo: 200, 3 productos vendibles
/api/catalogo?pagina=2&tamano=2: 200, 1 de 3 productos
/api/catalogo?categoria=Periféricos: 200, 2 productos
/api/catalogo?categoria_id={id}: 200, 1 productos
/api/catalogo?categoria=Inexistente: 200, lista vacía
/api/catalogo/{id} existente: 200
/api/catalogo/{id} no vendible: 404 problem+json
/api/catalogo/{id} inexistente: 404 problem+json
/api/catalogo/{id} no UUID: 422 problem+json
/api/categorias: 200, 2 categorías
Reenvío a Stock: Bearer y X-Request-Id propagados
prod /api/docs: 404
prod /api/openapi.yaml: 404
Configuración incompleta (sin DATABASE_URL): código 1
Stock no disponible: 503 problem+json
PostgreSQL sin migraciones: /readyz 503
PostgreSQL no disponible: /readyz 503
