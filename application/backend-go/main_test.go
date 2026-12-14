package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/pashagolub/pgxmock/v6"
)

// ==================================================
// TEST GET
// ==================================================
func TestGetInfo(t *testing.T) {
	// 1. Créer une requête HTTP simulée
	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/info",
		nil,
	)

	// 2. Créer un enregistreur de réponse
	recorder := httptest.NewRecorder()

	// 3. Récupérer notre routeur
	router := newRouter(nil)

	// 4. Envoyer la requête au routeur
	router.ServeHTTP(recorder, req)

	// 5. Vérifier le code HTTP
	if recorder.Code != http.StatusOK {
		t.Fatalf(
			"Expected status %d, got %d",
			http.StatusOK,
			recorder.Code,
		)
	}

	// 6. Vérifier le Content-Type
	expectedContentType := "application/json; charset=utf-8"

	if got := recorder.Header().Get("Content-Type"); got != expectedContentType {
		t.Errorf(
			"Expected Content-Type %q, got %q",
			expectedContentType,
			got,
		)
	}

	// 7. Décoder le JSON reçu
	var got APIInfo

	if err := json.NewDecoder(recorder.Body).Decode(&got); err != nil {
		t.Fatalf("Could not decode response JSON: %v", err)
	}

	// 8. Comparer les données reçues avec les données attendues
	expected := APIInfo{
		Name:    "Cloud Native Platform",
		Version: "1.0.0",
		Status:  "running",
	}

	if got != expected {
		t.Errorf("Expected %+v, got %+v", expected, got)
	}
}

// ==================================================
// TEST POST
// ==================================================
func TestPostGreet(t *testing.T) {
	// 1. Créer le corps JSON de la requête
	body := strings.NewReader(`{"name":"Marduk"}`)

	// 2. Construire la requête POST
	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/greet",
		body,
	)

	req.Header.Set("Content-Type", "application/json")

	// 3. Créer l'enregistreur de réponse
	recorder := httptest.NewRecorder()

	// 4. Récupérer le routeur
	router := newRouter(nil)

	// 5. Traiter la requête
	router.ServeHTTP(recorder, req)

	// 6. Vérifier le statut HTTP
	if recorder.Code != http.StatusOK {
		t.Fatalf("Expected status %d, got %d",
			http.StatusOK, recorder.Code)
	}

	// 7. Vérifier le Content-Type
	expectedContentType := "application/json; charset=utf-8"

	if got := recorder.Header().Get("Content-Type"); got != expectedContentType {
		t.Errorf("Expected Content-Type %q, got %q",
			expectedContentType, got)
	}

	// 8. Décoder la réponse JSON
	var got GreetingResponse

	if err := json.NewDecoder(recorder.Body).Decode(&got); err != nil {
		t.Fatalf("Could not decode response JSON: %v", err)
	}

	// 9. Vérifier le message
	expected := GreetingResponse{
		Message: "Hello Marduk!",
	}

	if got != expected {
		t.Errorf("Expected %+v, got %+v", expected, got)
	}
}

// ==================================================
// TEST INVALID POST
// ==================================================
func TestPostGreetInvalidJSON(t *testing.T) {
	body := strings.NewReader(`{"name":}`)

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/greet",
		body,
	)

	recorder := httptest.NewRecorder()
	router := newRouter(nil)

	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusBadRequest {
		t.Errorf("Expected status %d, got %d",
			http.StatusBadRequest, recorder.Code)
	}
}

// ==================================================
// TEST MISSING POST
// ==================================================
func TestPostGreetMissingName(t *testing.T) {
	body := strings.NewReader(`{}`)

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/greet",
		body,
	)

	recorder := httptest.NewRecorder()
	router := newRouter(nil)

	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusBadRequest {
		t.Errorf("Expected status %d, got %d",
			http.StatusBadRequest, recorder.Code)
	}
}

// ==================================================
// TEST NOT EXIST ROUTE
// ==================================================
func TestNotFound(t *testing.T) {
	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/route-inexistante",
		nil,
	)

	recorder := httptest.NewRecorder()
	router := newRouter(nil)

	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusNotFound {
		t.Errorf("Expected status %d, got %d",
			http.StatusNotFound, recorder.Code)
	}
}

