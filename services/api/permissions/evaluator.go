package permissions

import (
	"context"
	"time"

	"github.com/gradiliste/api/dto"
)

// Clock returns the current time. Pass nil to NewEvaluator to use time.Now.
type Clock func() time.Time

// EvaluatorActor carries trusted backend identity derived from a validated JWT.
// Callers MUST construct this only from appctx.AuthContext set by AuthRequired()
// middleware. Never accept these field values from client-supplied request data.
type EvaluatorActor struct {
	EmployeeID string // from JWT; empty if user has no linked employee record
	CompanyID  string // from JWT; never from request body
	Role       string // from JWT; reflects DB state at last auth_version increment
	Active     bool   // true when middleware verified the user is active
}

// ActorFromAuth builds an EvaluatorActor from middleware-verified JWT claims.
// Active is set to true because AuthRequired() already performed the DB active check.
func ActorFromAuth(employeeID, companyID, role string) EvaluatorActor {
	return EvaluatorActor{EmployeeID: employeeID, CompanyID: companyID, Role: role, Active: true}
}

// PermissionRequest specifies what to evaluate.
type PermissionRequest struct {
	Actor     EvaluatorActor
	Key       Key
	ProjectID *string // nil = company-wide (global) evaluation
}

// DecisionSource identifies which resolution step produced the decision.
type DecisionSource string

const (
	// Identity and infrastructure failures (always deny).
	SourceInactiveEmployee DecisionSource = "inactive_employee" // step 1
	SourceCrossCompany     DecisionSource = "cross_company"     // step 2
	SourceUnknownKey       DecisionSource = "unknown_key"       // step 3
	SourceInvalidScope     DecisionSource = "invalid_scope"     // step 3
	SourceRoleCeiling      DecisionSource = "role_ceiling"      // step 4
	SourceBusinessRule     DecisionSource = "business_rule"     // step 5
	SourceRepositoryError  DecisionSource = "repository_error"  // infrastructure

	// Override decisions.
	SourceExplicitDeny  DecisionSource = "explicit_deny"  // step 6
	SourceExplicitGrant DecisionSource = "explicit_grant" // step 7

	// Baseline decisions.
	SourceRoleDefault  DecisionSource = "role_default"  // step 8: eligible by role, no assignment needed
	SourceAssignment   DecisionSource = "assignment"    // step 8: eligible by role and project assignment
	SourceNoPermission DecisionSource = "no_permission" // step 9: default deny
)

// PermissionDecision is the outcome of a permission evaluation.
type PermissionDecision struct {
	Allowed           bool
	Source            DecisionSource
	Key               Key
	ProjectID         *string
	MatchedOverrideID *string    // set when Source is SourceExplicitGrant or SourceExplicitDeny
	ValidUntil        *time.Time // expiry of the matched override; nil = permanent or N/A
}

// EffectivePermissionEntry pairs a catalogue definition with its evaluated decision.
type EffectivePermissionEntry struct {
	Definition Definition
	Decision   PermissionDecision
}

// BusinessRule is a mandatory non-overridable authorization check injected at
// construction time. If it returns false, the request is denied with SourceBusinessRule.
// Rules must be deterministic and must not perform I/O.
// Rules are evaluated in step 5 — after ceiling checks and before override lookups —
// so they cannot be bypassed by an explicit grant.
type BusinessRule func(req PermissionRequest) bool

// ── Repository interfaces ─────────────────────────────────────────────────────

type overrideProvider interface {
	GetActiveForEmployee(ctx context.Context, companyID, employeeID string) ([]dto.PermissionOverride, error)
}

type assignmentProvider interface {
	IsAssigned(ctx context.Context, companyID, projectID, employeeID, roleOnProject string) (bool, error)
	// GetAssignmentsForEmployee returns all active project assignments for an employee.
	// Called by EvaluateBatch to avoid an N+1 query pattern.
	GetAssignmentsForEmployee(ctx context.Context, companyID, employeeID string) ([]dto.ProjectAssignmentRef, error)
}

// ── Evaluator interface ───────────────────────────────────────────────────────

