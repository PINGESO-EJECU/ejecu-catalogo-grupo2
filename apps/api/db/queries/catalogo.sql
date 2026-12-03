-- name: PublicarProducto :one
INSERT INTO items_catalogo (producto_id, visible)
VALUES ($1, $2)
RETURNING producto_id, visible, creado_en, actualizado_en;

-- name: ListarVisibles :many
SELECT producto_id
FROM items_catalogo
WHERE visible
ORDER BY creado_en, producto_id;

-- name: ObtenerPublicacion :one
SELECT producto_id, visible, creado_en, actualizado_en
FROM items_catalogo
WHERE producto_id = $1;

-- name: ActualizarVisibilidad :execrows
UPDATE items_catalogo
SET visible = $2, actualizado_en = now()
WHERE producto_id = $1;

-- name: EliminarPublicacion :execrows
DELETE FROM items_catalogo
WHERE producto_id = $1;

-- name: VerificarEsquema :exec
SELECT 1 FROM items_catalogo LIMIT 0;