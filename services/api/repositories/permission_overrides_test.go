package repositories

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gradiliste/api/dto"
	"github.com/gradiliste/api/permissions"
)

// ── Migration 043 ─────────────────────────────────────────────────────────────

func TestMigration043_CreatesOverridesTable(t *testing.T) {
	data, err := os.ReadFile("../../../database/migrations/043_employee_permission_overrides.sql")
	if err != nil {
		t.Fatalf("migration 043 not found: %v", err)
	}
	content := string(data)

	// Table must be created.
	if !strings.Contains(content, "CREATE TABLE employee_permission_overrides") {
		t.Error("migration must CREATE TABLE employee_permission_overrides")
	}

	// All required columns.
	for _, col := range []string{
		"id", "company_id", "employee_id", "project_id",
		"permission_key", "effect", "valid_from", "valid_until",
		"granted_by", "reason", "created_at", "revoked_at", "revoked_by",
	} {
		if !strings.Contains(content, col) {
			t.Errorf("migration must include column %q", col)
		}
	}
}

func TestMigration043_CompoundFKIndexes(t *testing.T) {
	data, err := os.ReadFile("../../../database/migrations/043_employee_permission_overrides.sql")
	if err != nil {
		t.Fatalf("migration 043 not found: %v", err)
	}
	content := string(data)

	for _, idx := range []string{
		"uq_employees_id_company",
		"uq_projects_id_company",
		"uq_users_id_company",
	} {
		if !strings.Contains(content, idx) {
			t.Errorf("migration must create compound-unique index %q for FK tenant isolation", idx)
		}
	}
}

func TestMigration043_PartialUniqueIndexes(t *testing.T) {
	data, err := os.ReadFile("../../../database/migrations/043_employee_permission_overrides.sql")
	if err != nil {
		t.Fatalf("migration 043 not found: %v", err)
	}
	content := string(data)

	if !strings.Contains(content, "uq_epo_active_project") {
		t.Error("migration must create uq_epo_active_project partial unique index")
	}
	if !strings.Contains(content, "uq_epo_active_global") {
		t.Error("migration must create uq_epo_active_global partial unique index")
	}
	// Both must be partial (WHERE clause) so NULL project_id is handled correctly.
	projectIdx := strings.Index(content, "uq_epo_active_project")
	globalIdx := strings.Index(content, "uq_epo_active_global")
	if projectIdx >= 0 {
		after := content[projectIdx:]
		if !strings.Contains(after[:200], "WHERE") {
			t.Error("uq_epo_active_project must be a partial index (WHERE clause)")
		}
	}
	if globalIdx >= 0 {
		after := content[globalIdx:]
		if !strings.Contains(after[:200], "WHERE") {
			t.Error("uq_epo_active_global must be a partial index (WHERE clause)")
		}
	}
}

func TestMigration043_CheckConstraints(t *testing.T) {
	data, err := os.ReadFile("../../../database/migrations/043_employee_permission_overrides.sql")
	if err != nil {
		t.Fatalf("migration 043 not found: %v", err)
	}
	content := string(data)

	for _, constraint := range []string{
		"chk_epo_effect",
		"chk_epo_valid_range",
		"chk_epo_max_duration",
		"chk_epo_revocation_consistency",
		"chk_epo_revoked_after_created",
	} {
		if !strings.Contains(content, constraint) {
			t.Errorf("migration must define constraint %q", constraint)
		}
	}
}

