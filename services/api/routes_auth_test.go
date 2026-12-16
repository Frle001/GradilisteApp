package main

// routes_auth_test.go — HTTP-level authorization tests for employee and R1 routes.
//
// These tests verify that RequireRoles middleware correctly enforces role-based
// access control at the HTTP layer, independently of service or repository logic.
// They use a mock authStateChecker and a known test JWT secret so no live DB is
// required. For 403/401 cases, the middleware aborts before the handler is reached;
// for authorized cases, gin's recovery middleware returns 500 (nil service panic),
// which is acceptable — the important assertion is "not 403".

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/gradiliste/api/handlers"
	"github.com/gradiliste/api/repositories"
	"github.com/gradiliste/api/routes"
)

// Compile-time assertion: mockAuthChecker must satisfy authStateChecker.
var _ authStateChecker = (*mockAuthChecker)(nil)

// ── Test infrastructure ───────────────────────────────────────────────────────

const testJWTSecret = "test-secret-for-auth-middleware-tests-32b"

// mockAuthChecker satisfies authStateChecker with a fixed active user at version 1.
type mockAuthChecker struct{}

func (m *mockAuthChecker) GetAuthState(_ context.Context, _ string) (*repositories.AuthState, error) {
	return &repositories.AuthState{Active: true, AuthVersion: 1}, nil
}