// ==================================================
// TEST NOT ALLOWED METHOD
// ==================================================
func TestMethodNotAllowed(t *testing.T) {
	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/info",
		nil,
	)

	recorder := httptest.NewRecorder()
	router := newRouter(nil)

	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusMethodNotAllowed {
		t.Errorf("Expected status %d, got %d",
			http.StatusMethodNotAllowed, recorder.Code)
	}

	expectedAllow := "GET, HEAD"

	if got := recorder.Header().Get("Allow"); got != expectedAllow {
		t.Errorf("Expected Allow %q, got %q",
			expectedAllow, got)
	}
}

// ==================================================
// TEST INVALIDE POST VISITOR
// ==================================================
func TestPostVisitorInvalidJSON(t *testing.T) {
	body := strings.NewReader(`{"name":}`)

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/visitors",
		body,
	)

	recorder := httptest.NewRecorder()
	router := newRouter(nil)

	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusBadRequest {
		t.Errorf(
			"Expected status %d, got %d",
			http.StatusBadRequest,
			recorder.Code,
		)
	}
}

// ==================================================
// TEST MISSING POST VISITOR
// ==================================================
func TestPostVisitorMissingName(t *testing.T) {
	body := strings.NewReader(`{}`)

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/visitors",
		body,
	)

	recorder := httptest.NewRecorder()
	router := newRouter(nil)

	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusBadRequest {
		t.Errorf(
			"Expected status %d, got %d",
			http.StatusBadRequest,
			recorder.Code,
		)
	}
}

// ==================================================
// TEST WHITE SPACE POST VISITOR
// ==================================================
func TestPostVisitorWhitespaceName(t *testing.T) {
	body := strings.NewReader(`{"name":"   "}`)

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/visitors",
		body,
	)

	recorder := httptest.NewRecorder()
	router := newRouter(nil)

	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusBadRequest {
		t.Errorf(
			"Expected status %d, got %d",
			http.StatusBadRequest,
			recorder.Code,
		)
	}
}

// ==================================================
// TEST POST VISITOR AVEC PGXMOCK
// ==================================================
func TestPostVisitorCreatesVisitor(t *testing.T) {
	// 1. Créer un pool PostgreSQL simulé
	mock, err := pgxmock.NewPool()

	if err != nil {
		t.Fatalf("Could not create pgxmock pool: %v", err)
	}

	defer mock.Close()

	// 2. Préparer la date que le mock retournera
	createdAt := time.Date(
		2026, 12, 9,
		15, 0, 0, 0,
		time.UTC,
	)

	// 3. Déclarer la requête SQL attendue
	mock.ExpectQuery("INSERT INTO visitors").
		WithArgs("Marduk").
		WillReturnRows(
			pgxmock.NewRows([]string{
				"id",
				"name",
				"created_at",
			}).AddRow(
				int64(2),
				"Marduk",
				createdAt,
			),
		)

	// 4. Construire le routeur avec le pool simulé
	router := newRouter(mock)

	// 5. Construire la requête HTTP POST
	body := strings.NewReader(`{"name":"Marduk"}`)

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/visitors",
		body,
	)

	req.Header.Set("Content-Type", "application/json")

	// 6. Créer l'enregistreur de réponse HTTP
	recorder := httptest.NewRecorder()

	// 7. Envoyer la requête au routeur
	router.ServeHTTP(recorder, req)

	// 8. Vérifier le statut HTTP
	if recorder.Code != http.StatusCreated {
		t.Fatalf(
			"Expected status %d, got %d. Response: %s",
			http.StatusCreated,
			recorder.Code,
			recorder.Body.String(),
		)
	}

	// 9. Vérifier le Content-Type
	expectedContentType := "application/json; charset=utf-8"

	if got := recorder.Header().Get("Content-Type"); got != expectedContentType {
		t.Errorf(
			"Expected Content-Type %q, got %q",
			expectedContentType,
			got,
		)
	}

	// 10. Décoder le JSON retourné par le handler
	var got Visitor

	if err := json.NewDecoder(recorder.Body).Decode(&got); err != nil {
		t.Fatalf("Could not decode response JSON: %v", err)
	}

	// 11. Vérifier les données retournées
	if got.ID != 2 {
		t.Errorf("Expected ID 2, got %d", got.ID)
	}

	if got.Name != "Marduk" {
		t.Errorf("Expected name %q, got %q", "Marduk", got.Name)
	}

	if !got.CreatedAt.Equal(createdAt) {
		t.Errorf(
			"Expected CreatedAt %v, got %v",
			createdAt,
			got.CreatedAt,
		)
	}

	// 12. Vérifier que le handler a respecté les attentes du mock
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unfulfilled pgxmock expectations: %v", err)
	}
}

