// Package permissions defines the centralized permission catalogue.
//
// This catalogue is a read-only registry — it describes what can be granted
// or denied via employee_permission_overrides, and which roles hold each
// permission by default. It does NOT enforce anything yet; enforcement is
// introduced in Phase 2.2 when the PermissionChecker is wired into handlers.
//
// Design rules:
//   - Permission keys are stable identifiers (changing a key is a migration).
//   - Only operational permissions appear here; protected financial and
//     administrative permissions remain as hardcoded RequireRoles guards.
//   - EligibleRoles lists the roles that hold the permission by default.
//     An override can GRANT it to a role that is not listed, or DENY it to
//     one that is, subject to ceiling constraints.
//   - Ceiling is the minimum role required; no override can grant a
//     permission to a role below the ceiling.
//   - AllowGrant / AllowDeny indicate whether the system accepts new
//     overrides of each type for this key. Protected keys have both false.
package permissions

// Key is a stable permission identifier. Using typed string prevents
// passing arbitrary strings where a permission key is expected.
type Key = string

const (
	// ── Projects ──────────────────────────────────────────────────────────────

	// ProjectsView: read a project's details and assignment list.
	// Default: direktor, inzenjer, poslovoda, radnik.
	// Overridable: grant to restrict-access scenarios (future B1/B2).
	ProjectsView Key = "projects.view"

	// ── Material purchases ────────────────────────────────────────────────────

	// MaterialPurchaseCreate: submit a new material purchase form.
	// Default: direktor, inzenjer, poslovoda.
	// Overridable: deny a specific poslovoda on a project (pre-B1 safety valve).
	MaterialPurchaseCreate Key = "materials.purchase.create"

	// ── Daily reports ─────────────────────────────────────────────────────────

	// DailyReportCreate: create a new daily report.
	// Default: direktor, inzenjer, poslovoda.
	// Overridable: grant to a radnik (edge case), deny a poslovoda on a project.
	DailyReportCreate Key = "daily_reports.create"

	// DailyReportEditOwn: edit a report you authored while it is still pending.
	// Default: direktor, inzenjer, poslovoda.
	DailyReportEditOwn Key = "daily_reports.edit_own"

	// ── Worker hours ──────────────────────────────────────────────────────────

	// WorkerHoursSubmitOwn: submit your own worked hours.
	// Default: radnik, poslovoda.
	WorkerHoursSubmitOwn Key = "worker_hours.submit_own"

	// WorkerHoursSubmitTeam: submit hours on behalf of supervised workers.
	// Default: poslovoda only (uses POST /worker-hours same as submit_own;
	// service checks whether submitted employee_id == caller or is supervised).
	WorkerHoursSubmitTeam Key = "worker_hours.submit_team"

	// ── Warehouse ─────────────────────────────────────────────────────────────

	// WarehouseIssue: issue materials from the warehouse to a project.
	// Default: direktor, inzenjer, administracija, poslovoda.
	WarehouseIssue Key = "warehouse.issue"

	// WarehouseReturn: return materials from a project to the warehouse.
	// Default: direktor, inzenjer, administracija, poslovoda.
	WarehouseReturn Key = "warehouse.return"

	// ── Project documents ─────────────────────────────────────────────────────

	// DocumentsView: view and download project documents.
	// Default: direktor, inzenjer, poslovoda, radnik.
	DocumentsView Key = "documents.view"

	// DocumentsUpload: upload new documents to a project.
	// Default: direktor, inzenjer only.
	// Overridable: grant to a trusted poslovoda on a specific project.
	DocumentsUpload Key = "documents.upload"
)

// Scope describes whether a permission is evaluated per-project or globally.
type Scope string

const (
	ScopeGlobal  Scope = "global"
	ScopeProject Scope = "project"
)

// Definition describes a single permission in the catalogue.
type Definition struct {
	Key         Key
	Label       string // Croatian display label
	Description string
	Scope       Scope
	// EligibleRoles holds the roles that have this permission by default.
	// An override can expand or restrict this for specific employees.
	EligibleRoles []string
	// Ceiling is the minimum role required to hold this permission at all.
	// An override cannot grant this permission to a role below the ceiling.
	// Empty string means no ceiling (any role may receive it via override).
	Ceiling string
	// AllowGrant: whether a "allow" override can be created for this key.
	AllowGrant bool
	// AllowDeny: whether a "deny" override can be created for this key.
	AllowDeny bool
	// Enforced indicates that the permission is actively checked in the
	// corresponding operational module. False means the catalogue entry exists
	// and overrides can be recorded, but the module has not yet been wired to
	// the evaluator — overrides have no operational effect yet.
	Enforced bool
}

// All returns the full permission catalogue.
// The slice is ordered by module then by specificity.
func All() []Definition {
	return catalogue
}

