import createClient from 'openapi-fetch'
import type { components, paths } from '../../api/schema'

export type ItemCatalogo = components['schemas']['ItemCatalogo']

export interface Conexion {
  /** Origen de la API del Catálogo, sin `/` final. Vacío para el mismo origen. */
  baseUrl: string
  /** JWT para `Authorization: Bearer`. Sin token, viaja la cookie `sesion`. */
  token?: string
}

const mensajes: Record<number, string> = {
  401: 'Inicia sesión para ver el producto',
  403: 'No tienes permiso para ver el producto',
  404: 'El producto no está disponible en el catálogo',
  422: 'El identificador del producto no es válido',
  503: 'El catálogo no está disponible en este momento',
}

export async function consultarProducto(
  { baseUrl, token }: Conexion,
  id: string,
  signal?: AbortSignal,
): Promise<ItemCatalogo> {
  const api = createClient<paths>({
    baseUrl,
    credentials: 'include',
    headers: token ? { Authorization: `Bearer ${token}` } : undefined,
  })
  const { data, response } = await api.GET('/api/catalogo/{id}', {
    params: { path: { id } },
    signal,
  })
  if (!response.ok || !data) {
    throw new Error(mensajes[response.status] ?? 'No se pudo consultar el producto')
  }
  return data
}
