import type { components } from '../api/schema'

export type ItemCatalogo = components['schemas']['ItemCatalogo']
export type Categoria = components['schemas']['Categoria']
export type ProductoDisponible = components['schemas']['ProductoDisponible']

// Datos de demo con la forma del contrato (contracts/openapi.yaml). Son los mismos
// productos que sirven scripts/productos-demo.mjs y scripts/stock-demo.mjs.
export const categoriasDemo: Categoria[] = [
  { id: '6b7c8d9e-0f1a-4b2c-9d3e-4f5a6b7c8d9e', nombre: 'Periféricos' },
  { id: '1e2f3a4b-5c6d-4e7f-8a9b-0c1d2e3f4a5b', nombre: 'Accesorios' },
]

const item = (
  id: string,
  sku: string,
  nombre: string,
  descripcion: string,
  categoria: Categoria,
  precio: number,
  stock: number,
): ItemCatalogo => ({
  id,
  sku,
  nombre,
  descripcion,
  categoria_ids: [categoria.id],
  categoria: categoria.nombre,
  imagen_url: null,
  imagen_alt: null,
  precio,
  moneda: 'CLP',
  stock,
  disponible: stock > 0,
  visible: true,
  actualizado_en: '2026-12-01T12:00:00Z',
  version: 1,
})

export const productosDemo: ItemCatalogo[] = [
  item(
    '3f2c9a1e-7b4d-4c8e-9a6f-1d2e3b4c5a60',
    'ELEC-000001',
    'Teclado Mecánico RGB',
    'Teclado retroiluminado con switches táctiles y conexión USB-C',
    categoriasDemo[0],
    49990,
    15,
  ),
  item(
    '8a1d4e7b-2c3f-4a5b-8c9d-0e1f2a3b4c5d',
    'ELEC-000002',
    'Mouse Inalámbrico Ergonómico',
    'Sensor óptico de alta precisión con conectividad Bluetooth',
    categoriasDemo[0],
    29990,
    32,
  ),
  item(
    'c5e8f1a2-9b3c-4d6e-a7f8-2b3c4d5e6f70',
    'ACC-000001',
    'Hub USB-C 7 en 1',
    'Adaptador multipuerto con HDMI 4K y puertos USB 3.0',
    categoriasDemo[1],
    21990,
    8,
  ),
]

export const productosDisponiblesDemo: ProductoDisponible[] = [
  {
    id: '11111111-1111-1111-1111-111111111111',
    sku: 'ELEC-000010',
    nombre: 'Audífonos Over-Ear',
    precio: 39990,
  },
  {
    id: '22222222-2222-2222-2222-222222222222',
    sku: 'ACC-000002',
    nombre: 'Soporte para Notebook',
    precio: 14990,
  },
]
