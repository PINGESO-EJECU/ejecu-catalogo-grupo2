package api

import (
	"log/slog"
	"time"

	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/sesion"
	"github.com/danielgtaylor/huma/v2"
)

// registrarRequest deja una línea JSON por request con request_id, metodo, ruta,
// estado y duracion_ms (DAS, sección 8); servicio y version los agrega el logger de
// main. Va después de credenciales, para tener el request_id, y antes de cualquier
// middleware que pueda cortar la request, para que también queden los 401 y 403.
// Nunca registra encabezados, cookies, el token ni el cuerpo.
//
// /healthz y /readyz no pasan por aquí: son handlers del mux, fuera de Huma, y como
// son sondas de Docker y del orquestador no conviene llenar el log con ellas.
func registrarRequest(logger *slog.Logger) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		inicio := time.Now()
		next(ctx)
		ruta := ctx.URL().Path
		if op := ctx.Operation(); op != nil {
			// La plantilla (/api/catalogo/{id}) agrupa las requests y no expone ids.
			ruta = op.Path
		}
		logger.InfoContext(ctx.Context(), "request",
			"request_id", sesion.De(ctx.Context()).RequestID,
			"metodo", ctx.Method(),
			"ruta", ruta,
			"estado", ctx.Status(),
			"duracion_ms", float64(time.Since(inicio).Microseconds())/1000,
		)
	}
}