// PermissionEvaluator evaluates access decisions for a given actor and permission key.
type PermissionEvaluator interface {
	// Evaluate resolves a single permission request using the 9-step resolution order.
	// Infrastructure errors fail closed: Allowed=false, Source=SourceRepositoryError.
	Evaluate(ctx context.Context, req PermissionRequest) PermissionDecision

	// EvaluateBatch resolves one actor+key across multiple projects.
	// Overrides are fetched once; for assignment-restricted roles, assignments are
	// also fetched once to avoid an N+1 query pattern.
	// The returned map is keyed by projectID.
	EvaluateBatch(ctx context.Context, actor EvaluatorActor, key Key, projectIDs []string) map[string]PermissionDecision

	// EffectivePermissions returns a preview of all catalogue permissions for an actor
	// scoped to the given project (nil = global/company-wide preview).
	// Overrides are fetched once and reused across all keys.
	// Project-scoped permissions evaluated with nil projectID return SourceInvalidScope.
	// Results are ordered by catalogue order.
	EffectivePermissions(ctx context.Context, actor EvaluatorActor, projectID *string) []EffectivePermissionEntry
}

// ── evaluator implementation ──────────────────────────────────────────────────

type evaluator struct {
	overrides   overrideProvider
	assignments assignmentProvider
	rules       []BusinessRule
	clock       Clock
}

// NewEvaluator constructs a PermissionEvaluator.
// clock may be nil (defaults to time.Now).
// rules may be nil or empty (no mandatory rules beyond catalogue constraints).
func NewEvaluator(overrides overrideProvider, assignments assignmentProvider, rules []BusinessRule, clock Clock) PermissionEvaluator {
	if clock == nil {
		clock = time.Now
	}
	return &evaluator{overrides: overrides, assignments: assignments, rules: rules, clock: clock}
}

// Evaluate resolves a single permission request using the approved 9-step resolution.
func (e *evaluator) Evaluate(ctx context.Context, req PermissionRequest) PermissionDecision {
	now := e.clock()

	// Step 1 — Active employee identity.
	if !req.Actor.Active || req.Actor.EmployeeID == "" {
		return deny(req, SourceInactiveEmployee)
	}
	// Step 2 — Company isolation.
	if req.Actor.CompanyID == "" {
		return deny(req, SourceCrossCompany)
	}
	// Step 3 — Catalogue validation.
	def, ok := Lookup(req.Key)
	if !ok {
		return deny(req, SourceUnknownKey)
	}
	if def.Scope == ScopeGlobal && req.ProjectID != nil {
		return deny(req, SourceInvalidScope)
	}
	if def.Scope == ScopeProject && req.ProjectID == nil {
		return deny(req, SourceInvalidScope)
	}
	// Step 4 — Role ceiling.
	if def.Ceiling != "" && !roleAtOrAboveCeiling(req.Actor.Role, def.Ceiling) {
		return deny(req, SourceRoleCeiling)
	}
	// Step 5 — Mandatory business rules (run before override lookup; cannot be bypassed by grant).
	for _, rule := range e.rules {
		if !rule(req) {
			return deny(req, SourceBusinessRule)
		}
	}
	// Steps 6–7 — Override lookup.
	activeOverrides, err := e.overrides.GetActiveForEmployee(ctx, req.Actor.CompanyID, req.Actor.EmployeeID)
	if err != nil {
		return deny(req, SourceRepositoryError)
	}
	applicable := filterApplicable(activeOverrides, req.Key, req.ProjectID, now)
	// Step 6 — Explicit denial wins over all grants, regardless of scope.
	for _, o := range applicable {
		if o.Effect == "deny" {
			id := o.ID
			return PermissionDecision{Allowed: false, Source: SourceExplicitDeny, Key: req.Key, ProjectID: req.ProjectID, MatchedOverrideID: &id, ValidUntil: o.ValidUntil}
		}
	}
	// Step 7 — Explicit grant.
	for _, o := range applicable {
		if o.Effect == "allow" {
			id := o.ID
			return PermissionDecision{Allowed: true, Source: SourceExplicitGrant, Key: req.Key, ProjectID: req.ProjectID, MatchedOverrideID: &id, ValidUntil: o.ValidUntil}
		}
	}
	// Step 8 — Role defaults and project assignment.
	if isEligibleByRole(req.Actor.Role, def.EligibleRoles) {
		if def.Scope == ScopeGlobal || !roleRequiresAssignment(req.Actor.Role) {
			return allow(req, SourceRoleDefault)
		}
		if req.ProjectID != nil {
			projRole := roleToProjectRole(req.Actor.Role)
			assigned, err := e.assignments.IsAssigned(ctx, req.Actor.CompanyID, *req.ProjectID, req.Actor.EmployeeID, projRole)
			if err != nil {
				return deny(req, SourceRepositoryError)
			}
			if assigned {
				return allow(req, SourceAssignment)
			}
		}
	}
	// Step 9 — Default deny.
	return deny(req, SourceNoPermission)
}