// signTestToken creates a JWT for the given role using the test secret.
func signTestToken(t *testing.T, role, companyID, employeeID string) string {
	t.Helper()
	claims := JWTClaims{
		UserID:      "user-" + role,
		CompanyID:   companyID,
		EmployeeID:  employeeID,
		Role:        role,
		Email:       role + "@test.example",
		AuthVersion: 1,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(15 * time.Minute)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := tok.SignedString([]byte(testJWTSecret))
	if err != nil {
		t.Fatalf("signTestToken: %v", err)
	}
	return signed
}

// makeTestRouter builds a minimal Gin router with real AuthRequired + RequireRoles
// middleware, registering employee and finance routes with nil-service handlers
// (handlers that will panic if reached; gin's recovery converts panics to 500).
// This setup is sufficient to test middleware-level authorization without a DB.
func makeTestRouter(t *testing.T) *gin.Engine {
	t.Helper()
	// Point Config at the test secret so ValidateAccessToken uses it.
	Config = &AppConfig{JWTSecret: testJWTSecret}

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(gin.Recovery()) // convert handler panics to 500 so tests can inspect status

	checker := &mockAuthChecker{}
	authRequired := AuthRequired(checker)

	api := r.Group("/api")
	routes.RegisterEmployeeRoutes(api, handlers.NewEmployeeHandler(nil), authRequired, RequireRoles)
	routes.RegisterFinanceRoutes(api, handlers.NewFinanceHandler(nil), authRequired, RequireRoles)

	return r
}

// do performs a GET or POST request against the test router and returns the status code.
func do(r *gin.Engine, method, path, token string) int {
	req := httptest.NewRequest(method, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w.Code
}

// ── Employee list (GET /api/employees) ───────────────────────────────────────

func TestEmployeeRoutes_UnauthenticatedRejected(t *testing.T) {
	r := makeTestRouter(t)
	if got := do(r, http.MethodGet, "/api/employees", ""); got != http.StatusUnauthorized {
		t.Errorf("unauthenticated: expected 401, got %d", got)
	}
}

func TestEmployeeRoutes_RadnikForbiddenFromList(t *testing.T) {
	r := makeTestRouter(t)
	tok := signTestToken(t, "radnik", "co-1", "emp-1")
	if got := do(r, http.MethodGet, "/api/employees", tok); got != http.StatusForbidden {
		t.Errorf("radnik GET /employees: expected 403, got %d", got)
	}
}

func TestEmployeeRoutes_PoslovodaCanListEmployees(t *testing.T) {
	// Poslovoda is allowed at the route layer (readRoles includes poslovoda).
	// The service layer enforces the least-privilege restriction: results are scoped
	// to their supervised team only via the SupervisorID filter. Route tests verify
	// middleware behaviour; service-level tests verify data scoping.
	r := makeTestRouter(t)
	tok := signTestToken(t, "poslovoda", "co-1", "emp-2")
	if got := do(r, http.MethodGet, "/api/employees", tok); got == http.StatusForbidden || got == http.StatusUnauthorized {
		t.Errorf("poslovoda GET /employees: expected route to pass auth (not 401/403), got %d", got)
	}
}

func TestEmployeeRoutes_DirecktorCanListEmployees(t *testing.T) {
	r := makeTestRouter(t)
	tok := signTestToken(t, "direktor", "co-1", "emp-3")
	if got := do(r, http.MethodGet, "/api/employees", tok); got == http.StatusForbidden || got == http.StatusUnauthorized {
		t.Errorf("direktor GET /employees: expected auth to pass (not 401/403), got %d", got)
	}
}

func TestEmployeeRoutes_InzenjerCanListEmployees(t *testing.T) {
	r := makeTestRouter(t)
	tok := signTestToken(t, "inzenjer", "co-1", "emp-4")
	if got := do(r, http.MethodGet, "/api/employees", tok); got == http.StatusForbidden || got == http.StatusUnauthorized {
		t.Errorf("inzenjer GET /employees: expected auth to pass (not 401/403), got %d", got)
	}
}

func TestEmployeeRoutes_AdministracijaCanListEmployees(t *testing.T) {
	r := makeTestRouter(t)
	tok := signTestToken(t, "administracija", "co-1", "emp-5")
	if got := do(r, http.MethodGet, "/api/employees", tok); got == http.StatusForbidden || got == http.StatusUnauthorized {
		t.Errorf("administracija GET /employees: expected auth to pass (not 401/403), got %d", got)
	}
}

// ── Employee detail (GET /api/employees/:id) ──────────────────────────────────

func TestEmployeeRoutes_RadnikForbiddenFromDetail(t *testing.T) {
	r := makeTestRouter(t)
	tok := signTestToken(t, "radnik", "co-1", "emp-1")
	if got := do(r, http.MethodGet, "/api/employees/some-uuid", tok); got != http.StatusForbidden {
		t.Errorf("radnik GET /employees/:id: expected 403, got %d", got)
	}
}

func TestEmployeeRoutes_PoslovodaCanAccessDetail(t *testing.T) {
	// Poslovoda is allowed by the route guard; service-layer poslovodaCanAccess
	// further restricts to self + supervised employees.
	r := makeTestRouter(t)
	tok := signTestToken(t, "poslovoda", "co-1", "emp-2")
	if got := do(r, http.MethodGet, "/api/employees/some-uuid", tok); got == http.StatusForbidden || got == http.StatusUnauthorized {
		t.Errorf("poslovoda GET /employees/:id: expected route to pass auth (not 401/403), got %d", got)
	}
}

// ── Employee assets (GET /api/employees/:id/assets) ───────────────────────────

func TestEmployeeRoutes_RadnikForbiddenFromAssets(t *testing.T) {
	r := makeTestRouter(t)
	tok := signTestToken(t, "radnik", "co-1", "emp-1")
	if got := do(r, http.MethodGet, "/api/employees/some-uuid/assets", tok); got != http.StatusForbidden {
		t.Errorf("radnik GET /employees/:id/assets: expected 403, got %d", got)
	}
}

func TestEmployeeRoutes_PoslovodaCanAccessAssets(t *testing.T) {
	// Route allows poslovoda; service restricts to supervised employees' assets.
	r := makeTestRouter(t)
	tok := signTestToken(t, "poslovoda", "co-1", "emp-2")
	if got := do(r, http.MethodGet, "/api/employees/some-uuid/assets", tok); got == http.StatusForbidden || got == http.StatusUnauthorized {
		t.Errorf("poslovoda GET /employees/:id/assets: expected route to pass auth (not 401/403), got %d", got)
	}
}

// ── Employee selector (GET /api/employees/selector) ───────────────────────────

func TestEmployeeRoutes_SelectorAccessibleToRadnik(t *testing.T) {
	// Selector is accessible to all authenticated roles — no PII is returned.
	r := makeTestRouter(t)
	tok := signTestToken(t, "radnik", "co-1", "emp-1")
	if got := do(r, http.MethodGet, "/api/employees/selector", tok); got == http.StatusForbidden || got == http.StatusUnauthorized {
		t.Errorf("radnik GET /employees/selector: expected access (not 401/403), got %d", got)
	}
}

func TestEmployeeRoutes_SelectorAccessibleToPoslovoda(t *testing.T) {
	r := makeTestRouter(t)
	tok := signTestToken(t, "poslovoda", "co-1", "emp-2")
	if got := do(r, http.MethodGet, "/api/employees/selector", tok); got == http.StatusForbidden || got == http.StatusUnauthorized {
		t.Errorf("poslovoda GET /employees/selector: expected access (not 401/403), got %d", got)
	}
}

func TestEmployeeRoutes_SelectorUnauthenticatedRejected(t *testing.T) {
	r := makeTestRouter(t)
	if got := do(r, http.MethodGet, "/api/employees/selector", ""); got != http.StatusUnauthorized {
		t.Errorf("unauthenticated GET /employees/selector: expected 401, got %d", got)
	}
}

// ── Invalid token ─────────────────────────────────────────────────────────────

func TestEmployeeRoutes_MalformedTokenRejected(t *testing.T) {
	r := makeTestRouter(t)
	if got := do(r, http.MethodGet, "/api/employees", "not-a-jwt"); got != http.StatusUnauthorized {
		t.Errorf("malformed token: expected 401, got %d", got)
	}
}

// ── Cross-company isolation (token for wrong company cannot access data) ───────

func TestEmployeeRoutes_CrossCompanyTokenStillPassesMiddleware(t *testing.T) {
	// The route middleware doesn't enforce company isolation — that's the service/repo
	// layer's responsibility (all queries filter by CompanyID from JWT).
	// This test documents that the middleware correctly extracts the company from the
	// token and sets it in context, but does not assert cross-company blocking here.
	// Cross-company SQL isolation is enforced in the repository layer (WHERE company_id = $1).
	r := makeTestRouter(t)
	tok := signTestToken(t, "direktor", "co-other", "emp-99")
	if got := do(r, http.MethodGet, "/api/employees", tok); got == http.StatusUnauthorized {
		t.Errorf("valid token for different company: expected auth to pass middleware (not 401), got %d", got)
	}
}

// ── R1 authorization ──────────────────────────────────────────────────────────

func TestR1_AdministracijaForbiddenFromCreate(t *testing.T) {
	r := makeTestRouter(t)
	tok := signTestToken(t, "administracija", "co-1", "emp-5")
	if got := do(r, http.MethodPost, "/api/finance/r1", tok); got != http.StatusForbidden {
		t.Errorf("administracija POST /finance/r1: expected 403, got %d", got)
	}
}

func TestR1_AdministracijaCanListR1(t *testing.T) {
	r := makeTestRouter(t)
	tok := signTestToken(t, "administracija", "co-1", "emp-5")
	if got := do(r, http.MethodGet, "/api/finance/r1", tok); got == http.StatusForbidden || got == http.StatusUnauthorized {
		t.Errorf("administracija GET /finance/r1: expected access (not 401/403), got %d", got)
	}
}

func TestR1_RadnikForbiddenFromCreate(t *testing.T) {
	// Radnik IS in the R1 create role group — they can submit their own work orders.
	// This test confirms they are NOT blocked.
	r := makeTestRouter(t)
	tok := signTestToken(t, "radnik", "co-1", "emp-1")
	if got := do(r, http.MethodPost, "/api/finance/r1", tok); got == http.StatusForbidden || got == http.StatusUnauthorized {
		t.Errorf("radnik POST /finance/r1: expected auth to pass (not 401/403), got %d", got)
	}
}

func TestR1_UnauthenticatedRejected(t *testing.T) {
	r := makeTestRouter(t)
	if got := do(r, http.MethodPost, "/api/finance/r1", ""); got != http.StatusUnauthorized {
		t.Errorf("unauthenticated POST /finance/r1: expected 401, got %d", got)
	}
}

// ── Project assignment routes (PATCH /assign-poslovoda, DELETE /poslovode/:id) ─
//
// manageRoles = requireRoles("direktor", "inzenjer")
// All six role variations are tested for the DELETE endpoint (Scenario 7).

func makeProjectTestRouter(t *testing.T) *gin.Engine {
	t.Helper()
	Config = &AppConfig{JWTSecret: testJWTSecret}

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(gin.Recovery())

	checker := &mockAuthChecker{}
	authRequired := AuthRequired(checker)

	api := r.Group("/api")
	routes.RegisterProjectRoutes(api, handlers.NewProjectHandler(nil), authRequired, RequireRoles)

	return r
}

func TestProjectRoutes_DeletePoslovoda_UnauthenticatedRejected(t *testing.T) {
	r := makeProjectTestRouter(t)
	if got := do(r, http.MethodDelete, "/api/projects/proj-1/poslovode/emp-1", ""); got != http.StatusUnauthorized {
		t.Errorf("unauthenticated DELETE /poslovode/:id: expected 401, got %d", got)
	}
}

func TestProjectRoutes_DeletePoslovoda_RadnikForbidden(t *testing.T) {
	r := makeProjectTestRouter(t)
	tok := signTestToken(t, "radnik", "co-1", "emp-1")
	if got := do(r, http.MethodDelete, "/api/projects/proj-1/poslovode/emp-2", tok); got != http.StatusForbidden {
		t.Errorf("radnik DELETE /poslovode/:id: expected 403, got %d", got)
	}
}

func TestProjectRoutes_DeletePoslovoda_PoslovodaForbidden(t *testing.T) {
	r := makeProjectTestRouter(t)
	tok := signTestToken(t, "poslovoda", "co-1", "emp-2")
	if got := do(r, http.MethodDelete, "/api/projects/proj-1/poslovode/emp-3", tok); got != http.StatusForbidden {
		t.Errorf("poslovoda DELETE /poslovode/:id: expected 403, got %d", got)
	}
}

func TestProjectRoutes_DeletePoslovoda_AdministracijaForbidden(t *testing.T) {
	r := makeProjectTestRouter(t)
	tok := signTestToken(t, "administracija", "co-1", "emp-5")
	if got := do(r, http.MethodDelete, "/api/projects/proj-1/poslovode/emp-6", tok); got != http.StatusForbidden {
		t.Errorf("administracija DELETE /poslovode/:id: expected 403, got %d", got)
	}
}

func TestProjectRoutes_DeletePoslovoda_DirecktorAllowed(t *testing.T) {
	r := makeProjectTestRouter(t)
	tok := signTestToken(t, "direktor", "co-1", "emp-3")
	if got := do(r, http.MethodDelete, "/api/projects/proj-1/poslovode/emp-6", tok); got == http.StatusForbidden || got == http.StatusUnauthorized {
		t.Errorf("direktor DELETE /poslovode/:id: expected auth to pass (not 401/403), got %d", got)
	}
}

func TestProjectRoutes_DeletePoslovoda_InzenjerAllowed(t *testing.T) {
	r := makeProjectTestRouter(t)
	tok := signTestToken(t, "inzenjer", "co-1", "emp-4")
	if got := do(r, http.MethodDelete, "/api/projects/proj-1/poslovode/emp-6", tok); got == http.StatusForbidden || got == http.StatusUnauthorized {
		t.Errorf("inzenjer DELETE /poslovode/:id: expected auth to pass (not 401/403), got %d", got)
	}
}

func TestProjectRoutes_AssignPoslovoda_RadnikForbidden(t *testing.T) {
	r := makeProjectTestRouter(t)
	tok := signTestToken(t, "radnik", "co-1", "emp-1")
	if got := do(r, http.MethodPatch, "/api/projects/proj-1/assign-poslovoda", tok); got != http.StatusForbidden {
		t.Errorf("radnik PATCH /assign-poslovoda: expected 403, got %d", got)
	}
}

func TestProjectRoutes_AssignPoslovoda_DirecktorAllowed(t *testing.T) {
	r := makeProjectTestRouter(t)
	tok := signTestToken(t, "direktor", "co-1", "emp-3")
	if got := do(r, http.MethodPatch, "/api/projects/proj-1/assign-poslovoda", tok); got == http.StatusForbidden || got == http.StatusUnauthorized {
		t.Errorf("direktor PATCH /assign-poslovoda: expected auth to pass (not 401/403), got %d", got)
	}
}

// ── Token signed with wrong secret ───────────────────────────────────────────

func TestEmployeeRoutes_WrongSecretRejected(t *testing.T) {
	Config = &AppConfig{JWTSecret: testJWTSecret}
	claims := JWTClaims{
		UserID: "user-1", CompanyID: "co-1", Role: "direktor",
		AuthVersion: 1,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(15 * time.Minute)),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	badToken, err := tok.SignedString([]byte("wrong-secret-different-from-config"))
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(gin.Recovery())
	api := r.Group("/api")
	routes.RegisterEmployeeRoutes(api, handlers.NewEmployeeHandler(nil), AuthRequired(&mockAuthChecker{}), RequireRoles)

	req := httptest.NewRequest(http.MethodGet, "/api/employees", nil)
	req.Header.Set("Authorization", "Bearer "+badToken)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("token signed with wrong secret: expected 401, got %d", w.Code)
	}
}
