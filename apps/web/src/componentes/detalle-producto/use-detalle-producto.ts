import { useQuery } from '@tanstack/react-query'
import { consultarProducto, type Conexion } from './detalle-producto.api'

export function useDetalleProducto(conexion: Conexion, productoId: string) {
  const consulta = useQuery({
    queryKey: ['catalogo', conexion.baseUrl, 'detalle', productoId],
    queryFn: ({ signal }) => consultarProducto(conexion, productoId, signal),
    enabled: productoId !== '',
    retry: false,
  })
  return {
    producto: consulta.data,
    cargando: consulta.isPending && productoId !== '',
    error: consulta.error?.message,
  }
}
