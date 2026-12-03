package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/vputt/rbpo_pvkg/internal/domain"
)

type DecisionStore struct{ db DB }

var _ domain.DecisionRepository = (*DecisionStore)(nil)

func NewDecisionStore(db DB) *DecisionStore { return &DecisionStore{db: db} }

func (s *DecisionStore) ItemIDByClaim(ctx context.Context, claimID int64) (int64, error) {
	var itemID int64
	err := s.db.QueryRow(ctx, `SELECT item_id FROM claims WHERE id=$1`, claimID).Scan(&itemID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, domain.ErrClaimNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("чтение связи обращения с находкой: %w", err)
	}
	return itemID, nil
}

func (s *DecisionStore) LockItem(ctx context.Context, itemID int64) (domain.Item, error) {
	var item domain.Item
	err := scanItem(s.db.QueryRow(ctx, `SELECT `+itemColumns+` FROM items WHERE id=$1 FOR UPDATE`, itemID), &item)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Item{}, domain.ErrItemNotFound
	}
	if err != nil {
		return domain.Item{}, fmt.Errorf("блокировка находки: %w", err)
	}
	return item, nil
}

func (s *DecisionStore) LockClaim(ctx context.Context, claimID int64) (domain.Claim, error) {
	var claim domain.Claim
	err := scanClaimOnly(s.db.QueryRow(ctx, `
		SELECT id,item_id,user_id,ownership_marks,loss_circumstances,status,decided_by,decided_at,created_at
		FROM claims WHERE id=$1 FOR UPDATE
	`, claimID), &claim)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Claim{}, domain.ErrClaimNotFound
	}
	if err != nil {
		return domain.Claim{}, fmt.Errorf("блокировка обращения: %w", err)
	}
	return claim, nil
}

func (s *DecisionStore) LockClaimsByItem(ctx context.Context, itemID int64) ([]domain.Claim, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id,item_id,user_id,ownership_marks,loss_circumstances,status,decided_by,decided_at,created_at
		FROM claims WHERE item_id=$1 ORDER BY id FOR UPDATE
	`, itemID)
	if err != nil {
		return nil, fmt.Errorf("блокировка обращений: %w", err)
	}
	defer rows.Close()
	claims := make([]domain.Claim, 0)
	for rows.Next() {
		var claim domain.Claim
		if err := scanClaimOnly(rows, &claim); err != nil {
			return nil, fmt.Errorf("чтение обращения: %w", err)
		}
		claims = append(claims, claim)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("чтение обращений: %w", err)
	}
	return claims, nil
}

func (s *DecisionStore) ApproveClaim(ctx context.Context, claimID, staffID int64) error {
	_, err := s.db.Exec(ctx, `UPDATE claims SET status=$2,decided_by=$3,decided_at=CURRENT_TIMESTAMP WHERE id=$1`, claimID, domain.ClaimApproved, staffID)
	return mapDecisionWrite("одобрение обращения", err)
}

func (s *DecisionStore) RejectClaim(ctx context.Context, claimID, staffID int64) error {
	_, err := s.db.Exec(ctx, `UPDATE claims SET status=$2,decided_by=$3,decided_at=CURRENT_TIMESTAMP WHERE id=$1`, claimID, domain.ClaimRejected, staffID)
	return mapDecisionWrite("отклонение обращения", err)
}

func (s *DecisionStore) SetItemStatus(ctx context.Context, itemID int64, status string) error {
	_, err := s.db.Exec(ctx, `UPDATE items SET status=$2 WHERE id=$1`, itemID, status)
	if err != nil {
		return fmt.Errorf("изменение состояния находки: %w", err)
	}
	return nil
}

func (s *DecisionStore) CreateIssuance(ctx context.Context, itemID, claimID, staffID int64) (domain.Issuance, error) {
	var issuance domain.Issuance
	err := s.db.QueryRow(ctx, `
		INSERT INTO issuances(item_id,claim_id,issued_by,issued_at)
		VALUES($1,$2,$3,CURRENT_TIMESTAMP)
		RETURNING id,item_id,claim_id,issued_by,issued_at
	`, itemID, claimID, staffID).Scan(&issuance.ID, &issuance.ItemID, &issuance.ClaimID, &issuance.IssuedBy, &issuance.IssuedAt)
	if err != nil {
		if mapped := mapDecisionWrite("создание выдачи", err); mapped != nil {
			return domain.Issuance{}, mapped
		}
	}
	return issuance, nil
}

func (s *DecisionStore) CompleteClaim(ctx context.Context, claimID int64) error {
	_, err := s.db.Exec(ctx, `UPDATE claims SET status=$2 WHERE id=$1`, claimID, domain.ClaimCompleted)
	if err != nil {
		return fmt.Errorf("завершение обращения: %w", err)
	}
	return nil
}

func (s *DecisionStore) RejectOtherUnfinishedClaims(ctx context.Context, itemID, selectedClaimID int64) error {
	_, err := s.db.Exec(ctx, `UPDATE claims SET status=$3 WHERE item_id=$1 AND id<>$2 AND status IN ($4,$5)`, itemID, selectedClaimID, domain.ClaimRejected, domain.ClaimPending, domain.ClaimApproved)
	if err != nil {
		return fmt.Errorf("отклонение остальных обращений: %w", err)
	}
	return nil
}

func (s *DecisionStore) ClaimWithItem(ctx context.Context, claimID int64) (domain.ClaimWithItem, error) {
	return NewClaimStore(s.db).ByID(ctx, claimID)
}

func scanClaimOnly(row scanner, claim *domain.Claim) error {
	return row.Scan(&claim.ID, &claim.ItemID, &claim.UserID, &claim.OwnershipMarks, &claim.LossCircumstances, &claim.Status, &claim.DecidedBy, &claim.DecidedAt, &claim.CreatedAt)
}

func mapDecisionWrite(operation string, err error) error {
	if err == nil {
		return nil
	}
	var pgError *pgconn.PgError
	if errors.As(err, &pgError) && pgError.Code == pgerrcode.UniqueViolation {
		return domain.ErrClaimConflict
	}
	return fmt.Errorf("%s: %w", operation, err)
}
