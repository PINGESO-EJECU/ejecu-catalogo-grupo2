import { AlertDialog } from '@base-ui/react/alert-dialog'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { useState } from 'react'
import { useForm } from 'react-hook-form'
import type {
  Conexion,
  ItemCatalogo,
  ProductoDisponible,
} from './administracion-catalogo.api'
import { useAdministracionCatalogo } from './use-administracion-catalogo'

export interface AdministracionCatalogoProps extends Conexion {
  /** Se llama después de cada cambio confirmado por la API. */
  alCambiar?: () => void
  /** Cliente de React Query de la app que compone; si no se da, se crea uno propio. */
  queryClient?: QueryClient
}

/**
 * Publica, oculta, vuelve a mostrar y quita productos del catálogo. Requiere el
 * permiso `catalogo:administrar`; sin él, la API responde 403 y se muestra el aviso.
 */
export function AdministracionCatalogo({
  queryClient,
  ...props
}: AdministracionCatalogoProps) {
  const [cliente] = useState(() => queryClient ?? new QueryClient())
  return (
    <QueryClientProvider client={cliente}>
      <AdministracionConDatos {...props} />
    </QueryClientProvider>
  )
}

function AdministracionConDatos({
  baseUrl,
  token,
  alCambiar,
}: Omit<AdministracionCatalogoProps, 'queryClient'>) {
  const estado = useAdministracionCatalogo({ baseUrl, token }, alCambiar)
  return <VistaAdministracionCatalogo {...estado} />
}

export interface VistaAdministracionCatalogoProps {
  publicados: ItemCatalogo[]
  disponibles: ProductoDisponible[]
  cargando: boolean
  errorConsulta?: string
  ocupado: boolean
  error?: string
  aviso?: string
  publicar: (productoId: string, visible: boolean) => Promise<unknown>
  mostrar: (productoId: string, version?: number) => Promise<unknown>
  ocultar: (productoId: string, version: number) => Promise<unknown>
  quitar: (productoId: string) => Promise<unknown>
}

// El error ya queda en el estado de la operación y se muestra en la vista.
const ignorarError = () => undefined

interface Formulario {
  productoId: string
  visible: boolean
}

export function VistaAdministracionCatalogo(props: VistaAdministracionCatalogoProps) {
  const { publicados, disponibles, ocupado } = props
  const publicacion = useForm<Formulario>({
    defaultValues: { productoId: '', visible: true },
  })

  return (
    <section aria-label="Administración del catálogo" className="flex flex-col gap-6">
      {props.error && (
        <p role="alert" className="rounded-md bg-red-50 p-3 text-red-700">
          {props.error}
        </p>
      )}
      {props.aviso && !props.error && (
        <p role="status" className="rounded-md bg-green-50 p-3 text-green-800">
          {props.aviso}
        </p>
      )}

      <form
        aria-label="Publicar producto"
        className="flex flex-wrap items-end gap-3"
        onSubmit={publicacion.handleSubmit(({ productoId, visible }) =>
          props
            .publicar(productoId, visible)
            .then(() => publicacion.reset())
            .catch(ignorarError),
        )}
      >
        <label className="flex flex-col gap-1 text-sm">
          Producto disponible (SKU)
          <select
            className="w-80 rounded-md border border-gray-300 bg-white px-2 py-1 font-mono"
            {...publicacion.register('productoId', {
              required: 'Selecciona un producto por su SKU',
            })}
          >
            <option value="">Selecciona un SKU...</option>
            {disponibles.map((p) => (
              <option key={p.id} value={p.id}>
                {p.sku} — {p.nombre}
              </option>
            ))}
          </select>
        </label>
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" {...publicacion.register('visible')} />
          Visible
        </label>
        <button
          type="submit"
          disabled={ocupado || disponibles.length === 0}
          className="rounded-md bg-blue-700 px-3 py-1 text-white disabled:opacity-50"
        >
          Publicar
        </button>
        {publicacion.formState.errors.productoId && (
          <p className="w-full text-sm text-red-700">
            {publicacion.formState.errors.productoId.message}
          </p>
        )}
      </form>

      {props.errorConsulta && (
        <p role="alert" className="rounded-md bg-red-50 p-3 text-red-700">
          {props.errorConsulta}
        </p>
      )}
      {props.cargando && <p role="status">Cargando productos publicados…</p>}
      <table className="w-full text-left text-sm">
        <caption className="text-left font-semibold">Productos publicados</caption>
        <thead>
          <tr>
            <th>SKU</th>
            <th>Nombre</th>
            <th>Stock</th>
            <th>Estado</th>
            <th>Acciones</th>
          </tr>
        </thead>
        <tbody>
          {publicados.map((item) => (
            <tr key={item.id} className="border-t border-gray-200">
              <td className="font-mono">{item.sku}</td>
              <td>{item.nombre}</td>
              <td>{item.stock}</td>
              <td>
                <span
                  className={
                    item.visible
                      ? 'rounded bg-green-50 px-2 py-0.5 text-xs font-medium text-green-800'
                      : 'rounded bg-gray-100 px-2 py-0.5 text-xs font-medium text-gray-700'
                  }
                >
                  {item.visible ? 'Visible' : 'Oculto'}
                </span>
              </td>
              <td className="flex gap-2 py-1">
                {item.visible ? (
                  <button
                    type="button"
                    disabled={ocupado}
                    onClick={() =>
                      props.ocultar(item.id, item.version).catch(ignorarError)
                    }
                  >
                    Ocultar
                  </button>
                ) : (
                  <button
                    type="button"
                    disabled={ocupado}
                    onClick={() =>
                      props.mostrar(item.id, item.version).catch(ignorarError)
                    }
                  >
                    Mostrar
                  </button>
                )}
                <ConfirmarQuitar
                  nombre={item.nombre}
                  deshabilitado={ocupado}
                  alConfirmar={() => props.quitar(item.id).catch(ignorarError)}
                />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  )
}

function ConfirmarQuitar(props: {
  nombre: string
  deshabilitado: boolean
  alConfirmar: () => void
}) {
  return (
    <AlertDialog.Root>
      <AlertDialog.Trigger disabled={props.deshabilitado} className="text-red-700">
        Quitar
      </AlertDialog.Trigger>
      <AlertDialog.Portal>
        <AlertDialog.Backdrop className="fixed inset-0 bg-black/30" />
        <AlertDialog.Popup className="fixed top-1/2 left-1/2 w-96 -translate-x-1/2 -translate-y-1/2 rounded-lg bg-white p-6 shadow-lg">
          <AlertDialog.Title className="font-semibold">
            Quitar del catálogo
          </AlertDialog.Title>
          <AlertDialog.Description className="my-2 text-sm">
            {props.nombre} deja de publicarse. El producto sigue existiendo en Productos.
          </AlertDialog.Description>
          <div className="flex justify-end gap-2">
            <AlertDialog.Close className="rounded-md border px-3 py-1">
              Cancelar
            </AlertDialog.Close>
            <AlertDialog.Close
              className="rounded-md bg-red-700 px-3 py-1 text-white"
              onClick={props.alConfirmar}
            >
              Quitar
            </AlertDialog.Close>
          </div>
        </AlertDialog.Popup>
      </AlertDialog.Portal>
    </AlertDialog.Root>
  )
}
