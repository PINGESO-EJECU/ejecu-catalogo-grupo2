-- +goose Up
-- Catálogo propio del servicio. Los montos van en pesos chilenos (CLP), sin decimales.
CREATE TABLE categorias (
 id uuid PRIMARY KEY,
 nombre text NOT NULL UNIQUE CHECK (btrim(nombre) <> ''),
 creado_en timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE items_catalogo (
 id uuid PRIMARY KEY,
 sku text NOT NULL UNIQUE CHECK (btrim(sku) <> ''),
 nombre text NOT NULL CHECK (btrim(nombre) <> ''),
 descripcion text NOT NULL DEFAULT '',
 categoria_id uuid NOT NULL REFERENCES categorias (id),
 precio bigint NOT NULL CHECK (precio > 0),
 permite_venta boolean NOT NULL DEFAULT true,
 creado_en timestamptz NOT NULL DEFAULT now(),
 actualizado_en timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX items_catalogo_categoria_id_idx ON items_catalogo (categoria_id);

-- +goose Down
DROP TABLE items_catalogo;
DROP TABLE categorias;
