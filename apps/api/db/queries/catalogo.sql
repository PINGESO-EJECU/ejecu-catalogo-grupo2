-- name: InsertarCategoria :one
INSERT INTO categorias (id, nombre)
VALUES ($1, $2)
RETURNING id, nombre, creado_en;

-- name: ListarCategorias :many
SELECT id, nombre, creado_en
FROM categorias
ORDER BY nombre, id;

-- name: InsertarItemCatalogo :one
INSERT INTO items_catalogo (id, sku, nombre, descripcion, categoria_id, precio, permite_venta)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id, sku, nombre, descripcion, categoria_id, precio, permite_venta, creado_en, actualizado_en;

-- name: ListarItemsCatalogo :many
SELECT i.id, i.sku, i.nombre, i.descripcion, i.categoria_id, i.precio, i.permite_venta,
       i.creado_en, i.actualizado_en, c.nombre AS categoria_nombre
FROM items_catalogo i
JOIN categorias c ON c.id = i.categoria_id
WHERE (sqlc.narg('categoria_id')::uuid IS NULL OR i.categoria_id = sqlc.narg('categoria_id')::uuid)
  AND (NOT sqlc.arg('solo_vendibles')::boolean OR i.permite_venta)
ORDER BY i.nombre, i.id;

-- name: ObtenerItemCatalogo :one
SELECT i.id, i.sku, i.nombre, i.descripcion, i.categoria_id, i.precio, i.permite_venta,
       i.creado_en, i.actualizado_en, c.nombre AS categoria_nombre
FROM items_catalogo i
JOIN categorias c ON c.id = i.categoria_id
WHERE i.id = $1;

-- name: VerificarEsquema :exec
SELECT 1 FROM items_catalogo, categorias LIMIT 0;
