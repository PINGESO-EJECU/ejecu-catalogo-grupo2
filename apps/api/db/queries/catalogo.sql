-- name: PublicarProducto :one
INSERT INTO items_catalogo (producto_id, visible)
VALUES ($1, $2)
RETURNING producto_id, visible, version;

-- name: ListarVisibles :many
SELECT producto_id, version
FROM items_catalogo
WHERE visible
ORDER BY creado_en, producto_id;

-- name: ObtenerPublicacion :one
SELECT producto_id, visible, version
FROM items_catalogo
WHERE producto_id = $1;

-- name: ActualizarVisibilidad :one
-- Si viene `version`, solo actualiza si coincide con la guardada. Con dos PATCH
-- simultáneos de la misma versión, el segundo espera el lock de la fila, vuelve a
-- evaluar el WHERE con la versión nueva y no actualiza nada.
UPDATE items_catalogo
SET visible = sqlc.arg(visible), version = version + 1, actualizado_en = now()
WHERE producto_id = sqlc.arg(producto_id)
  AND (sqlc.narg(version)::integer IS NULL OR version = sqlc.narg(version)::integer)
RETURNING producto_id, visible, version;

-- name: EliminarPublicacion :execrows
DELETE FROM items_catalogo
WHERE producto_id = $1;

-- name: VerificarEsquema :exec
SELECT 1 FROM items_catalogo LIMIT 0;

-- name: ListarTodas :many
SELECT producto_id, visible, version
FROM items_catalogo
ORDER BY creado_en, producto_id;