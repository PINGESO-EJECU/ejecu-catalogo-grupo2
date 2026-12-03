//go:build e2e

package e2e

import (
	"context"
	"os"
	"testing"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

// imagenPostgres es la misma imagen y digest de docker-compose.yaml.
const imagenPostgres = "postgres:17.11@sha256:ff87138949ad9a46f32ff23bd6852b52ce024a13dffe9b4087be98292cdd3b4f"

// servidorPostgres devuelve la URL de un PostgreSQL real para crear bases de
// prueba. Usa TEST_DATABASE_URL si está definida; si no, levanta un contenedor
// con Testcontainers que se elimina al terminar la prueba.
func servidorPostgres(t *testing.T) string {
	t.Helper()
	if url := os.Getenv("TEST_DATABASE_URL"); url != "" {
		return url
	}
	ctx := context.Background()
	contenedor, err := postgres.Run(ctx, imagenPostgres,
		postgres.WithDatabase("catalogo"),
		postgres.WithUsername("catalogo"),
		postgres.WithPassword("prueba-local-efimera"),
		postgres.BasicWaitStrategies(),
	)
	testcontainers.CleanupContainer(t, contenedor)
	if err != nil {
		t.Fatalf("levantar PostgreSQL con Testcontainers: %v", err)
	}
	url, err := contenedor.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("URL de PostgreSQL: %v", err)
	}
	return url
}