func TestMigration043_WrappedInTransaction(t *testing.T) {
	data, err := os.ReadFile("../../../database/migrations/043_employee_permission_overrides.sql")
	if err != nil {
		t.Fatalf("migration 043 not found: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "BEGIN;") {
		t.Error("migration must start with BEGIN;")
	}
	if !strings.Contains(content, "COMMIT;") {
		t.Error("migration must end with COMMIT;")
	}
}

// ── SQL constant structure tests ──────────────────────────────────────────────
//
// These tests guard against accidental regression of the critical clauses in
// the permission override SQL constants without requiring a live database.

func TestOverrideInsertSQL_IncludesCompanyID(t *testing.T) {
	if !strings.Contains(overrideInsertSQL, "company_id") {
		t.Error("overrideInsertSQL must include company_id to enforce tenant isolation on insert")
	}
	if !strings.Contains(overrideInsertSQL, "$1::uuid") {
		t.Error("overrideInsertSQL must cast $1 (company_id) to uuid")
	}
}

func TestOverrideInsertSQL_ValidFromDefaultsToNow(t *testing.T) {
	if !strings.Contains(overrideInsertSQL, "COALESCE") {
		t.Error("overrideInsertSQL must COALESCE valid_from so a nil input defaults to now()")
	}
	if !strings.Contains(overrideInsertSQL, "now()") {
		t.Error("overrideInsertSQL COALESCE must fall back to now() for valid_from")
	}
}

func TestOverrideActiveSQL_FiltersRevoked(t *testing.T) {
	if !strings.Contains(overrideActiveSQL, "revoked_at IS NULL") {
		t.Error("overrideActiveSQL must filter out revoked overrides")
	}
}

func TestOverrideActiveSQL_FiltersTimeBounds(t *testing.T) {
	if !strings.Contains(overrideActiveSQL, "valid_from <= now()") {
		t.Error("overrideActiveSQL must exclude future-dated overrides (valid_from > now)")
	}
	if !strings.Contains(overrideActiveSQL, "valid_until IS NULL OR epo.valid_until > now()") {
		t.Error("overrideActiveSQL must exclude expired overrides while allowing permanent ones (NULL)")
	}
}

func TestOverrideActiveSQL_ScopedToCompanyAndEmployee(t *testing.T) {
	if !strings.Contains(overrideActiveSQL, "epo.company_id = $1::uuid") {
		t.Error("overrideActiveSQL must scope to company_id ($1)")
	}
	if !strings.Contains(overrideActiveSQL, "epo.employee_id = $2::uuid") {
		t.Error("overrideActiveSQL must scope to employee_id ($2)")
	}
}

func TestOverrideRevokeSQL_RequiresNullRevocation(t *testing.T) {
	if !strings.Contains(overrideRevokeSQL, "revoked_at IS NULL") {
		t.Error("overrideRevokeSQL must only update rows where revoked_at IS NULL — prevents double-revoke")
	}
}

func TestOverrideRevokeSQL_ScopedToCompany(t *testing.T) {
	if !strings.Contains(overrideRevokeSQL, "company_id = $2::uuid") {
		t.Error("overrideRevokeSQL must scope to company_id ($2) to prevent cross-company revocation")
	}
}

func TestOverrideGetByIDSQL_ScopedToCompany(t *testing.T) {
	if !strings.Contains(overrideGetByIDSQL, "epo.company_id = $2::uuid") {
		t.Error("overrideGetByIDSQL must scope to company_id ($2) to prevent cross-company reads")
	}
}

func TestOverrideSelectCols_IncludesGrantedByName(t *testing.T) {
	if !strings.Contains(overrideSelectCols, "granted_by_name") {
		t.Error("overrideSelectCols must include the granted_by_name derived column for display")
	}
	if !strings.Contains(overrideSelectCols, "COALESCE") {
		t.Error("overrideSelectCols must COALESCE granted_by name so deleted users don't produce NULLs")
	}
}

func TestOverrideJoin_LeftJoinsGrantedBy(t *testing.T) {
	if !strings.Contains(overrideJoin, "LEFT JOIN users gu") {
		t.Error("overrideJoin must LEFT JOIN users to handle deleted grantors gracefully")
	}
	if !strings.Contains(overrideJoin, "LEFT JOIN employees ge") {
		t.Error("overrideJoin must LEFT JOIN employees to resolve grantor display name")
	}
	// The join must be company-scoped to prevent cross-company name leakage.
	if !strings.Contains(overrideJoin, "gu.company_id = epo.company_id") {
		t.Error("overrideJoin users join must include company_id guard to prevent cross-company data leakage")
	}
	if !strings.Contains(overrideJoin, "ge.company_id = epo.company_id") {
		t.Error("overrideJoin employees join must include company_id guard to prevent cross-company data leakage")
	}
}

// ── Permission catalogue tests ────────────────────────────────────────────────

func TestCatalogue_AllKeysAreUnique(t *testing.T) {
	seen := make(map[permissions.Key]bool)
	for _, d := range permissions.All() {
		if seen[d.Key] {
			t.Errorf("duplicate key in catalogue: %q", d.Key)
		}
		seen[d.Key] = true
	}
}

func TestCatalogue_LookupRoundtrips(t *testing.T) {
	for _, d := range permissions.All() {
		got, ok := permissions.Lookup(d.Key)
		if !ok {
			t.Errorf("Lookup(%q) returned false", d.Key)
		}
		if got.Key != d.Key {
			t.Errorf("Lookup(%q).Key = %q, want %q", d.Key, got.Key, d.Key)
		}
	}
}

func TestCatalogue_LookupMissingKeyReturnsFalse(t *testing.T) {
	_, ok := permissions.Lookup("nonexistent.key")
	if ok {
		t.Error("Lookup of nonexistent key must return false")
	}
}

func TestCatalogue_IsGrantableMatchesAllowGrant(t *testing.T) {
	for _, d := range permissions.All() {
		if permissions.IsGrantable(d.Key) != d.AllowGrant {
			t.Errorf("IsGrantable(%q) = %v, but AllowGrant = %v", d.Key, permissions.IsGrantable(d.Key), d.AllowGrant)
		}
	}
}

func TestCatalogue_IsDeniableMatchesAllowDeny(t *testing.T) {
	for _, d := range permissions.All() {
		if permissions.IsDeniable(d.Key) != d.AllowDeny {
			t.Errorf("IsDeniable(%q) = %v, but AllowDeny = %v", d.Key, permissions.IsDeniable(d.Key), d.AllowDeny)
		}
	}
}

func TestCatalogue_WorkerHoursSubmitTeamNotGrantable(t *testing.T) {
	// WorkerHoursSubmitTeam is poslovoda-only by design; granting it via
	// override would bypass the project-assignment check.
	if permissions.IsGrantable(permissions.WorkerHoursSubmitTeam) {
		t.Error("WorkerHoursSubmitTeam must not be grantable — use project assignment to give this access")
	}
}

func TestCatalogue_AllDefinitionsHaveLabels(t *testing.T) {
	for _, d := range permissions.All() {
		if d.Label == "" {
			t.Errorf("permission %q has no Croatian label", d.Key)
		}
		if d.Description == "" {
			t.Errorf("permission %q has no description", d.Key)
		}
	}
}

func TestCatalogue_ScopeValuesAreValid(t *testing.T) {
	for _, d := range permissions.All() {
		if d.Scope != permissions.ScopeGlobal && d.Scope != permissions.ScopeProject {
			t.Errorf("permission %q has invalid scope %q", d.Key, d.Scope)
		}
	}
}

func TestCatalogue_AllDefinitionsHaveEligibleRoles(t *testing.T) {
	for _, d := range permissions.All() {
		if len(d.EligibleRoles) == 0 {
			t.Errorf("permission %q has no eligible roles — a permission nobody holds by default is pointless", d.Key)
		}
	}
}

// ── DTO logic tests ───────────────────────────────────────────────────────────

func TestPermissionOverride_IsActive_RevokedReturnsFalse(t *testing.T) {
	now := time.Now()
	revokedAt := now.Add(-time.Minute)
	o := dto.PermissionOverride{
		ValidFrom: now.Add(-time.Hour),
		RevokedAt: &revokedAt,
	}
	if o.IsActive(now) {
		t.Error("IsActive must return false for a revoked override")
	}
}

func TestPermissionOverride_IsActive_FutureDatedReturnsFalse(t *testing.T) {
	now := time.Now()
	o := dto.PermissionOverride{
		ValidFrom: now.Add(time.Hour), // starts in the future
	}
	if o.IsActive(now) {
		t.Error("IsActive must return false when valid_from is in the future")
	}
}

func TestPermissionOverride_IsActive_ExpiredReturnsFalse(t *testing.T) {
	now := time.Now()
	until := now.Add(-time.Second) // expired one second ago
	o := dto.PermissionOverride{
		ValidFrom:  now.Add(-time.Hour),
		ValidUntil: &until,
	}
	if o.IsActive(now) {
		t.Error("IsActive must return false when valid_until has passed")
	}
}

func TestPermissionOverride_IsActive_PermanentReturnsTrue(t *testing.T) {
	now := time.Now()
	o := dto.PermissionOverride{
		ValidFrom:  now.Add(-time.Hour),
		ValidUntil: nil, // permanent
	}
	if !o.IsActive(now) {
		t.Error("IsActive must return true for a permanent, unrevoked override that has started")
	}
}

func TestPermissionOverride_IsActive_TemporaryValidReturnsTrue(t *testing.T) {
	now := time.Now()
	until := now.Add(time.Hour)
	o := dto.PermissionOverride{
		ValidFrom:  now.Add(-time.Minute),
		ValidUntil: &until,
	}
	if !o.IsActive(now) {
		t.Error("IsActive must return true for a temporary override within its validity window")
	}
}

// ── isUniqueViolation helper ──────────────────────────────────────────────────

type fakePgErr struct{ code string }

func (e *fakePgErr) Error() string    { return "pq error " + e.code }
func (e *fakePgErr) SQLState() string { return e.code }

func TestIsUniqueViolation_Code23505ReturnsTrue(t *testing.T) {
	err := &fakePgErr{code: "23505"}
	if !isUniqueViolation(err) {
		t.Error("isUniqueViolation must return true for SQLState 23505")
	}
}

func TestIsUniqueViolation_OtherCodeReturnsFalse(t *testing.T) {
	err := &fakePgErr{code: "23503"} // foreign_key_violation
	if isUniqueViolation(err) {
		t.Error("isUniqueViolation must return false for non-unique-violation error codes")
	}
}

func TestIsUniqueViolation_NilErrReturnsFalse(t *testing.T) {
	// errors.As on nil won't match any type — ensure it doesn't panic.
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("isUniqueViolation panicked on a plain error: %v", r)
		}
	}()
	plainErr := fmt.Errorf("not a pg error")
	if isUniqueViolation(plainErr) {
		t.Error("isUniqueViolation must return false for a non-pg error")
	}
}

