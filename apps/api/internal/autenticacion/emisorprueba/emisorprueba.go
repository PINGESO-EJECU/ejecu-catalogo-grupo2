// Package emisorprueba emite JWT firmados con una llave Ed25519 propia y sirve su
// JWKS, como lo haría el servicio de Identidad. Es solo para las pruebas y para
// cmd/identidad-dev: la API (cmd/api) no lo importa, así que no entra a la imagen.
package emisorprueba

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Perfiles de prueba y sus permisos. Los permisos son explícitos:
// catalogo:administrar no implica catalogo:operar.
var Perfiles = map[string][]string{
	"admin":        {"catalogo:operar", "catalogo:administrar"},
	"operacion":    {"catalogo:operar"},
	"sin-permisos": {},
}

// Sujetos fijos por perfil, para que la auditoría y los reportes sean deterministas.
var Sujetos = map[string]string{
	"admin":        "a0000000-0000-4000-8000-000000000001",
	"operacion":    "a0000000-0000-4000-8000-000000000002",
	"sin-permisos": "a0000000-0000-4000-8000-000000000003",
}

// Emisor firma tokens con su llave y publica la llave pública en un JWKS.
type Emisor struct {
	llave  ed25519.PrivateKey
	kid    string
	emisor string
}

// Nuevo genera una llave Ed25519 nueva para el emisor (`iss`) dado. El `kid` cambia
// con cada llave: si identidad-dev se reinicia, la API ve un `kid` desconocido y
// vuelve a leer el JWKS en vez de seguir con la llave vieja en caché.
func Nuevo(emisor string) (*Emisor, error) {
	_, llave, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generar llave Ed25519: %w", err)
	}
	kid := make([]byte, 4)
	if _, err := rand.Read(kid); err != nil {
		return nil, fmt.Errorf("generar kid: %w", err)
	}
	return &Emisor{llave: llave, kid: "catalogo-dev-" + hex.EncodeToString(kid), emisor: emisor}, nil
}

// JWKS devuelve el JWK Set con la llave pública (RFC 8037, OKP Ed25519).
func (e *Emisor) JWKS() []byte {
	publica := e.llave.Public().(ed25519.PublicKey)
	datos, _ := json.Marshal(map[string]any{"keys": []map[string]string{{
		"kty": "OKP",
		"crv": "Ed25519",
		"x":   base64.RawURLEncoding.EncodeToString(publica),
		"kid": e.kid,
		"alg": "EdDSA",
		"use": "sig",
	}}})
	return datos
}

// ServeHTTP sirve el JWKS, para montarlo en /.well-known/jwks.json o en httptest.
func (e *Emisor) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(e.JWKS())
}

// Token firma un JWT para el sujeto, la audiencia y los permisos dados, que vence
// en `vence` (un valor negativo emite un token ya expirado).
func (e *Emisor) Token(sujeto, audiencia string, permisos []string, vence time.Duration) (string, error) {
	ahora := time.Now()
	token := jwt.NewWithClaims(jwt.SigningMethodEdDSA, jwt.MapClaims{
		"sub":      sujeto,
		"iss":      e.emisor,
		"aud":      audiencia,
		"iat":      ahora.Unix(),
		"exp":      ahora.Add(vence).Unix(),
		"permisos": permisos,
	})
	token.Header["kid"] = e.kid
	return token.SignedString(e.llave)
}

// TokenDePerfil firma un token de una hora para uno de los Perfiles.
func (e *Emisor) TokenDePerfil(perfil, audiencia string) (string, error) {
	permisos, ok := Perfiles[perfil]
	if !ok {
		return "", fmt.Errorf("perfil desconocido %q", perfil)
	}
	return e.Token(Sujetos[perfil], audiencia, permisos, time.Hour)
}
