package api

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"
)

func TestRegistrarRequestDejaUnaLineaJSONSinSecretos(t *testing.T) {
	var salida bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&salida, nil)).With("servicio", "catalogo", "version", "test")
	_, servidor := humatest.New(t)
	servidor.UseMiddleware(credenciales, registrarRequest(logger))
	huma.Register(servidor, huma.Operation{Method: http.MethodGet, Path: "/api/prueba/{id}"},
		func(_ context.Context, entrada *struct {
			ID string `path:"id"`
		}) (*struct{}, error) {
			if entrada.ID == "no-existe" {
				return nil, huma.Error404NotFound("no existe")
			}
			return &struct{}{}, nil
		})

	servidor.Get("/api/prueba/abc", "Authorization: Bearer token-secreto", "Cookie: sesion=cookie-secreta", "X-Request-Id: req-1")
	servidor.Get("/api/prueba/no-existe", "X-Request-Id: req-2")

	if strings.Contains(salida.String(), "token-secreto") || strings.Contains(salida.String(), "cookie-secreta") {
		t.Fatalf("el log expone credenciales:\n%s", salida.String())
	}
	lineas := strings.Split(strings.TrimSpace(salida.String()), "\n")
	if len(lineas) != 2 {
		t.Fatalf("se esperaba una línea por request, obtenido %d:\n%s", len(lineas), salida.String())
	}
	esperados := []struct {
		requestID string
		estado    float64
	}{{"req-1", 204}, {"req-2", 404}}
	for i, linea := range lineas {
		var registro map[string]any
		if err := json.Unmarshal([]byte(linea), &registro); err != nil {
			t.Fatalf("la línea no es JSON: %s", linea)
		}
		for _, clave := range []string{"servicio", "version", "request_id", "metodo", "ruta", "estado", "duracion_ms"} {
			if _, ok := registro[clave]; !ok {
				t.Fatalf("falta %q en %s", clave, linea)
			}
		}
		if registro["request_id"] != esperados[i].requestID || registro["estado"] != esperados[i].estado ||
			registro["metodo"] != "GET" || registro["ruta"] != "/api/prueba/{id}" {
			t.Fatalf("línea %d inesperada: %s", i+1, linea)
		}
	}
}
