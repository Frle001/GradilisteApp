package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gradiliste/api/dto"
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

// ── CreateOverrideHTTPRequest date binding ────────────────────────────────────
//
// Root cause of Phase 3 HTTP 400: <input type="date"> returns "YYYY-MM-DD" but
// Go's encoding/json expects RFC 3339 for time.Time fields. Date-only strings
// are rejected by ShouldBindJSON, producing 400 "Invalid request".
// The frontend fix appends "T00:00:00Z" before sending.

// TestCreateOverrideHTTPRequest_DateOnlyStringRejected documents that the backend
// correctly rejects a date-only "YYYY-MM-DD" string in valid_from.
func TestCreateOverrideHTTPRequest_DateOnlyStringRejected(t *testing.T) {
	body := `{"permission_key":"foo","effect":"grant","valid_from":"2024-01-15"}`
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req

	var r dto.CreateOverrideHTTPRequest
	err := c.ShouldBindJSON(&r)
	if err == nil {
		t.Error("date-only string must be rejected — Go time.Time requires RFC 3339 (YYYY-MM-DDTHH:MM:SSZ)")
	}
}

// TestCreateOverrideHTTPRequest_RFC3339DateAccepted verifies that an RFC 3339
// datetime string is accepted and correctly parsed.
func TestCreateOverrideHTTPRequest_RFC3339DateAccepted(t *testing.T) {
	body := `{"permission_key":"foo","effect":"grant","valid_from":"2024-01-15T00:00:00Z"}`
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req

	var r dto.CreateOverrideHTTPRequest
	if err := c.ShouldBindJSON(&r); err != nil {
		t.Errorf("RFC 3339 datetime must be accepted by ShouldBindJSON: %v", err)
	}
	if r.ValidFrom == nil {
		t.Error("valid_from must be non-nil after RFC 3339 binding")
	}
	if r.ValidFrom.Year() != 2024 || r.ValidFrom.Month() != 1 || r.ValidFrom.Day() != 15 {
		t.Errorf("valid_from parsed incorrectly: got %v", r.ValidFrom)
	}
}

// TestCreateOverrideHTTPRequest_365DayBoundaryAccepted verifies that
// valid_from + 365 days exactly (using T00:00:00Z for both) is not rejected
// by JSON binding and passes the service-level duration guard.
// Uses 2023-01-15 (non-leap year) so +365 days = 2024-01-15 exactly.
func TestCreateOverrideHTTPRequest_365DayBoundaryAccepted(t *testing.T) {
	body := `{"permission_key":"foo","effect":"grant","valid_from":"2023-01-15T00:00:00Z","valid_until":"2024-01-15T00:00:00Z"}`
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req

	var r dto.CreateOverrideHTTPRequest
	if err := c.ShouldBindJSON(&r); err != nil {
		t.Fatalf("365-day boundary must bind: %v", err)
	}
	// Verify service-level guard: valid_until must NOT be strictly after valid_from + 365 days.
	if r.ValidFrom == nil || r.ValidUntil == nil {
		t.Fatal("both dates must be non-nil")
	}
	limit := r.ValidFrom.Add(365 * 24 * time.Hour)
	if r.ValidUntil.After(limit) {
		t.Errorf("valid_from + 365 days exactly should NOT exceed the service guard; limit=%v until=%v", limit, r.ValidUntil)
	}
}