// ── Migration 044 ─────────────────────────────────────────────────────────────

func TestMigration044_DropsOldConstraintAddsNew(t *testing.T) {
	data, err := os.ReadFile("../../../database/migrations/044_fix_revocation_constraint.sql")
	if err != nil {
		t.Fatalf("migration 044 not found: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "DROP CONSTRAINT") || !strings.Contains(content, "chk_epo_revoked_after_start") {
		t.Error("migration 044 must DROP old chk_epo_revoked_after_start constraint")
	}
	if !strings.Contains(content, "chk_epo_revoked_after_created") {
		t.Error("migration 044 must add new chk_epo_revoked_after_created constraint")
	}
	if !strings.Contains(content, "revoked_at >= created_at") {
		t.Error("new constraint must use >= created_at to allow immediate revocation")
	}
}

// ── Revocation constraint semantics ──────────────────────────────────────────

func TestMigration043_RevocationConstraintUsesCreatedAt(t *testing.T) {
	data, err := os.ReadFile("../../../database/migrations/043_employee_permission_overrides.sql")
	if err != nil {
		t.Fatalf("migration 043 not found: %v", err)
	}
	content := string(data)

	if strings.Contains(content, "chk_epo_revoked_after_start") {
		t.Error("migration 043 must NOT contain the old chk_epo_revoked_after_start constraint — it was replaced by chk_epo_revoked_after_created")
	}
	if !strings.Contains(content, "chk_epo_revoked_after_created") {
		t.Error("migration 043 must contain chk_epo_revoked_after_created")
	}
	if !strings.Contains(content, "revoked_at >= created_at") {
		t.Error("revocation constraint must use >= created_at to allow immediate revocation")
	}
}

// ── scanOverrides nil-slice regression ───────────────────────────────────────
//
// Root cause of Phase 3 runtime crash: encoding/json marshals a nil Go slice as
// JSON "null" rather than "[]". When ListActiveOverrides or ListHistory return
// nil (no rows), the handler emits {"overrides":null} and the frontend crashes
// on overrides.length. The fix is make([]dto.PermissionOverride, 0) in scanOverrides.

// TestScanOverrides_NilVsEmptySliceJsonEncoding documents the encoding
// difference that caused the crash and verifies that an initialised empty
// slice always produces "[]" rather than "null".
func TestScanOverrides_NilVsEmptySliceJsonEncoding(t *testing.T) {
	// A nil slice is the pre-fix behaviour from `var out []dto.PermissionOverride`.
	var nilSlice []dto.PermissionOverride
	nilJSON, err := json.Marshal(nilSlice)
	if err != nil {
		t.Fatalf("json.Marshal nil slice: %v", err)
	}
	if string(nilJSON) != "null" {
		t.Errorf("test assumption: nil slice must marshal as \"null\", got %q", string(nilJSON))
	}

	// make([]T, 0) is the post-fix behaviour; it must marshal as "[]".
	emptySlice := make([]dto.PermissionOverride, 0)
	emptyJSON, err := json.Marshal(emptySlice)
	if err != nil {
		t.Fatalf("json.Marshal empty slice: %v", err)
	}
	if string(emptyJSON) != "[]" {
		t.Errorf("make([]dto.PermissionOverride, 0) must marshal as \"[]\", got %q", string(emptyJSON))
	}
}

// TestScanOverrides_PopulatedSliceMarshalsSingle verifies that a slice with one
// element marshals as a JSON array with one object (populated path regression).
func TestScanOverrides_PopulatedSliceMarshalsSingle(t *testing.T) {
	now := time.Now()
	overrides := []dto.PermissionOverride{{
		ID:            "00000000-0000-0000-0000-000000000001",
		CompanyID:     "00000000-0000-0000-0000-000000000002",
		EmployeeID:    "00000000-0000-0000-0000-000000000003",
		PermissionKey: "reports.daily.create",
		Effect:        "grant",
		ValidFrom:     now,
	}}
	b, err := json.Marshal(overrides)
	if err != nil {
		t.Fatalf("json.Marshal populated slice: %v", err)
	}
	s := string(b)
	if s[0] != '[' || s[len(s)-1] != ']' {
		t.Errorf("populated override slice must marshal as a JSON array, got %q", s)
	}
}

// ── ReplaceExpired SQL constants ──────────────────────────────────────────────

func TestOverrideCheckExpiredSQL_ScopedToCompany(t *testing.T) {
	if !strings.Contains(overrideCheckExpiredSQL, "company_id = $2::uuid") {
		t.Error("overrideCheckExpiredSQL must scope to company_id ($2) to prevent cross-company reads")
	}
	if !strings.Contains(overrideCheckExpiredSQL, "FOR UPDATE") {
		t.Error("overrideCheckExpiredSQL must use FOR UPDATE to serialise concurrent replace attempts")
	}
}

func TestOverrideRevokeByIDSQL_ScopedToCompany(t *testing.T) {
	if !strings.Contains(overrideRevokeByIDSQL, "company_id = $2::uuid") {
		t.Error("overrideRevokeByIDSQL must scope to company_id ($2)")
	}
	if !strings.Contains(overrideRevokeByIDSQL, "revoked_by = $3::uuid") {
		t.Error("overrideRevokeByIDSQL must record revoker ($3)")
	}
}

// ── ErrNotExpired sentinel ────────────────────────────────────────────────────

func TestErrNotExpired_IsDistinctFromErrOverrideNotFound(t *testing.T) {
	if errors.Is(ErrNotExpired, ErrOverrideNotFound) {
		t.Error("ErrNotExpired must be distinct from ErrOverrideNotFound")
	}
	if errors.Is(ErrNotExpired, ErrOverrideDuplicate) {
		t.Error("ErrNotExpired must be distinct from ErrOverrideDuplicate")
	}
}
