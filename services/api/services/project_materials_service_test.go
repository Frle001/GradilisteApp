package services

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/gradiliste/api/dto"
	"github.com/gradiliste/api/repositories"
)

// ── Mock correction repo ──────────────────────────────────────────────────────

type mockCorrRepo struct {
	prevQty float64
	err     error
	called  bool
	gotQty  float64
	gotNote *string
}

func (m *mockCorrRepo) CorrectAvailableQty(
	_ context.Context, _ pgx.Tx,
	_, _, _, _ string,
	newQty float64, reason *string,
) (float64, error) {
	m.called = true
	m.gotQty = newQty
	m.gotNote = reason
	return m.prevQty, m.err
}

// newCorrSvc builds a ProjectMaterialService wired for correction-only tests.
func newCorrSvc(corrRepo projMatCorrRepoIface) *ProjectMaterialService {
	return &ProjectMaterialService{
		db:       &mockTxBeginner{tx: &mockTx{}},
		corrRepo: corrRepo,
	}
}

// ── Tests ─────────────────────────────────────────────────────────────────────

// TestCorrectAvailableQty_ForbiddenRoles verifies that only direktor and inzenjer
// may call CorrectAvailableQty; all other roles receive ErrForbidden.
func TestCorrectAvailableQty_ForbiddenRoles(t *testing.T) {
	forbiddenRoles := []string{"administracija", "poslovoda", "radnik", ""}
	for _, role := range forbiddenRoles {
		corr := &mockCorrRepo{prevQty: 10}
		svc := newCorrSvc(corr)

		_, err := svc.CorrectAvailableQty(
			context.Background(),
			"comp-1", "proj-1", "mat-1", role, "user-1",
			dto.CorrectAvailableQtyRequest{NewQuantity: 5},
		)
		if !errors.Is(err, ErrForbidden) {
			t.Errorf("role %q: expected ErrForbidden, got %v", role, err)
		}
		if corr.called {
			t.Errorf("role %q: repo should not be called for forbidden roles", role)
		}
	}
}

// TestCorrectAvailableQty_AllowedRoles verifies direktor and inzenjer can proceed.
func TestCorrectAvailableQty_AllowedRoles(t *testing.T) {
	allowedRoles := []string{"direktor", "inzenjer"}
	for _, role := range allowedRoles {
		corr := &mockCorrRepo{prevQty: 20}
		svc := newCorrSvc(corr)

		prevQty, err := svc.CorrectAvailableQty(
			context.Background(),
			"comp-1", "proj-1", "mat-1", role, "user-1",
			dto.CorrectAvailableQtyRequest{NewQuantity: 15},
		)
		if err != nil {
			t.Errorf("role %q: unexpected error: %v", role, err)
		}
		if prevQty != 20 {
			t.Errorf("role %q: expected prevQty=20, got %v", role, prevQty)
		}
		if corr.gotQty != 15 {
			t.Errorf("role %q: expected newQty passed to repo=15, got %v", role, corr.gotQty)
		}
	}
}

// TestCorrectAvailableQty_ReasonPropagated verifies the reason field is forwarded.
func TestCorrectAvailableQty_ReasonPropagated(t *testing.T) {
	corr := &mockCorrRepo{prevQty: 10}
	svc := newCorrSvc(corr)
	reason := "Provjera po inventuri"

	_, err := svc.CorrectAvailableQty(
		context.Background(),
		"comp-1", "proj-1", "mat-1", "direktor", "user-1",
		dto.CorrectAvailableQtyRequest{NewQuantity: 7, Reason: &reason},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if corr.gotNote == nil || *corr.gotNote != reason {
		t.Errorf("expected reason %q forwarded to repo, got %v", reason, corr.gotNote)
	}
}

// TestCorrectAvailableQty_NilReason verifies nil reason is forwarded without panicking.
func TestCorrectAvailableQty_NilReason(t *testing.T) {
	corr := &mockCorrRepo{prevQty: 10}
	svc := newCorrSvc(corr)

	_, err := svc.CorrectAvailableQty(
		context.Background(),
		"comp-1", "proj-1", "mat-1", "inzenjer", "user-1",
		dto.CorrectAvailableQtyRequest{NewQuantity: 5},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if corr.gotNote != nil {
		t.Errorf("expected nil reason forwarded to repo, got %v", corr.gotNote)
	}
}

// TestCorrectAvailableQty_MaterialNotFound propagates ErrMaterialNotFound from repo.
func TestCorrectAvailableQty_MaterialNotFound(t *testing.T) {
	corr := &mockCorrRepo{err: repositories.ErrMaterialNotFound}
	svc := newCorrSvc(corr)

	_, err := svc.CorrectAvailableQty(
		context.Background(),
		"comp-1", "proj-1", "no-such-mat", "direktor", "user-1",
		dto.CorrectAvailableQtyRequest{NewQuantity: 5},
	)
	if !errors.Is(err, repositories.ErrMaterialNotFound) {
		t.Errorf("expected ErrMaterialNotFound, got %v", err)
	}
}

// TestCorrectAvailableQty_ZeroNewQty verifies that setting quantity to 0 is allowed.
func TestCorrectAvailableQty_ZeroNewQty(t *testing.T) {
	corr := &mockCorrRepo{prevQty: 10}
	svc := newCorrSvc(corr)

	prevQty, err := svc.CorrectAvailableQty(
		context.Background(),
		"comp-1", "proj-1", "mat-1", "direktor", "user-1",
		dto.CorrectAvailableQtyRequest{NewQuantity: 0},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if prevQty != 10 {
		t.Errorf("expected prevQty=10, got %v", prevQty)
	}
	if corr.gotQty != 0 {
		t.Errorf("expected newQty=0 sent to repo, got %v", corr.gotQty)
	}
}
