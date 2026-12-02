package service

import (
	"context"
	"errors"
	"testing"

	"github.com/vputt/rbpo_pvkg/internal/domain"
)

type claimRepositoryStub struct {
	created domain.Claim
	result  domain.ClaimWithItem
	err     error
}

func (s *claimRepositoryStub) Create(_ context.Context, claim domain.Claim) (domain.ClaimWithItem, error) {
	s.created = claim
	return s.result, s.err
}
func (s *claimRepositoryStub) ByIDForUser(context.Context, int64, int64) (domain.ClaimWithItem, error) {
	return s.result, s.err
}
func (s *claimRepositoryStub) ByID(context.Context, int64) (domain.ClaimWithItem, error) {
	return s.result, s.err
}
func (s *claimRepositoryStub) ListForUser(context.Context, int64, *int64) ([]domain.ClaimWithItem, error) {
	return []domain.ClaimWithItem{s.result}, s.err
}
func (s *claimRepositoryStub) List(context.Context, *int64) ([]domain.ClaimWithItem, error) {
	return []domain.ClaimWithItem{s.result}, s.err
}

func TestSubmitAssignsAuthorAndPendingStatus(t *testing.T) {
	repository := &claimRepositoryStub{}
	_, err := NewClaims(repository).Submit(context.Background(), domain.Claim{
		ItemID: 8, OwnershipMarks: "  царапина  ", LossCircumstances: "  оставил в зале  ",
		Status: domain.ClaimApproved, UserID: 999,
	}, 14)
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if repository.created.UserID != 14 || repository.created.Status != domain.ClaimPending {
		t.Fatalf("created = %+v, want author 14 and pending", repository.created)
	}
	if repository.created.DecidedBy != nil || repository.created.DecidedAt != nil {
		t.Fatal("new claim must not have a decision")
	}
	if repository.created.OwnershipMarks != "царапина" || repository.created.LossCircumstances != "оставил в зале" {
		t.Fatalf("text fields were not trimmed: %+v", repository.created)
	}
}

func TestSubmitValidatesRequiredFieldsBeforeRepository(t *testing.T) {
	cases := []domain.Claim{
		{OwnershipMarks: "знак", LossCircumstances: "утрата"},
		{ItemID: 1, OwnershipMarks: " ", LossCircumstances: "утрата"},
		{ItemID: 1, OwnershipMarks: "знак", LossCircumstances: " "},
	}
	for _, claim := range cases {
		repository := &claimRepositoryStub{}
		_, err := NewClaims(repository).Submit(context.Background(), claim, 3)
		if !errors.Is(err, ErrClaimInvalid) {
			t.Errorf("error = %v, want ErrClaimInvalid", err)
		}
		if repository.created.ItemID != 0 {
			t.Error("invalid claim reached repository")
		}
	}
}