// Lookup returns the Definition for a key, and whether it was found.
func Lookup(key Key) (Definition, bool) {
	d, ok := catalogueIndex[key]
	return d, ok
}

// IsGrantable reports whether the given key accepts a new grant override.
func IsGrantable(key Key) bool {
	d, ok := catalogueIndex[key]
	return ok && d.AllowGrant
}

// IsDeniable reports whether the given key accepts a new deny override.
func IsDeniable(key Key) bool {
	d, ok := catalogueIndex[key]
	return ok && d.AllowDeny
}

var catalogue = []Definition{
	{
		Key:           ProjectsView,
		Label:         "Pregled projekata",
		Description:   "Čitanje detalja projekta i liste dodjela",
		Scope:         ScopeProject,
		EligibleRoles: []string{"direktor", "inzenjer", "poslovoda", "radnik"},
		Ceiling:       "",
		AllowGrant:    true,
		AllowDeny:     true,
	},
	{
		Key:           MaterialPurchaseCreate,
		Label:         "Upis materijala: kreiranje",
		Description:   "Predaja novog naloga za nabavu materijala",
		Scope:         ScopeProject,
		EligibleRoles: []string{"direktor", "inzenjer", "poslovoda"},
		Ceiling:       "",
		AllowGrant:    true,
		AllowDeny:     true,
		Enforced:      true,
	},
	{
		Key:           DailyReportCreate,
		Label:         "Dnevni izvještaj: kreiranje",
		Description:   "Kreiranje novog dnevnog izvještaja o radu",
		Scope:         ScopeProject,
		EligibleRoles: []string{"direktor", "inzenjer", "poslovoda"},
		Ceiling:       "",
		AllowGrant:    true,
		AllowDeny:     true,
		Enforced:      true,
	},
	{
		Key:           DailyReportEditOwn,
		Label:         "Dnevni izvještaj: uređivanje vlastitih",
		Description:   "Izmjena vlastitog neodobrenog dnevnog izvještaja",
		Scope:         ScopeGlobal,
		EligibleRoles: []string{"direktor", "inzenjer", "poslovoda"},
		Ceiling:       "",
		AllowGrant:    true,
		AllowDeny:     true,
		Enforced:      true,
	},
	{
		Key:           WorkerHoursSubmitOwn,
		Label:         "Radni sati: unos vlastitih",
		Description:   "Predaja vlastitih radnih sati",
		Scope:         ScopeGlobal,
		EligibleRoles: []string{"radnik", "poslovoda"},
		Ceiling:       "",
		AllowGrant:    true,
		AllowDeny:     true,
		Enforced:      true,
	},
	{
		Key:           WorkerHoursSubmitTeam,
		Label:         "Radni sati: unos za tim",
		Description:   "Predaja radnih sati u ime nadziranih radnika",
		Scope:         ScopeProject,
		EligibleRoles: []string{"poslovoda"},
		Ceiling:       "poslovoda",
		AllowGrant:    false, // only poslovoda can hold this by design; use project assignment instead
		AllowDeny:     true,
		Enforced:      true,
	},
	{
		Key:           WarehouseIssue,
		Label:         "Skladište: izdavanje materijala",
		Description:   "Izdavanje materijala iz skladišta na projekt",
		Scope:         ScopeProject,
		EligibleRoles: []string{"direktor", "inzenjer", "administracija", "poslovoda"},
		Ceiling:       "",
		AllowGrant:    true,
		AllowDeny:     true,
	},
	{
		Key:           WarehouseReturn,
		Label:         "Skladište: povrat materijala",
		Description:   "Povrat materijala s projekta u skladište",
		Scope:         ScopeProject,
		EligibleRoles: []string{"direktor", "inzenjer", "administracija", "poslovoda"},
		Ceiling:       "",
		AllowGrant:    true,
		AllowDeny:     true,
	},
	{
		Key:           DocumentsView,
		Label:         "Dokumenti: pregled",
		Description:   "Pregled i preuzimanje projektnih dokumenata",
		Scope:         ScopeProject,
		EligibleRoles: []string{"direktor", "inzenjer", "poslovoda", "radnik"},
		Ceiling:       "",
		AllowGrant:    true,
		AllowDeny:     true,
	},
	{
		Key:           DocumentsUpload,
		Label:         "Dokumenti: upload",
		Description:   "Dodavanje novih dokumenata na projekt",
		Scope:         ScopeProject,
		EligibleRoles: []string{"direktor", "inzenjer"},
		Ceiling:       "",
		AllowGrant:    true,
		AllowDeny:     false, // direktor/inzenjer ceiling; deny not needed
	},
}

// catalogueIndex is built once at package init for O(1) lookups.
var catalogueIndex = func() map[Key]Definition {
	m := make(map[Key]Definition, len(catalogue))
	for _, d := range catalogue {
		m[d.Key] = d
	}
	return m
}()
