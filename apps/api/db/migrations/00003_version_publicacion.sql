-- +goose Up
-- Control de versión optimista (modo de falla 19): cada cambio de una publicación
-- sube `version`, y un PATCH que trae una versión vieja se rechaza con 409.
ALTER TABLE items_catalogo ADD COLUMN version integer NOT NULL DEFAULT 1 CHECK (version > 0);

-- +goose Down
ALTER TABLE items_catalogo DROP COLUMN version;
