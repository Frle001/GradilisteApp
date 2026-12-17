package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/gradiliste/api/services"
)

func init() {
	gin.SetMode(gin.TestMode)
}

// ── respondPermError ──────────────────────────────────────────────────────────

// TestRespondPermError_StatusCodes verifies that each service error maps to the
// correct HTTP status code and error_code field.
func TestRespondPermError_StatusCodes(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{"not_found", services.ErrNotFound, http.StatusNotFound, ""},
		{"self_modify", services.ErrPermSelf, http.StatusForbidden, "self_modify"},
		{"target_inactive", services.ErrPermTargetInactive, http.StatusUnprocessableEntity, "target_inactive"},
		{"protected_role", services.ErrPermProtectedRole, http.StatusForbidden, "protected_role"},
		{"not_grantable", services.ErrPermNotGrantable, http.StatusUnprocessableEntity, "not_grantable"},
		{"not_deniable", services.ErrPermNotDeniable, http.StatusUnprocessableEntity, "not_deniable"},
		{"role_ceiling", services.ErrPermRoleCeiling, http.StatusUnprocessableEntity, "role_ceiling"},
		{"conflict", services.ErrPermConflict, http.StatusConflict, "conflict"},
		{"already_revoked", services.ErrPermAlreadyRevoked, http.StatusConflict, "already_revoked"},
		{"project_inactive", services.ErrPermProjectInactive, http.StatusUnprocessableEntity, "project_inactive"},
		{"project_not_found", services.ErrPermProjectNotFound, http.StatusNotFound, "project_not_found"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			respondPermError(c, tc.err)

			if w.Code != tc.wantStatus {
				t.Errorf("status = %d, want %d", w.Code, tc.wantStatus)
			}

			if tc.wantCode != "" {
				var body map[string]any
				if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
					t.Fatalf("decode body: %v", err)
				}
				if body["error_code"] != tc.wantCode {
					t.Errorf("error_code = %v, want %s", body["error_code"], tc.wantCode)
				}
			}
		})
	}
}

// TestRespondPermError_ValidationError verifies that a ValidationError maps to 400.
func TestRespondPermError_ValidationError(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	respondPermError(c, &services.ValidationError{Message: "field x is required"})
	if w.Code != http.StatusBadRequest {
		t.Errorf("ValidationError should map to 400, got %d", w.Code)
	}
}

// TestRespondPermError_UnknownError verifies that unknown errors map to 500.
func TestRespondPermError_UnknownError(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	respondPermError(c, services.ErrEmailInUse) // not a perm error
	if w.Code != http.StatusInternalServerError {
		t.Errorf("unknown error should map to 500, got %d", w.Code)
	}
}
