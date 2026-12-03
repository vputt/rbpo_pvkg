package domain

import "context"

// DecisionRepository используется только внутри одной транзакции решения или выдачи.
// Сначала блокируется находка, затем обращения: этот порядок одинаков во всех операциях.
type DecisionRepository interface {
	ItemIDByClaim(ctx context.Context, claimID int64) (int64, error)
	LockItem(ctx context.Context, itemID int64) (Item, error)
	LockClaim(ctx context.Context, claimID int64) (Claim, error)
	LockClaimsByItem(ctx context.Context, itemID int64) ([]Claim, error)
	ApproveClaim(ctx context.Context, claimID, staffID int64) error
	RejectClaim(ctx context.Context, claimID, staffID int64) error
	SetItemStatus(ctx context.Context, itemID int64, status string) error
	CreateIssuance(ctx context.Context, itemID, claimID, staffID int64) (Issuance, error)
	CompleteClaim(ctx context.Context, claimID int64) error
	RejectOtherUnfinishedClaims(ctx context.Context, itemID, selectedClaimID int64) error
	ClaimWithItem(ctx context.Context, claimID int64) (ClaimWithItem, error)
}

type DecisionTransactionRunner interface {
	InDecision(ctx context.Context, fn func(DecisionRepository) error) error
}
