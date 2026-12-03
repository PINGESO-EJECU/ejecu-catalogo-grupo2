package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/autenticacion"
	"github.com/JohannySimken/ejecu-catalogo-grupo2/apps/api/internal/autenticacion/emisorprueba"
)

// El token de /dev/token lo acepta el validador real de la API usando el JWKS de
// /.well-known/jwks.json.
func TestTokenDeDesarrolloEsValidoParaLaAPI(t *testing.T) {
	emisor, err := emisorprueba.Nuevo("http://identidad-dev")
	if err != nil {
		t.Fatal(err)
	}
	servidor := httptest.NewServer(manejador(emisor, "catalogo"))
	t.Cleanup(servidor.Close)
	ctx, cancelar := context.WithCancel(context.Background())
	t.Cleanup(cancelar)
	validador, err := autenticacion.Nuevo(ctx, servidor.URL+"/.well-known/jwks.json", "http://identidad-dev", "catalogo")
	if err != nil {
		t.Fatal(err)
	}

	for _, perfil := range []string{"admin", "operacion"} {
		token := pedirToken(t, servidor.URL+"/dev/token?perfil="+perfil, http.StatusOK)
		identidad, err := validador.Validar(ctx, token)
		if err != nil {
			t.Fatalf("%s: la API rechaza el token de desarrollo: %v", perfil, err)
		}
		if identidad.Sujeto != emisorprueba.Sujetos[perfil] || !slices.Equal(identidad.Permisos, emisorprueba.Perfiles[perfil]) {
			t.Fatalf("%s: identidad %+v", perfil, identidad)
		}
	}
	pedirToken(t, servidor.URL+"/dev/token?perfil=root", http.StatusBadRequest)
}

func pedirToken(t *testing.T, url string, estado int) string {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	cuerpo, _ := io.ReadAll(res.Body)
	if res.StatusCode != estado {
		t.Fatalf("GET %s: %d %s", url, res.StatusCode, cuerpo)
	}
	return string(cuerpo)
}
