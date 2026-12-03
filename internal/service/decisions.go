package service

import (
	"context"
	"errors"

	"github.com/vputt/rbpo_pvkg/internal/domain"
)

// Decisions выполняет решения и выдачу только через транзакционный runner.
type Decisions struct {
	transactions            domain.DecisionTransactionRunner
	failAfterIssuanceInsert func() error
}

func NewDecisions(transactions domain.DecisionTransactionRunner) *Decisions {
	return newDecisions(transactions, nil)
}

func newDecisions(transactions domain.DecisionTransactionRunner, failAfterIssuanceInsert func() error) *Decisions {
	return &Decisions{transactions: transactions, failAfterIssuanceInsert: failAfterIssuanceInsert}
}

func (s *Decisions) Approve(ctx context.Context, claimID, staffID int64) (domain.ClaimWithItem, error) {
	var result domain.ClaimWithItem
	err := s.transactions.InDecision(ctx, func(repository domain.DecisionRepository) error {
		itemID, err := repository.ItemIDByClaim(ctx, claimID)
		if err != nil {
			return err
		}
		item, err := repository.LockItem(ctx, itemID)
		if err != nil {
			return err
		}
		claim, err := repository.LockClaim(ctx, claimID)
		if err != nil {
			return err
		}
		if claim.ItemID != item.ID || item.Status != domain.StatusAvailable || claim.Status != domain.ClaimPending {
			return domain.ErrClaimConflict
		}
		if err := repository.ApproveClaim(ctx, claimID, staffID); err != nil {
			return err
		}
		if err := repository.SetItemStatus(ctx, itemID, domain.StatusReserved); err != nil {
			return err
		}
		result, err = repository.ClaimWithItem(ctx, claimID)
		return err
	})
	return result, err
}

func (s *Decisions) Reject(ctx context.Context, claimID, staffID int64) (domain.ClaimWithItem, error) {
	var result domain.ClaimWithItem
	err := s.transactions.InDecision(ctx, func(repository domain.DecisionRepository) error {
		itemID, err := repository.ItemIDByClaim(ctx, claimID)
		if err != nil {
			return err
		}
		item, err := repository.LockItem(ctx, itemID)
		if err != nil {
			return err
		}
		claim, err := repository.LockClaim(ctx, claimID)
		if err != nil {
			return err
		}
		if claim.ItemID != item.ID || claim.Status != domain.ClaimPending {
			return domain.ErrClaimConflict
		}
		if err := repository.RejectClaim(ctx, claimID, staffID); err != nil {
			return err
		}
		result, err = repository.ClaimWithItem(ctx, claimID)
		return err
	})
	return result, err
}

func (s *Decisions) Issue(ctx context.Context, claimID, staffID int64) (domain.Issuance, error) {
	var result domain.Issuance
	err := s.transactions.InDecision(ctx, func(repository domain.DecisionRepository) error {
		itemID, err := repository.ItemIDByClaim(ctx, claimID)
		if err != nil {
			return err
		}
		item, err := repository.LockItem(ctx, itemID)
		if err != nil {
			return err
		}
		claims, err := repository.LockClaimsByItem(ctx, itemID)
		if err != nil {
			return err
		}
		var selected *domain.Claim
		for i := range claims {
			if claims[i].ID == claimID {
				selected = &claims[i]
				break
			}
		}
		if selected == nil || selected.ItemID != item.ID || item.Status != domain.StatusReserved || selected.Status != domain.ClaimApproved {
			return domain.ErrClaimConflict
		}
		result, err = repository.CreateIssuance(ctx, itemID, claimID, staffID)
		if err != nil {
			return err
		}
		if s.failAfterIssuanceInsert != nil {
			if err := s.failAfterIssuanceInsert(); err != nil {
				return err
			}
		}
		if err := repository.SetItemStatus(ctx, itemID, domain.StatusIssued); err != nil {
			return err
		}
		if err := repository.CompleteClaim(ctx, claimID); err != nil {
			return err
		}
		return repository.RejectOtherUnfinishedClaims(ctx, itemID, claimID)
	})
	return result, err
}

func IsDecisionConflict(err error) bool { return errors.Is(err, domain.ErrClaimConflict) }
