package service

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/vputt/rbpo_pvkg/internal/domain"
)

// decisionRepositoryStub отдаёт заданные находку и обращения и записывает изменения,
// которые сервис попытался сделать. Откат настоящей транзакции здесь не нужен: при
// отказе изменений быть не должно вовсе.
type decisionRepositoryStub struct {
	itemID int64
	item   domain.Item
	claims []domain.Claim
	writes []string
}

func (s *decisionRepositoryStub) ItemIDByClaim(context.Context, int64) (int64, error) {
	return s.itemID, nil
}
func (s *decisionRepositoryStub) LockItem(context.Context, int64) (domain.Item, error) {
	return s.item, nil
}
func (s *decisionRepositoryStub) LockClaim(context.Context, int64) (domain.Claim, error) {
	return domain.Claim{}, errors.New("not used by Issue")
}
func (s *decisionRepositoryStub) LockClaimsByItem(context.Context, int64) ([]domain.Claim, error) {
	return s.claims, nil
}
func (s *decisionRepositoryStub) ApproveClaim(context.Context, int64, int64) error {
	s.writes = append(s.writes, "approve")
	return nil
}
func (s *decisionRepositoryStub) RejectClaim(context.Context, int64, int64) error {
	s.writes = append(s.writes, "reject")
	return nil
}
func (s *decisionRepositoryStub) SetItemStatus(_ context.Context, _ int64, status string) error {
	s.writes = append(s.writes, "item "+status)
	return nil
}
func (s *decisionRepositoryStub) CreateIssuance(_ context.Context, itemID, claimID, staffID int64) (domain.Issuance, error) {
	s.writes = append(s.writes, "issuance")
	return domain.Issuance{ID: 1, ItemID: itemID, ClaimID: claimID, IssuedBy: staffID}, nil
}
func (s *decisionRepositoryStub) CompleteClaim(context.Context, int64) error {
	s.writes = append(s.writes, "complete claim")
	return nil
}
func (s *decisionRepositoryStub) RejectOtherUnfinishedClaims(context.Context, int64, int64) error {
	s.writes = append(s.writes, "reject other claims")
	return nil
}
func (s *decisionRepositoryStub) ClaimWithItem(context.Context, int64) (domain.ClaimWithItem, error) {
	return domain.ClaimWithItem{}, errors.New("not used by Issue")
}

type decisionRunnerStub struct {
	repository *decisionRepositoryStub
}

func (r decisionRunnerStub) InDecision(_ context.Context, fn func(domain.DecisionRepository) error) error {
	return fn(r.repository)
}

// TestIssueRefusesClaimOfAnotherItem проверяет случай SR-03, который не воспроизвести
// через API: выдача принимает только ID обращения, а находку сервер берёт из него.
// Поэтому несогласованные данные здесь отдаёт заглушка: заблокирована зарезервированная
// находка 1, а одобренное обращение относится к другой находке. Первый случай -
// контрольный: при согласованных данных выдача проходит.
func TestIssueRefusesClaimOfAnotherItem(t *testing.T) {
	const claimID, staffID = 5, 14
	reserved := domain.Item{ID: 1, Status: domain.StatusReserved}

	cases := []struct {
		name   string
		claims []domain.Claim
		want   error
		writes []string
	}{
		{
			name:   "approved claim of the locked item is issued",
			claims: []domain.Claim{{ID: claimID, ItemID: 1, Status: domain.ClaimApproved}},
			writes: []string{"issuance", "item issued", "complete claim", "reject other claims"},
		},
		{
			name:   "approved claim of another item",
			claims: []domain.Claim{{ID: claimID, ItemID: 2, Status: domain.ClaimApproved}},
			want:   domain.ErrClaimConflict,
		},
		{
			name:   "claim is not among the claims of the locked item",
			claims: []domain.Claim{{ID: 7, ItemID: 1, Status: domain.ClaimApproved}},
			want:   domain.ErrClaimConflict,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repository := &decisionRepositoryStub{itemID: reserved.ID, item: reserved, claims: tc.claims}

			_, err := NewDecisions(decisionRunnerStub{repository}).Issue(context.Background(), claimID, staffID)

			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			if !slices.Equal(repository.writes, tc.writes) {
				t.Fatalf("writes = %q, want %q", repository.writes, tc.writes)
			}
		})
	}
}
