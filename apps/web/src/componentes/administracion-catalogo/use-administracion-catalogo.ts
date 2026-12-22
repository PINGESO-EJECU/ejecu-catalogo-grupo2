import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  cambiarVisibilidad,
  consultarDisponibles,
  consultarPublicados,
  publicarProducto,
  quitarProducto,
  type Conexion,
} from './administracion-catalogo.api'

export type Operacion =
  | { tipo: 'publicar'; productoId: string; visible: boolean }
  | { tipo: 'visibilidad'; productoId: string; visible: boolean; version?: number }
  | { tipo: 'quitar'; productoId: string }

const avisos: Record<Operacion['tipo'], string> = {
  publicar: 'Producto publicado',
  visibilidad: 'Visibilidad actualizada',
  quitar: 'Producto quitado del catálogo',
}

/** Llama a la API según la operación pedida. */
export function ejecutar(conexion: Conexion, op: Operacion): Promise<unknown> {
  switch (op.tipo) {
    case 'publicar':
      return publicarProducto(conexion, op.productoId, op.visible)
    case 'visibilidad':
      return cambiarVisibilidad(conexion, op.productoId, op.visible, op.version)
    case 'quitar':
      return quitarProducto(conexion, op.productoId)
  }
}

export function useAdministracionCatalogo(conexion: Conexion, alCambiar?: () => void) {
  const queryClient = useQueryClient()
  const publicados = useQuery({
    queryKey: ['catalogo', conexion.baseUrl, 'administracion'],
    queryFn: ({ signal }) => consultarPublicados(conexion, signal),
  })
  const disponibles = useQuery({
    queryKey: ['catalogo', conexion.baseUrl, 'disponibles'],
    queryFn: ({ signal }) => consultarDisponibles(conexion, signal),
  })
  const operacion = useMutation({
    mutationFn: (op: Operacion) => ejecutar(conexion, op),
    onSuccess: async () => {
      // Todas las vistas del catálogo de esta API quedan desactualizadas.
      await queryClient.invalidateQueries({ queryKey: ['catalogo', conexion.baseUrl] })
      alCambiar?.()
    },
    // Ante un 409 (versión vieja u otro conflicto) se recarga la lista para tomar
    // las versiones actuales.
    onError: () =>
      queryClient.invalidateQueries({ queryKey: ['catalogo', conexion.baseUrl] }),
  })
  return {
    publicados: publicados.data ?? [],
    disponibles: disponibles.data ?? [],
    cargando: publicados.isPending || disponibles.isPending,
    errorConsulta: publicados.error?.message ?? disponibles.error?.message,
    ocupado: operacion.isPending,
    error: operacion.error?.message,
    aviso: operacion.isSuccess ? avisos[operacion.variables.tipo] : undefined,
    publicar: (productoId: string, visible: boolean) =>
      operacion.mutateAsync({ tipo: 'publicar', productoId, visible }),
    mostrar: (productoId: string, version?: number) =>
      operacion.mutateAsync({ tipo: 'visibilidad', productoId, visible: true, version }),
    ocultar: (productoId: string, version: number) =>
      operacion.mutateAsync({ tipo: 'visibilidad', productoId, visible: false, version }),
    quitar: (productoId: string) => operacion.mutateAsync({ tipo: 'quitar', productoId }),
  }
}
