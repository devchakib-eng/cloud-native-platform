//go:build integration

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestIntegrationPostVisitor(t *testing.T) {
	// 1. Créer un contexte avec un délai maximal de 20 secondes.
	ctx, cancel := context.WithTimeout(
		context.Background(),
		20*time.Second,
	)
	defer cancel()

	// 2. Créer un vrai pool de connexions PostgreSQL.
	pool, err := newDatabasePool(ctx)
	if err != nil {
		t.Fatalf("Could not connect to PostgreSQL: %v", err)
	}
	defer pool.Close()

	// 3. Générer un nom unique pour ce test.
	name := fmt.Sprintf("integration-%d", time.Now().UnixNano())

	// 4. Prévoir le nettoyage de la ligne créée dans PostgreSQL.
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(
			context.Background(),
			5*time.Second,
		)
		defer cleanupCancel()

		_, err := pool.Exec(
			cleanupCtx,
			"DELETE FROM visitors WHERE name = $1",
			name,
		)
		if err != nil {
			t.Errorf("Could not clean up test visitor: %v", err)
		}
	}()

	// 5. Construire le corps JSON de la requête.
	body := strings.NewReader(
		fmt.Sprintf(`{"name":%q}`, name),
	)

	// 6. Construire une véritable requête HTTP simulée.
	req := httptest.NewRequestWithContext(
		ctx,
		http.MethodPost,
		"/api/v1/visitors",
		body,
	)
	req.Header.Set("Content-Type", "application/json")

	// 7. Construire le routeur avec le vrai pool PostgreSQL.
	router := newRouter(pool)

	// 8. Créer l'enregistreur de la réponse HTTP.
	recorder := httptest.NewRecorder()

	// 9. Exécuter le handler POST.
	router.ServeHTTP(recorder, req)

	// 10. Vérifier que l'API a répondu HTTP 201.
	if recorder.Code != http.StatusCreated {
		t.Fatalf(
			"Expected status %d, got %d. Response: %s",
			http.StatusCreated,
			recorder.Code,
			recorder.Body.String(),
		)
	}

	// 11. Décoder le JSON retourné par l'API.
	var visitor Visitor

	if err := json.NewDecoder(recorder.Body).Decode(&visitor); err != nil {
		t.Fatalf("Could not decode response JSON: %v", err)
	}

	// 12. Vérifier les données retournées.
	if visitor.ID <= 0 {
		t.Errorf("Expected a positive visitor ID, got %d", visitor.ID)
	}

	if visitor.Name != name {
		t.Errorf("Expected name %q, got %q", name, visitor.Name)
	}

	if visitor.CreatedAt.IsZero() {
		t.Error("Expected a creation timestamp, got zero time")
	}
}

func TestIntegrationGetVisitors(t *testing.T) {
	// 1. Créer un contexte limité à 20 secondes.
	ctx, cancel := context.WithTimeout(
		context.Background(),
		20*time.Second,
	)
	defer cancel()

	// 2. Créer un vrai pool PostgreSQL.
	pool, err := newDatabasePool(ctx)
	if err != nil {
		t.Fatalf("Could not connect to PostgreSQL: %v", err)
	}
	defer pool.Close()

	// 3. Générer un nom unique.
	name := fmt.Sprintf("integration-get-%d", time.Now().UnixNano())

	// 4. Insérer directement un visiteur dans PostgreSQL.
	var inserted Visitor

	err = pool.QueryRow(
		ctx,
		`
			INSERT INTO visitors (name)
			VALUES ($1)
			RETURNING id, name, created_at
		`,
		name,
	).Scan(
		&inserted.ID,
		&inserted.Name,
		&inserted.CreatedAt,
	)

	if err != nil {
		t.Fatalf("Could not insert test visitor: %v", err)
	}

	// 5. Nettoyer la ligne après le test.
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(
			context.Background(),
			5*time.Second,
		)
		defer cleanupCancel()

		_, err := pool.Exec(
			cleanupCtx,
			"DELETE FROM visitors WHERE id = $1",
			inserted.ID,
		)
		if err != nil {
			t.Errorf("Could not clean up test visitor: %v", err)
		}
	}()

	// 6. Construire le routeur avec le vrai pool.
	router := newRouter(pool)

	// 7. Construire une requête HTTP GET simulée.
	req := httptest.NewRequestWithContext(
		ctx,
		http.MethodGet,
		"/api/v1/visitors",
		nil,
	)

	// 8. Créer l'enregistreur de réponse.
	recorder := httptest.NewRecorder()

	// 9. Exécuter le handler GET.
	router.ServeHTTP(recorder, req)

	// 10. Vérifier le statut HTTP.
	if recorder.Code != http.StatusOK {
		t.Fatalf(
			"Expected status %d, got %d. Response: %s",
			http.StatusOK,
			recorder.Code,
			recorder.Body.String(),
		)
	}

	// 11. Décoder le tableau JSON.
	var visitors []Visitor

	if err := json.NewDecoder(recorder.Body).Decode(&visitors); err != nil {
		t.Fatalf("Could not decode response JSON: %v", err)
	}

	// 12. Vérifier que le visiteur inséré est présent.
	found := false

	for _, visitor := range visitors {
		if visitor.ID == inserted.ID {
			found = true

			if visitor.Name != name {
				t.Errorf(
					"Expected name %q, got %q",
					name,
					visitor.Name,
				)
			}

			break
		}
	}

	if !found {
		t.Errorf(
			"Visitor with ID %d was not found in GET response",
			inserted.ID,
		)
	}
}

func TestIntegrationGetVisitorsDatabaseUnavailable(t *testing.T) {
	// 1. Créer un contexte limité à 5 secondes.
	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	// 2. Créer un pool dirigé vers un port inaccessible.
	pool, err := pgxpool.New(
		ctx,
		"postgres://appuser:unused@127.0.0.1:1/appdb",
	)
	if err != nil {
		t.Fatalf("Could not create PostgreSQL pool: %v", err)
	}
	defer pool.Close()

	// 3. Construire le routeur avec ce pool.
	router := newRouter(pool)

	// 4. Construire une requête GET.
	req := httptest.NewRequestWithContext(
		ctx,
		http.MethodGet,
		"/api/v1/visitors",
		nil,
	)

	// 5. Créer l'enregistreur HTTP.
	recorder := httptest.NewRecorder()

	// 6. Exécuter le handler.
	router.ServeHTTP(recorder, req)

	// 7. Vérifier que l'API retourne HTTP 500.
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf(
			"Expected status %d, got %d. Response: %s",
			http.StatusInternalServerError,
			recorder.Code,
			recorder.Body.String(),
		)
	}
}
