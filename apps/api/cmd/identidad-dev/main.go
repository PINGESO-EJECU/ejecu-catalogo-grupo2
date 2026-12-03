// identidad-dev hace de servicio de Identidad SOLO en desarrollo, mientras el
// grupo de Identidad no entregue el suyo. Genera una llave Ed25519 al arrancar,
// sirve su JWKS y entrega tokens de prueba por perfil. No entra a la imagen de
// producción: apps/api/Dockerfile compila solo ./cmd/api.
//
//	GET /.well-known/jwks.json             JWKS para AUTH_JWKS_URL
//	GET /dev/token?perfil=admin|operacion  JWT de una hora, en texto plano
package main

import (
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/autenticacion/emisorprueba"
)

func main() {
	emisorJWT := variable("AUTH_ISSUER", "http://identidad-dev")
	audiencia := variable("AUTH_AUDIENCE", "catalogo")
	puerto := variable("IDENTIDAD_DEV_PORT", "8090")
	emisor, err := emisorprueba.Nuevo(emisorJWT)
	if err != nil {
		slog.Error("No se pudo generar la llave", "error", err)
		os.Exit(1)
	}
	servidor := &http.Server{
		Addr:              ":" + puerto,
		Handler:           manejador(emisor, audiencia),
		ReadHeaderTimeout: 5 * time.Second,
	}
	slog.Info("identidad-dev escuchando (solo desarrollo)", "puerto", puerto, "emisor", emisorJWT, "audiencia", audiencia)
	if err := servidor.ListenAndServe(); err != nil {
		slog.Error("Fallo del servidor", "error", err)
		os.Exit(1)
	}
}

// manejador sirve el JWKS y los tokens de prueba.
func manejador(emisor *emisorprueba.Emisor, audiencia string) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /.well-known/jwks.json", emisor)
	mux.HandleFunc("GET /dev/token", func(w http.ResponseWriter, r *http.Request) {
		perfil := r.URL.Query().Get("perfil")
		if perfil == "" {
			perfil = "admin"
		}
		token, err := emisor.TokenDePerfil(perfil, audiencia)
		if err != nil {
			http.Error(w, "perfil desconocido: usa admin, operacion o sin-permisos", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(token))
	})
	return mux
}

func variable(nombre, porDefecto string) string {
	if v := os.Getenv(nombre); v != "" {
		return v
	}
	return porDefecto
}