// ==================================================
// TEST GET VISITORS AVEC PGXMOCK
// ==================================================
func TestGetVisitors(t *testing.T) {
	// 1. Créer un pool PostgreSQL simulé
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("Could not create pgxmock pool: %v", err)
	}
	defer mock.Close()

	// 2. Préparer les dates des deux visiteurs
	createdAt1 := time.Date(
		2026, 12, 8,
		10, 0, 0, 0,
		time.UTC,
	)

	createdAt2 := time.Date(
		2026, 12, 9,
		15, 0, 0, 0,
		time.UTC,
	)

	// 3. Déclarer la requête SQL attendue
	mock.ExpectQuery("SELECT id, name, created_at").
		WillReturnRows(
			pgxmock.NewRows([]string{
				"id",
				"name",
				"created_at",
			}).
				AddRow(int64(1), "Alice", createdAt1).
				AddRow(int64(2), "Marduk", createdAt2),
		)

	// 4. Construire le routeur avec le pool simulé
	router := newRouter(mock)

	// 5. Construire la requête HTTP GET
	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/visitors",
		nil,
	)

	// 6. Créer l'enregistreur de réponse HTTP
	recorder := httptest.NewRecorder()

	// 7. Envoyer la requête au routeur
	router.ServeHTTP(recorder, req)

	// 8. Vérifier le statut HTTP
	if recorder.Code != http.StatusOK {
		t.Fatalf(
			"Expected status %d, got %d. Response: %s",
			http.StatusOK,
			recorder.Code,
			recorder.Body.String(),
		)
	}

	// 9. Vérifier le Content-Type
	expectedContentType := "application/json; charset=utf-8"

	if got := recorder.Header().Get("Content-Type"); got != expectedContentType {
		t.Errorf(
			"Expected Content-Type %q, got %q",
			expectedContentType,
			got,
		)
	}

	// 10. Décoder le JSON retourné par le handler
	var got []Visitor

	if err := json.NewDecoder(recorder.Body).Decode(&got); err != nil {
		t.Fatalf("Could not decode response JSON: %v", err)
	}

	// 11. Vérifier le nombre de visiteurs
	if len(got) != 2 {
		t.Fatalf("Expected 2 visitors, got %d", len(got))
	}

	// 12. Vérifier le premier visiteur
	if got[0].ID != 1 {
		t.Errorf("Expected first visitor ID 1, got %d", got[0].ID)
	}

	if got[0].Name != "Alice" {
		t.Errorf("Expected first visitor name Alice, got %q", got[0].Name)
	}

	if !got[0].CreatedAt.Equal(createdAt1) {
		t.Errorf("Unexpected first visitor creation date: %v", got[0].CreatedAt)
	}

	// 13. Vérifier le deuxième visiteur
	if got[1].ID != 2 {
		t.Errorf("Expected second visitor ID 2, got %d", got[1].ID)
	}

	if got[1].Name != "Marduk" {
		t.Errorf("Expected second visitor name Marduk, got %q", got[1].Name)
	}

	if !got[1].CreatedAt.Equal(createdAt2) {
		t.Errorf("Unexpected second visitor creation date: %v", got[1].CreatedAt)
	}

	// 14. Vérifier que le handler a respecté les attentes du mock
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unfulfilled pgxmock expectations: %v", err)
	}
}

