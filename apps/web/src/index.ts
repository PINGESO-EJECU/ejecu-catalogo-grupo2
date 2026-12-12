// Microcomponentes del Catálogo (grupo 2) para que los compongan los grupos cliente.
// Cada uno recibe por props el origen de la API (`baseUrl`) y, si hace falta, el JWT
// (`token`); sin token, el navegador envía la cookie `sesion`.
export { AdministracionCatalogo } from './componentes/administracion-catalogo/administracion-catalogo'
export type { AdministracionCatalogoProps } from './componentes/administracion-catalogo/administracion-catalogo'
export { DetalleProducto } from './componentes/detalle-producto/detalle-producto'
export type { DetalleProductoProps } from './componentes/detalle-producto/detalle-producto'
export { EstadoCatalogo } from './componentes/estado-catalogo/estado-catalogo'
export { ListadoCatalogo } from './componentes/listado-catalogo/listado-catalogo'
export type { ListadoCatalogoProps } from './componentes/listado-catalogo/listado-catalogo'
