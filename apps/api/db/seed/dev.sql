-- Datos de demo del perfil dev (servicio `seed` de docker-compose.yaml). Publica en el
-- catálogo los tres productos que sirven productos-mock y stock-mock
-- (scripts/productos-demo.mjs y scripts/stock-demo.mjs). Es repetible: no duplica
-- publicaciones ni cambia las que ya existen. No se usa fuera de desarrollo.
INSERT INTO items_catalogo (producto_id, visible)
VALUES
    ('3f2c9a1e-7b4d-4c8e-9a6f-1d2e3b4c5a60', true), -- Teclado Mecánico RGB
    ('8a1d4e7b-2c3f-4a5b-8c9d-0e1f2a3b4c5d', true), -- Mouse Inalámbrico Ergonómico
    ('c5e8f1a2-9b3c-4d6e-a7f8-2b3c4d5e6f70', true)  -- Hub USB-C 7 en 1
ON CONFLICT (producto_id) DO NOTHING;