// ==================================================
// TEST GET VISITORS EMPTY
// ==================================================
func TestGetVisitorsEmpty(t *testing.T) {
	// 1. Créer un pool PostgreSQL simulé
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("Could not create pgxmock pool: %v", err)
	}
	defer mock.Close()

	// 2. Déclarer la requête SQL attendue
	mock.ExpectQuery("SELECT id, name, created_at").
		WillReturnRows(
			pgxmock.NewRows([]string{
				"id",
				"name",
				"created_at",
			}),
		)

	// 3. Construire le routeur avec le pool simulé
	router := newRouter(mock)

	// 4. Construire la requête HTTP GET
	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/visitors",
		nil,
	)

	// 5. Créer l'enregistreur de réponse HTTP
	recorder := httptest.NewRecorder()

	// 6. Exécuter le handler
	router.ServeHTTP(recorder, req)

	// 7. Vérifier le statut HTTP
	if recorder.Code != http.StatusOK {
		t.Fatalf(
			"Expected status %d, got %d. Response: %s",
			http.StatusOK,
			recorder.Code,
			recorder.Body.String(),
		)
	}

	// 8. Décoder le JSON
	var got []Visitor

	if err := json.NewDecoder(recorder.Body).Decode(&got); err != nil {
		t.Fatalf("Could not decode response JSON: %v", err)
	}

	// 9. Vérifier que la liste est vide
	if got == nil {
		t.Fatal("Expected an empty slice, got nil")
	}

	if len(got) != 0 {
		t.Errorf("Expected 0 visitors, got %d", len(got))
	}

	// 10. Vérifier les attentes du mock
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unfulfilled pgxmock expectations: %v", err)
	}
}

// ==================================================
// TEST GET VISITORS EMPTY
// ==================================================
func TestGetVisitorsDatabaseError(t *testing.T) {
	// 1. Créer un pool PostgreSQL simulé
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("Could not create pgxmock pool: %v", err)
	}
	defer mock.Close()

	// 2. Simuler une erreur lors de la requête SELECT
	mock.ExpectQuery("SELECT id, name, created_at").
		WillReturnError(errors.New("simulated database error"))

	// 3. Construire le routeur avec le pool simulé
	router := newRouter(mock)

	// 4. Construire la requête HTTP GET
	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/visitors",
		nil,
	)

	// 5. Créer l'enregistreur de réponse HTTP
	recorder := httptest.NewRecorder()

	// 6. Exécuter le handler
	router.ServeHTTP(recorder, req)

	// 7. Vérifier le statut HTTP
	if recorder.Code != http.StatusInternalServerError {
		t.Errorf(
			"Expected status %d, got %d",
			http.StatusInternalServerError,
			recorder.Code,
		)
	}

	// 8. Vérifier le message d'erreur
	expectedBody := "Failed to retrieve visitors\n"

	if got := recorder.Body.String(); got != expectedBody {
		t.Errorf(
			"Expected body %q, got %q",
			expectedBody,
			got,
		)
	}

	// 9. Vérifier que le mock a reçu la requête attendue
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unfulfilled pgxmock expectations: %v", err)
	}
}

// ==================================================
// TEST GET VISITORS SCAN ERROR
// ==================================================
func TestGetVisitorsScanError(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()

	mock.ExpectQuery("SELECT id, name, created_at").
		WillReturnRows(
			pgxmock.NewRows([]string{"id", "name", "created_at"}).
				AddRow("not-an-integer", "Alice", time.Now()),
		)

	router := newRouter(mock)

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/visitors",
		nil,
	)

	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusInternalServerError {
		t.Errorf(
			"Expected status %d, got %d",
			http.StatusInternalServerError,
			recorder.Code,
		)
	}

	if recorder.Body.String() != "Failed to retrieve visitors\n" {
		t.Errorf("Unexpected response body: %s", recorder.Body.String())
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unfulfilled expectations: %v", err)
	}
}

