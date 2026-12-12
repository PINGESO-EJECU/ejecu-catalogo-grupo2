import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import {
  consultarCatalogo,
  consultarCategorias,
  type Conexion,
} from './listado-catalogo.api'

export function useListadoCatalogo(
  conexion: Conexion,
  tamano: number,
  categoriaInicial = '',
) {
  const [categoriaId, cambiarCategoria] = useState(categoriaInicial)
  const [pagina, cambiarPagina] = useState(1)

  const catalogo = useQuery({
    queryKey: ['catalogo', conexion.baseUrl, { categoriaId, pagina, tamano }],
    queryFn: ({ signal }) =>
      consultarCatalogo(conexion, { categoriaId, pagina, tamano }, signal),
    placeholderData: keepPreviousData,
  })
  const categorias = useQuery({
    queryKey: ['categorias', conexion.baseUrl],
    queryFn: ({ signal }) => consultarCategorias(conexion, signal),
  })

  const total = catalogo.data?.total ?? 0
  const paginas = Math.max(1, Math.ceil(total / tamano))
  return {
    items: catalogo.data?.items ?? [],
    total,
    pagina,
    paginas,
    cargando: catalogo.isPending,
    error: catalogo.error?.message,
    categorias: categorias.data ?? [],
    categoriaId,
    elegirCategoria: (id: string) => {
      cambiarCategoria(id)
      cambiarPagina(1)
    },
    irAPagina: (numero: number) => cambiarPagina(Math.min(Math.max(1, numero), paginas)),
  }
}
