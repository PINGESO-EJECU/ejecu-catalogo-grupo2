import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { useState } from 'react'
import type { Conexion, ItemCatalogo } from './detalle-producto.api'
import { useDetalleProducto } from './use-detalle-producto'

export interface DetalleProductoProps extends Conexion {
  /** UUID del producto. */
  productoId: string
  /** Cliente de React Query de la app que compone; si no se da, se crea uno propio. */
  queryClient?: QueryClient
}

/** Ficha de un producto del catálogo con su precio y stock. */
export function DetalleProducto({ queryClient, ...props }: DetalleProductoProps) {
  const [cliente] = useState(() => queryClient ?? new QueryClient())
  return (
    <QueryClientProvider client={cliente}>
      <DetalleConDatos {...props} />
    </QueryClientProvider>
  )
}

function DetalleConDatos({
  baseUrl,
  token,
  productoId,
}: Omit<DetalleProductoProps, 'queryClient'>) {
  const estado = useDetalleProducto({ baseUrl, token }, productoId)
  return <VistaDetalleProducto {...estado} />
}

export interface VistaDetalleProductoProps {
  producto?: ItemCatalogo
  cargando: boolean
  error?: string
}

const pesos = new Intl.NumberFormat('es-CL', { style: 'currency', currency: 'CLP' })
// Siempre en hora de Santiago, aunque el navegador esté en otra zona.
const fecha = new Intl.DateTimeFormat('es-CL', {
  day: '2-digit',
  month: '2-digit',
  year: 'numeric',
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23',
  timeZone: 'America/Santiago',
})

export function VistaDetalleProducto({
  producto,
  cargando,
  error,
}: VistaDetalleProductoProps) {
  if (error) {
    return (
      <p role="alert" className="rounded-md bg-red-50 p-3 text-red-700">
        {error}
      </p>
    )
  }
  if (cargando || !producto) return <p role="status">Cargando producto…</p>
  return (
    <article className="flex flex-col gap-2 rounded-lg border border-gray-200 p-6">
      <p className="text-xs text-gray-500">{producto.sku}</p>
      <h2 className="text-xl font-semibold">{producto.nombre}</h2>
      <p>{producto.descripcion}</p>
      <p className="text-2xl">{pesos.format(producto.precio)}</p>
      <p className={producto.disponible ? 'text-green-700' : 'text-gray-500'}>
        {producto.disponible ? `Disponible: ${producto.stock} unidades` : 'Sin stock'}
      </p>
      <p className="text-xs text-gray-500">
        Actualizado: {fecha.format(new Date(producto.actualizado_en))}
      </p>
    </article>
  )
}