// EvaluateBatch resolves one actor+key across multiple projects, loading
// overrides once and assignments once to avoid N+1 queries.
func (e *evaluator) EvaluateBatch(ctx context.Context, actor EvaluatorActor, key Key, projectIDs []string) map[string]PermissionDecision {
	now := e.clock()
	results := make(map[string]PermissionDecision, len(projectIDs))
	if len(projectIDs) == 0 {
		return results
	}

	// Steps 1–4 are project-independent; short-circuit once for all projects.
	if !actor.Active || actor.EmployeeID == "" {
		for _, pid := range projectIDs {
			pid := pid
			results[pid] = deny(PermissionRequest{Actor: actor, Key: key, ProjectID: &pid}, SourceInactiveEmployee)
		}
		return results
	}
	if actor.CompanyID == "" {
		for _, pid := range projectIDs {
			pid := pid
			results[pid] = deny(PermissionRequest{Actor: actor, Key: key, ProjectID: &pid}, SourceCrossCompany)
		}
		return results
	}
	def, ok := Lookup(key)
	if !ok {
		for _, pid := range projectIDs {
			pid := pid
			results[pid] = deny(PermissionRequest{Actor: actor, Key: key, ProjectID: &pid}, SourceUnknownKey)
		}
		return results
	}
	if def.Ceiling != "" && !roleAtOrAboveCeiling(actor.Role, def.Ceiling) {
		for _, pid := range projectIDs {
			pid := pid
			results[pid] = deny(PermissionRequest{Actor: actor, Key: key, ProjectID: &pid}, SourceRoleCeiling)
		}
		return results
	}

	// Load overrides once.
	activeOverrides, err := e.overrides.GetActiveForEmployee(ctx, actor.CompanyID, actor.EmployeeID)
	if err != nil {
		for _, pid := range projectIDs {
			pid := pid
			results[pid] = deny(PermissionRequest{Actor: actor, Key: key, ProjectID: &pid}, SourceRepositoryError)
		}
		return results
	}

	// Load assignments once for assignment-restricted roles on project-scoped permissions.
	var assignmentSet map[string]bool
	if def.Scope == ScopeProject && roleRequiresAssignment(actor.Role) {
		refs, err := e.assignments.GetAssignmentsForEmployee(ctx, actor.CompanyID, actor.EmployeeID)
		if err != nil {
			for _, pid := range projectIDs {
				pid := pid
				results[pid] = deny(PermissionRequest{Actor: actor, Key: key, ProjectID: &pid}, SourceRepositoryError)
			}
			return results
		}
		projRole := roleToProjectRole(actor.Role)
		assignmentSet = make(map[string]bool, len(refs))
		for _, ref := range refs {
			if ref.RoleOnProject == projRole {
				assignmentSet[ref.ProjectID] = true
			}
		}
	}

	for _, pid := range projectIDs {
		pid := pid
		pptr := &pid
		req := PermissionRequest{Actor: actor, Key: key, ProjectID: pptr}

		// Step 5 — Business rules per project (they may depend on projectID).
		denied := false
		for _, rule := range e.rules {
			if !rule(req) {
				results[pid] = deny(req, SourceBusinessRule)
				denied = true
				break
			}
		}
		if denied {
			continue
		}

		// EvaluateBatch only supports project-scoped keys; global keys are invalid here.
		if def.Scope == ScopeGlobal {
			results[pid] = deny(req, SourceInvalidScope)
			continue
		}

		// Steps 6–9 with pre-loaded data.
		applicable := filterApplicable(activeOverrides, key, pptr, now)
		results[pid] = resolveFromStep6(req, &def, applicable, actor.Role, assignmentSet)
	}
	return results
}

