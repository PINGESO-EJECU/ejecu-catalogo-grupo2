package api

import (
	"log/slog"
	"net/http"
	"slices"

	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/autenticacion"
	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/sesion"
	"github.com/danielgtaylor/huma/v2"
)

// autorizar exige el permiso que declara cada operación en `x-permiso`.
// Una operación sin `x-permiso` (/api/estado, /api/docs, /api/openapi)
// pasa sin token. Sin token o con un token inválido responde 401; con un token válido
// que no trae el permiso, 403. Falla cerrada: sin validador, toda operación con
// `x-permiso` responde 401.
//
// Va después de credenciales (que lee el token) y de registrarRequest (para que los
// 401 y 403 también queden en el log). No cambia el contrato: 401, 403 y x-permiso
// ya están declarados en cada operación.
func autorizar(servidor huma.API, validador *autenticacion.Validador) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		permiso, _ := ctx.Operation().Extensions["x-permiso"].(string)
		if permiso == "" {
			next(ctx)
			return
		}
		c := sesion.De(ctx.Context())
		if validador == nil || c.Token == "" {
			_ = huma.WriteErr(servidor, ctx, http.StatusUnauthorized, "Sesión ausente o inválida")
			return
		}
		identidad, err := validador.Validar(ctx.Context(), c.Token)
		if err != nil {
			// El error de la librería dice por qué (firma, exp, aud...) sin incluir el token.
			slog.WarnContext(ctx.Context(), "JWT rechazado", "request_id", c.RequestID, "error", err)
			_ = huma.WriteErr(servidor, ctx, http.StatusUnauthorized, "Sesión ausente o inválida")
			return
		}
		if !slices.Contains(identidad.Permisos, permiso) {
			_ = huma.WriteErr(servidor, ctx, http.StatusForbidden, "Sin permiso para esta operación")
			return
		}
		c.Sujeto = identidad.Sujeto
		c.Permisos = identidad.Permisos
		next(huma.WithContext(ctx, sesion.Con(ctx.Context(), c)))
	}
}
