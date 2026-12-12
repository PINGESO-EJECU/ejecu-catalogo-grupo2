import createClient from 'openapi-fetch'
import type { components, paths } from '../../api/schema'

export type ItemCatalogo = components['schemas']['ItemCatalogo']
export type Categoria = components['schemas']['Categoria']

export interface Conexion {
  /** Origen de la API del Catálogo, sin `/` final. Vacío para el mismo origen. */
  baseUrl: string
  /** JWT para `Authorization: Bearer`. Sin token, viaja la cookie `sesion`. */
  token?: string
}

export interface PaginaCatalogo {
  items: ItemCatalogo[]
  total: number
}

export interface ConsultaCatalogo {
  categoriaId?: string
  pagina: number
  tamano: number
}

const mensajes: Record<number, string> = {
  401: 'Inicia sesión para ver el catálogo',
  403: 'No tienes permiso para ver el catálogo',
  503: 'El catálogo no está disponible en este momento',
}

function cliente({ baseUrl, token }: Conexion) {
  return createClient<paths>({
    baseUrl,
    credentials: 'include',
    headers: token ? { Authorization: `Bearer ${token}` } : undefined,
  })
}

function error(estado: number): Error {
  return new Error(mensajes[estado] ?? 'No se pudo consultar el catálogo')
}

export async function consultarCatalogo(
  conexion: Conexion,
  { categoriaId, pagina, tamano }: ConsultaCatalogo,
  signal?: AbortSignal,
): Promise<PaginaCatalogo> {
  const { data, response } = await cliente(conexion).GET('/api/catalogo', {
    params: { query: { categoria_id: categoriaId || undefined, pagina, tamano } },
    signal,
  })
  if (!response.ok) throw error(response.status)
  const items = data ?? []
  const total = Number(response.headers.get('X-Total-Count') ?? items.length)
  return { items, total }
}

export async function consultarCategorias(
  conexion: Conexion,
  signal?: AbortSignal,
): Promise<Categoria[]> {
  const { data, response } = await cliente(conexion).GET('/api/categorias', { signal })
  if (!response.ok) throw error(response.status)
  return data ?? []
}