// EffectivePermissions returns a preview of all catalogue permissions for an actor.
// projectID nil = global/company-wide preview; project-scoped permissions evaluated
// without a project return SourceInvalidScope (Allowed: false).
func (e *evaluator) EffectivePermissions(ctx context.Context, actor EvaluatorActor, projectID *string) []EffectivePermissionEntry {
	now := e.clock()
	all := All()
	entries := make([]EffectivePermissionEntry, 0, len(all))

	// Load overrides once.
	var activeOverrides []dto.PermissionOverride
	if actor.Active && actor.EmployeeID != "" && actor.CompanyID != "" {
		var err error
		activeOverrides, err = e.overrides.GetActiveForEmployee(ctx, actor.CompanyID, actor.EmployeeID)
		if err != nil {
			activeOverrides = nil // fail closed: missing overrides fall through to role defaults
		}
	}

	// Load assignment once for assignment-restricted roles when a project is in scope.
	var assignedToProject *bool
	if projectID != nil && actor.Active && actor.EmployeeID != "" && actor.CompanyID != "" && roleRequiresAssignment(actor.Role) {
		projRole := roleToProjectRole(actor.Role)
		b, err := e.assignments.IsAssigned(ctx, actor.CompanyID, *projectID, actor.EmployeeID, projRole)
		if err != nil {
			b = false // fail closed
		}
		assignedToProject = &b
	}

	for _, def := range all {
		def := def
		// Use the natural scope for each permission.
		scopedProjectID := projectID
		if def.Scope == ScopeGlobal {
			scopedProjectID = nil
		}
		req := PermissionRequest{Actor: actor, Key: def.Key, ProjectID: scopedProjectID}
		decision := e.resolveWithPreloaded(req, &def, activeOverrides, assignedToProject, now)
		entries = append(entries, EffectivePermissionEntry{Definition: def, Decision: decision})
	}
	return entries
}

// resolveWithPreloaded runs all 9 steps with pre-loaded overrides.
// assignedToProject: nil = call IsAssigned; non-nil = use the pre-loaded boolean.
func (e *evaluator) resolveWithPreloaded(req PermissionRequest, def *Definition, activeOverrides []dto.PermissionOverride, assignedToProject *bool, now time.Time) PermissionDecision {
	if !req.Actor.Active || req.Actor.EmployeeID == "" {
		return deny(req, SourceInactiveEmployee)
	}
	if req.Actor.CompanyID == "" {
		return deny(req, SourceCrossCompany)
	}
	if def == nil {
		return deny(req, SourceUnknownKey)
	}
	if def.Scope == ScopeGlobal && req.ProjectID != nil {
		return deny(req, SourceInvalidScope)
	}
	if def.Scope == ScopeProject && req.ProjectID == nil {
		return deny(req, SourceInvalidScope)
	}
	if def.Ceiling != "" && !roleAtOrAboveCeiling(req.Actor.Role, def.Ceiling) {
		return deny(req, SourceRoleCeiling)
	}
	for _, rule := range e.rules {
		if !rule(req) {
			return deny(req, SourceBusinessRule)
		}
	}
	applicable := filterApplicable(activeOverrides, req.Key, req.ProjectID, now)

	// Build a minimal assignmentSet for resolveFromStep6.
	var assignmentSet map[string]bool
	if assignedToProject != nil && req.ProjectID != nil && *assignedToProject {
		assignmentSet = map[string]bool{*req.ProjectID: true}
	}
	return resolveFromStep6(req, def, applicable, req.Actor.Role, assignmentSet)
}

