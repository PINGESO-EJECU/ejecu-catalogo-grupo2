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
  401: 'Inicia sesión para administrar el catálogo',
  403: 'Tu cuenta no tiene el permiso catalogo:administrar',
  404: 'El producto no existe en Productos, no se puede vender o no está en el catálogo',
  409: 'El producto ya está en el catálogo',
  422: 'El identificador del producto no es válido',
  503: 'Productos o Stock no responden; intenta de nuevo',
}

function cliente({ baseUrl, token }: Conexion) {
  return createClient<paths>({
    baseUrl,
    credentials: 'include',
    headers: token ? { Authorization: `Bearer ${token}` } : undefined,
  })
}

function revisar(response: Response, accion: string) {
  if (!response.ok) throw new Error(mensajes[response.status] ?? `No se pudo ${accion}`)
}

/** Productos visibles y vendibles, los que puede ocultar o quitar el administrador. */
export async function consultarPublicados(
  conexion: Conexion,
  signal?: AbortSignal,
): Promise<ItemCatalogo[]> {
  const { data, response } = await cliente(conexion).GET('/api/catalogo', {
    params: { query: { tamano: 100 } },
    signal,
  })
  revisar(response, 'consultar el catálogo')
  return data ?? []
}

export async function publicarProducto(
  conexion: Conexion,
  productoId: string,
  visible: boolean,
): Promise<ItemCatalogo> {
  const { data, response } = await cliente(conexion).POST('/api/catalogo', {
    body: { producto_id: productoId, visible },
  })
  revisar(response, 'publicar el producto')
  return data as ItemCatalogo
}

export async function cambiarVisibilidad(
  conexion: Conexion,
  productoId: string,
  visible: boolean,
): Promise<void> {
  const { response } = await cliente(conexion).PATCH('/api/catalogo/{id}', {
    params: { path: { id: productoId } },
    body: { visible },
  })
  revisar(response, 'cambiar la visibilidad')
}

export async function quitarProducto(
  conexion: Conexion,
  productoId: string,
): Promise<void> {
  const { response } = await cliente(conexion).DELETE('/api/catalogo/{id}', {
    params: { path: { id: productoId } },
  })
  revisar(response, 'quitar el producto')
}
