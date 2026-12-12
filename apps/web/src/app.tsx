import { QueryClient } from '@tanstack/react-query'
import {
  BrowserRouter,
  NavLink,
  Route,
  Routes,
  useNavigate,
  useParams,
} from 'react-router'
import { AdministracionCatalogo } from './componentes/administracion-catalogo/administracion-catalogo'
import { DetalleProducto } from './componentes/detalle-producto/detalle-producto'
import { EstadoCatalogo } from './componentes/estado-catalogo/estado-catalogo'
import { ListadoCatalogo } from './componentes/listado-catalogo/listado-catalogo'

// Un solo cliente de React Query: así un cambio en Administración actualiza el listado.
const queryClient = new QueryClient()
// Mismo origen: el spa-server (o el proxy de Vite) reenvía /api al backend.
const baseUrl = ''

const enlace = ({ isActive }: { isActive: boolean }) =>
  isActive ? 'font-semibold underline' : 'text-blue-700'

export function App() {
  return (
    <BrowserRouter>
      <Aplicacion />
    </BrowserRouter>
  )
}

/** Encabezado, navegación y rutas; sin router propio para probarla con MemoryRouter. */
export function Aplicacion() {
  return (
    <main className="mx-auto flex max-w-5xl flex-col gap-6 p-6">
      <header className="flex flex-wrap items-center justify-between gap-2">
        <h1 className="text-2xl font-semibold">Catálogo · Grupo 2</h1>
        <EstadoCatalogo baseUrl={baseUrl} />
      </header>
      <nav className="flex gap-4">
        <NavLink to="/" end className={enlace}>
          Catálogo
        </NavLink>
        <NavLink to="/administracion" className={enlace}>
          Administración
        </NavLink>
      </nav>
      <Routes>
        <Route path="/" element={<Listado />} />
        <Route path="/productos/:id" element={<Detalle />} />
        <Route
          path="/administracion"
          element={<AdministracionCatalogo baseUrl={baseUrl} queryClient={queryClient} />}
        />
      </Routes>
    </main>
  )
}

function Listado() {
  const navegar = useNavigate()
  return (
    <ListadoCatalogo
      baseUrl={baseUrl}
      queryClient={queryClient}
      alSeleccionar={(id) => navegar(`/productos/${id}`)}
    />
  )
}

function Detalle() {
  const { id = '' } = useParams()
  return <DetalleProducto baseUrl={baseUrl} productoId={id} queryClient={queryClient} />
}
