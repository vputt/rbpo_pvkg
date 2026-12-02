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

const claimColumns = `c.id, c.item_id, c.user_id, c.ownership_marks,
	c.loss_circumstances, c.status, c.decided_by, c.decided_at, c.created_at`

const claimPublicItemColumns = `i.id, i.category, i.public_description,
	i.found_place, i.found_at, i.status`

const claimFullItemColumns = `i.id, i.category, i.public_description,
	i.found_place, i.found_at, i.storage_location, i.private_marks,
	i.status, i.created_by, i.created_at`

type ClaimStore struct {
	db DB
}

var _ domain.ClaimRepository = (*ClaimStore)(nil)

func NewClaimStore(db DB) *ClaimStore {
	return &ClaimStore{db: db}
}

// Create вставляет обращение только для доступной находки одним SQL-выражением.
// Состояние и автор приходят из сценария, а повторную пару item/user запрещает индекс.
func (s *ClaimStore) Create(ctx context.Context, claim domain.Claim) (domain.ClaimWithItem, error) {
	var result domain.ClaimWithItem
	err := scanClaimWithPublicItem(s.db.QueryRow(ctx, `
		WITH eligible AS (
			SELECT `+itemPublicColumns+`
			FROM items
			WHERE id = $1 AND status = $6
		), inserted AS (
			INSERT INTO claims (item_id, user_id, ownership_marks, loss_circumstances, status)
			SELECT id, $2, $3, $4, $5 FROM eligible
			RETURNING id, item_id, user_id, ownership_marks, loss_circumstances,
				status, decided_by, decided_at, created_at
		)
		SELECT c.id, c.item_id, c.user_id, c.ownership_marks, c.loss_circumstances,
			c.status, c.decided_by, c.decided_at, c.created_at,
			i.id, i.category, i.public_description, i.found_place, i.found_at, i.status
		FROM inserted c JOIN eligible i ON i.id = c.item_id
	`, claim.ItemID, claim.UserID, claim.OwnershipMarks, claim.LossCircumstances,
		claim.Status, domain.StatusAvailable), &result)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ClaimWithItem{}, domain.ErrClaimConflict
	}
	var pgError *pgconn.PgError
	if errors.As(err, &pgError) && pgError.Code == pgerrcode.UniqueViolation {
		return domain.ClaimWithItem{}, domain.ErrClaimConflict
	}
	if err != nil {
		return domain.ClaimWithItem{}, fmt.Errorf("создание обращения: %w", err)
	}
	return result, nil
}

func (s *ClaimStore) ByIDForUser(ctx context.Context, id, userID int64) (domain.ClaimWithItem, error) {
	var result domain.ClaimWithItem
	err := scanClaimWithPublicItem(s.db.QueryRow(ctx, `
		SELECT `+claimColumns+`, `+claimPublicItemColumns+`
		FROM claims c JOIN items i ON i.id = c.item_id
		WHERE c.id = $1 AND c.user_id = $2
	`, id, userID), &result)
	return result, claimReadError(err)
}

func (s *ClaimStore) ByID(ctx context.Context, id int64) (domain.ClaimWithItem, error) {
	var result domain.ClaimWithItem
	err := scanClaimWithFullItem(s.db.QueryRow(ctx, `
		SELECT `+claimColumns+`, `+claimFullItemColumns+`
		FROM claims c JOIN items i ON i.id = c.item_id
		WHERE c.id = $1
	`, id), &result)
	return result, claimReadError(err)
}

func (s *ClaimStore) ListForUser(ctx context.Context, userID int64, itemID *int64) ([]domain.ClaimWithItem, error) {
	rows, err := s.db.Query(ctx, `
		SELECT `+claimColumns+`, `+claimPublicItemColumns+`
		FROM claims c JOIN items i ON i.id = c.item_id
		WHERE c.user_id = $1 AND ($2::bigint IS NULL OR c.item_id = $2)
		ORDER BY c.id
	`, userID, itemID)
	if err != nil {
		return nil, fmt.Errorf("чтение обращений пользователя: %w", err)
	}
	defer rows.Close()
	return collectClaims(rows, scanClaimWithPublicItem)
}

func (s *ClaimStore) List(ctx context.Context, itemID *int64) ([]domain.ClaimWithItem, error) {
	rows, err := s.db.Query(ctx, `
		SELECT `+claimColumns+`, `+claimFullItemColumns+`
		FROM claims c JOIN items i ON i.id = c.item_id
		WHERE $1::bigint IS NULL OR c.item_id = $1
		ORDER BY c.id
	`, itemID)
	if err != nil {
		return nil, fmt.Errorf("чтение обращений: %w", err)
	}
	defer rows.Close()
	return collectClaims(rows, scanClaimWithFullItem)
}

type scanner interface {
	Scan(dest ...any) error
}

func scanClaim(row scanner, result *domain.ClaimWithItem, itemDest ...any) error {
	claim := &result.Claim
	dest := []any{&claim.ID, &claim.ItemID, &claim.UserID, &claim.OwnershipMarks,
		&claim.LossCircumstances, &claim.Status, &claim.DecidedBy, &claim.DecidedAt,
		&claim.CreatedAt}
	dest = append(dest, itemDest...)
	return row.Scan(dest...)
}

func scanClaimWithPublicItem(row scanner, result *domain.ClaimWithItem) error {
	item := &result.Item
	return scanClaim(row, result, &item.ID, &item.Category, &item.PublicDescription,
		&item.FoundPlace, &item.FoundAt, &item.Status)
}

func scanClaimWithFullItem(row scanner, result *domain.ClaimWithItem) error {
	item := &result.Item
	return scanClaim(row, result, &item.ID, &item.Category, &item.PublicDescription,
		&item.FoundPlace, &item.FoundAt, &item.StorageLocation, &item.PrivateMarks,
		&item.Status, &item.CreatedBy, &item.CreatedAt)
}

func claimReadError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrClaimNotFound
	}
	if err != nil {
		return fmt.Errorf("чтение обращения: %w", err)
	}
	return nil
}

func collectClaims(rows pgx.Rows, scan func(scanner, *domain.ClaimWithItem) error) ([]domain.ClaimWithItem, error) {
	results := make([]domain.ClaimWithItem, 0)
	for rows.Next() {
		var result domain.ClaimWithItem
		if err := scan(rows, &result); err != nil {
			return nil, fmt.Errorf("чтение обращения: %w", err)
		}
		results = append(results, result)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("чтение обращений: %w", err)
	}
	return results, nil
}
