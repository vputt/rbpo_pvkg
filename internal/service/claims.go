package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/vputt/rbpo_pvkg/internal/domain"
)

var ErrClaimInvalid = errors.New("обращение заполнено неверно")

type Claims struct {
	repository domain.ClaimRepository
}

func NewClaims(repository domain.ClaimRepository) *Claims {
	return &Claims{repository: repository}
}

// Submit назначает автора и состояние на сервере. Решение до рассмотрения отсутствует.
func (s *Claims) Submit(ctx context.Context, claim domain.Claim, authorID int64) (domain.ClaimWithItem, error) {
	claim.OwnershipMarks = strings.TrimSpace(claim.OwnershipMarks)
	claim.LossCircumstances = strings.TrimSpace(claim.LossCircumstances)
	switch {
	case claim.ItemID <= 0:
		return domain.ClaimWithItem{}, fmt.Errorf("%w: находка не указана", ErrClaimInvalid)
	case claim.OwnershipMarks == "":
		return domain.ClaimWithItem{}, fmt.Errorf("%w: признаки собственности не заполнены", ErrClaimInvalid)
	case claim.LossCircumstances == "":
		return domain.ClaimWithItem{}, fmt.Errorf("%w: обстоятельства утраты не заполнены", ErrClaimInvalid)
	case authorID <= 0:
		return domain.ClaimWithItem{}, fmt.Errorf("%w: автор не определён", ErrClaimInvalid)
	}

	claim.UserID = authorID
	claim.Status = domain.ClaimPending
	claim.DecidedBy = nil
	claim.DecidedAt = nil
	return s.repository.Create(ctx, claim)
}

func (s *Claims) Card(ctx context.Context, identity domain.Identity, id int64) (domain.ClaimWithItem, error) {
	if identity.Role == domain.RoleStaff {
		return s.repository.ByID(ctx, id)
	}
	return s.repository.ByIDForUser(ctx, id, identity.UserID)
}

func (s *Claims) List(ctx context.Context, identity domain.Identity, itemID *int64) ([]domain.ClaimWithItem, error) {
	if identity.Role == domain.RoleStaff {
		return s.repository.List(ctx, itemID)
	}
	return s.repository.ListForUser(ctx, identity.UserID, itemID)
}
