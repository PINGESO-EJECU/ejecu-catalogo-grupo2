import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { useState } from 'react'
import type { Categoria, Conexion, ItemCatalogo } from './listado-catalogo.api'
import { useListadoCatalogo } from './use-listado-catalogo'

export interface ListadoCatalogoProps extends Conexion {
  /** Productos por página (máximo 100). */
  tamano?: number
  /** Categoría elegida al abrir. */
  categoriaId?: string
  /** Se llama al elegir un producto, por ejemplo para abrir su detalle. */
  alSeleccionar?: (id: string) => void
  /** Cliente de React Query de la app que compone; si no se da, se crea uno propio. */
  queryClient?: QueryClient
}

/** Productos publicados y vendibles del catálogo, con filtro por categoría y paginación. */
export function ListadoCatalogo({ queryClient, ...props }: ListadoCatalogoProps) {
  const [cliente] = useState(() => queryClient ?? new QueryClient())
  return (
    <QueryClientProvider client={cliente}>
      <ListadoConDatos {...props} />
    </QueryClientProvider>
  )
}

function ListadoConDatos({
  baseUrl,
  token,
  tamano = 12,
  categoriaId,
  alSeleccionar,
}: Omit<ListadoCatalogoProps, 'queryClient'>) {
  const estado = useListadoCatalogo({ baseUrl, token }, tamano, categoriaId)
  return <VistaListadoCatalogo {...estado} alSeleccionar={alSeleccionar} />
}

export interface VistaListadoCatalogoProps {
  items: ItemCatalogo[]
  total: number
  pagina: number
  paginas: number
  cargando: boolean
  error?: string
  categorias: Categoria[]
  categoriaId: string
  elegirCategoria: (id: string) => void
  irAPagina: (pagina: number) => void
  alSeleccionar?: (id: string) => void
}

const pesos = new Intl.NumberFormat('es-CL', { style: 'currency', currency: 'CLP' })

export function VistaListadoCatalogo(props: VistaListadoCatalogoProps) {
  const { items, total, pagina, paginas, cargando, error, categorias } = props
  return (
    <section aria-label="Catálogo" className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <label className="flex items-center gap-2 text-sm">
          Categoría
          <select
            className="rounded-md border border-gray-300 px-2 py-1"
            value={props.categoriaId}
            onChange={(e) => props.elegirCategoria(e.target.value)}
          >
            <option value="">Todas</option>
            {categorias.map((c) => (
              <option key={c.id} value={c.id}>
                {c.nombre}
              </option>
            ))}
          </select>
        </label>
        <p className="text-sm text-gray-600" aria-live="polite">
          {total} {total === 1 ? 'producto' : 'productos'}
        </p>
      </div>

      {error && (
        <p role="alert" className="rounded-md bg-red-50 p-3 text-red-700">
          {error}
        </p>
      )}
      {cargando && <p role="status">Cargando catálogo…</p>}
      {!cargando && !error && items.length === 0 && (
        <p role="status">No hay productos disponibles.</p>
      )}

      <ul className="grid grid-cols-[repeat(auto-fill,minmax(14rem,1fr))] gap-4">
        {items.map((item) => (
          <li key={item.id} className="rounded-lg border border-gray-200 p-4 shadow-sm">
            <p className="text-xs text-gray-500">{item.sku}</p>
            <h3 className="font-semibold">{item.nombre}</h3>
            <p className="text-lg">{pesos.format(item.precio)}</p>
            <p className="text-sm text-gray-600">Stock: {item.stock}</p>
            {props.alSeleccionar && (
              <button
                type="button"
                className="mt-2 text-sm text-blue-700 underline"
                onClick={() => props.alSeleccionar?.(item.id)}
              >
                Ver detalle
              </button>
            )}
          </li>
        ))}
      </ul>

      {paginas > 1 && (
        <nav aria-label="Páginas" className="flex items-center gap-2 text-sm">
          <button
            type="button"
            disabled={pagina <= 1}
            onClick={() => props.irAPagina(pagina - 1)}
          >
            Anterior
          </button>
          <span>
            Página {pagina} de {paginas}
          </span>
          <button
            type="button"
            disabled={pagina >= paginas}
            onClick={() => props.irAPagina(pagina + 1)}
          >
            Siguiente
          </button>
        </nav>
      )}
    </section>
  )
}
