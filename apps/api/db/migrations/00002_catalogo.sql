-- +goose Up
-- Publicaciones del catálogo. Los datos del producto (SKU, nombre, precio,
-- categorías) son del Servicio de Productos y se piden por su API: aquí solo
-- se guarda qué producto publica el catálogo y si está visible.
CREATE TABLE items_catalogo (
 producto_id uuid PRIMARY KEY,
 visible boolean NOT NULL DEFAULT true,
 creado_en timestamptz NOT NULL DEFAULT now(),
 actualizado_en timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE items_catalogo;
