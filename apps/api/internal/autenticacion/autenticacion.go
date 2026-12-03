// Package autenticacion valida el JWT que emite el servicio de Identidad contra su
// JWKS (AUTH_JWKS_URL), como pide el DAS (sección 6). Va aparte de internal/sesion
// para que el service y los clientes de otros servicios, que solo leen las
// credenciales del contexto, no dependan de las librerías de JWT.
package autenticacion

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"
)

// ErrTokenInvalido: el token no tiene firma válida, expiró, es de otro emisor o de
// otra audiencia, o no trae `sub`.
var ErrTokenInvalido = errors.New("token inválido")

// timeoutJWKS es el timeout de cada consulta al JWKS (5 s, sección 2 del DAS).
const timeoutJWKS = 5 * time.Second

// Identidad es lo que el catálogo usa del token ya validado.
type Identidad struct {
	Sujeto   string
	Permisos []string
}

// claims sigue el formato que propone Stock en su docs/integracion.md: los permisos
// van explícitos en `permisos` (catalogo:administrar no implica catalogo:operar).
type claims struct {
	Permisos []string `json:"permisos"`
	jwt.RegisteredClaims
}

// Validador verifica la firma con las llaves del JWKS y los claims obligatorios.
type Validador struct {
	llaves keyfunc.Keyfunc
	parser *jwt.Parser
}

// Nuevo lee y cachea el JWKS. Si el JWKS no responde al arrancar no devuelve error,
// para que la API no se caiga por eso: keyfunc lo reintenta cada hora y cuando llega
// un token con un `kid` desconocido, y mientras tanto los tokens se rechazan (401).
// ctx controla la actualización en segundo plano del JWKS.
func Nuevo(ctx context.Context, jwksURL, emisor, audiencia string) (*Validador, error) {
	llaves, err := keyfunc.NewDefaultOverrideCtx(ctx, []string{jwksURL}, keyfunc.Override{HTTPTimeout: timeoutJWKS})
	if err != nil {
		return nil, fmt.Errorf("preparar JWKS %q: %w", jwksURL, err)
	}
	return &Validador{
		llaves: llaves,
		parser: jwt.NewParser(
			jwt.WithValidMethods([]string{"EdDSA", "RS256"}),
			jwt.WithIssuer(emisor),
			jwt.WithAudience(audiencia),
			jwt.WithExpirationRequired(),
		),
	}, nil
}

// Validar devuelve la identidad del token, o ErrTokenInvalido.
func (v *Validador) Validar(ctx context.Context, token string) (Identidad, error) {
	var c claims
	if _, err := v.parser.ParseWithClaims(token, &c, v.llaves.KeyfuncCtx(ctx)); err != nil {
		return Identidad{}, fmt.Errorf("%w: %w", ErrTokenInvalido, err)
	}
	if c.Subject == "" {
		return Identidad{}, fmt.Errorf("%w: falta sub", ErrTokenInvalido)
	}
	return Identidad{Sujeto: c.Subject, Permisos: c.Permisos}, nil
}