// resolveFromStep6 runs steps 6–9 against already-filtered applicable overrides.
func resolveFromStep6(req PermissionRequest, def *Definition, applicable []dto.PermissionOverride, role string, assignmentSet map[string]bool) PermissionDecision {
	// Step 6 — Explicit denial wins regardless of scope.
	for _, o := range applicable {
		if o.Effect == "deny" {
			id := o.ID
			return PermissionDecision{Allowed: false, Source: SourceExplicitDeny, Key: req.Key, ProjectID: req.ProjectID, MatchedOverrideID: &id, ValidUntil: o.ValidUntil}
		}
	}
	// Step 7 — Explicit grant.
	for _, o := range applicable {
		if o.Effect == "allow" {
			id := o.ID
			return PermissionDecision{Allowed: true, Source: SourceExplicitGrant, Key: req.Key, ProjectID: req.ProjectID, MatchedOverrideID: &id, ValidUntil: o.ValidUntil}
		}
	}
	// Step 8 — Role defaults and project assignment.
	if isEligibleByRole(role, def.EligibleRoles) {
		if def.Scope == ScopeGlobal || !roleRequiresAssignment(role) {
			return allow(req, SourceRoleDefault)
		}
		if req.ProjectID != nil && assignmentSet[*req.ProjectID] {
			return allow(req, SourceAssignment)
		}
	}
	// Step 9 — Default deny.
	return deny(req, SourceNoPermission)
}

// ── Pure helpers ──────────────────────────────────────────────────────────────

func deny(req PermissionRequest, source DecisionSource) PermissionDecision {
	return PermissionDecision{Allowed: false, Source: source, Key: req.Key, ProjectID: req.ProjectID}
}

func allow(req PermissionRequest, source DecisionSource) PermissionDecision {
	return PermissionDecision{Allowed: true, Source: source, Key: req.Key, ProjectID: req.ProjectID}
}

// filterApplicable returns overrides matching key+scope, with IsActive re-checked
// against the evaluator's clock.
// Project evaluation (projectID != nil): includes both project-scoped and global overrides.
// Global evaluation (projectID nil): includes only global overrides.
func filterApplicable(overrides []dto.PermissionOverride, key Key, projectID *string, now time.Time) []dto.PermissionOverride {
	var result []dto.PermissionOverride
	for _, o := range overrides {
		if o.PermissionKey != string(key) {
			continue
		}
		if !o.IsActive(now) {
			continue
		}
		if projectID == nil {
			if o.ProjectID != nil {
				continue // global evaluation: skip project-scoped overrides
			}
		} else {
			if o.ProjectID != nil && *o.ProjectID != *projectID {
				continue // project evaluation: skip overrides for other projects
			}
		}
		result = append(result, o)
	}
	return result
}

// roleAtOrAboveCeiling reports whether the role meets the ceiling requirement.
// Hierarchy: direktor (5) > inzenjer (4) > administracija (3) > poslovoda (2) > radnik (1).
func roleAtOrAboveCeiling(role, ceiling string) bool {
	return roleRank(role) >= roleRank(ceiling)
}

func roleRank(role string) int {
	switch role {
	case "direktor":
		return 5
	case "inzenjer":
		return 4
	case "administracija":
		return 3
	case "poslovoda":
		return 2
	case "radnik":
		return 1
	default:
		return 0
	}
}

func isEligibleByRole(role string, eligible []string) bool {
	for _, r := range eligible {
		if r == role {
			return true
		}
	}
	return false
}

// roleRequiresAssignment reports whether a role must be actively assigned to a
// project to access project-scoped permissions by role default.
// Direktor, inzenjer, and administracija have company-wide access.
// Poslovoda and radnik must be assigned to the specific project.
func roleRequiresAssignment(role string) bool {
	return role == "poslovoda" || role == "radnik"
}

// roleToProjectRole maps an employee role to the role_on_project value used in
// the project_assignments table (see migration 003: 'poslovoda', 'worker', 'engineer').
func roleToProjectRole(role string) string {
	switch role {
	case "poslovoda":
		return "poslovoda"
	case "radnik":
		return "worker"
	case "inzenjer":
		return "engineer"
	default:
		return ""
	}
}