// ==================================================
// TEST GET VISITORS ROWS ERROR
// ==================================================
func TestGetVisitorsRowsError(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()

	mock.ExpectQuery("SELECT id, name, created_at").
		WillReturnRows(
			pgxmock.NewRows([]string{"id", "name", "created_at"}).
				AddRow(int64(1), "Alice", time.Now()).
				CloseError(errors.New("simulated rows error")),
		)

	router := newRouter(mock)

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/visitors",
		nil,
	)

	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusInternalServerError {
		t.Errorf(
			"Expected status %d, got %d",
			http.StatusInternalServerError,
			recorder.Code,
		)
	}

	if recorder.Body.String() != "Failed to retrieve visitors\n" {
		t.Errorf("Unexpected response body: %s", recorder.Body.String())
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unfulfilled expectations: %v", err)
	}
}

// ==================================================
// TEST GET HEALTH
// ==================================================
func TestGetHealth(t *testing.T) {
	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/health",
		nil,
	)

	recorder := httptest.NewRecorder()
	router := newRouter(nil)

	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusOK {
		t.Fatalf(
			"Expected status %d, got %d",
			http.StatusOK,
			recorder.Code,
		)
	}

	expectedContentType := "application/json; charset=utf-8"

	if got := recorder.Header().Get("Content-Type"); got != expectedContentType {
		t.Errorf(
			"Expected Content-Type %q, got %q",
			expectedContentType,
			got,
		)
	}

	expectedBody := "{\"status\":\"ok\"}\n"

	if got := recorder.Body.String(); got != expectedBody {
		t.Errorf(
			"Expected body %q, got %q",
			expectedBody,
			got,
		)
	}
}

// ==================================================
// TEST GET READY
// ==================================================
func TestGetReady(t *testing.T) {
	// 1. Créer un pool PostgreSQL simulé
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("Could not create pgxmock pool: %v", err)
	}
	defer mock.Close()

	// 2. Déclarer que le Ping PostgreSQL doit réussir
	mock.ExpectPing()

	// 3. Construire le routeur avec le pool simulé
	router := newRouter(mock)

	// 4. Construire la requête HTTP GET
	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/ready",
		nil,
	)

	// 5. Enregistrer la réponse HTTP
	recorder := httptest.NewRecorder()

	// 6. Exécuter le handler
	router.ServeHTTP(recorder, req)

	// 7. Vérifier le code HTTP
	if recorder.Code != http.StatusOK {
		t.Fatalf(
			"Expected status %d, got %d",
			http.StatusOK,
			recorder.Code,
		)
	}

	// 8. Vérifier le Content-Type
	expectedContentType := "application/json; charset=utf-8"

	if got := recorder.Header().Get("Content-Type"); got != expectedContentType {
		t.Errorf(
			"Expected Content-Type %q, got %q",
			expectedContentType,
			got,
		)
	}

	// 9. Vérifier le corps JSON
	expectedBody := "{\"status\":\"ready\"}\n"

	if got := recorder.Body.String(); got != expectedBody {
		t.Errorf(
			"Expected body %q, got %q",
			expectedBody,
			got,
		)
	}

	// 10. Vérifier les attentes du mock
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unfulfilled pgxmock expectations: %v", err)
	}
}

// ==================================================
// TEST GET READY DATABASE ERROR
// ==================================================
func TestGetReadyDatabaseError(t *testing.T) {
	// 1. Créer un pool PostgreSQL simulé
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("Could not create pgxmock pool: %v", err)
	}
	defer mock.Close()

	// 2. Simuler une erreur PostgreSQL pendant le Ping
	mock.ExpectPing().
		WillReturnError(errors.New("simulated database error"))

	// 3. Construire le routeur avec le pool simulé
	router := newRouter(mock)

	// 4. Construire la requête HTTP GET
	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/ready",
		nil,
	)

	// 5. Enregistrer la réponse HTTP
	recorder := httptest.NewRecorder()

	// 6. Exécuter le handler
	router.ServeHTTP(recorder, req)

	// 7. Vérifier le code HTTP 503
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf(
			"Expected status %d, got %d",
			http.StatusServiceUnavailable,
			recorder.Code,
		)
	}

	// 8. Vérifier le message d'erreur
	expectedBody := "Database unavailable\n"

	if got := recorder.Body.String(); got != expectedBody {
		t.Errorf(
			"Expected body %q, got %q",
			expectedBody,
			got,
		)
	}

	// 9. Vérifier les attentes du mock
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unfulfilled pgxmock expectations: %v", err)
	}
}
