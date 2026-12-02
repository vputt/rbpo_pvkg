package domain

import (
	"context"
	"errors"
	"time"
)

const (
	ClaimPending   = "pending"
	ClaimApproved  = "approved"
	ClaimCompleted = "completed"
	ClaimRejected  = "rejected"
)

var (
	ErrClaimNotFound = errors.New("обращение не найдено")
	ErrClaimConflict = errors.New("обращение нельзя создать")
)

// Claim - обращение пользователя по находке. Автор и состояние назначает сервер (SR-06),
// поэтому из запроса заполняются только ItemID, OwnershipMarks и LossCircumstances.
type Claim struct {
	ID                int64
	ItemID            int64
	UserID            int64
	OwnershipMarks    string
	LossCircumstances string
	Status            string
	DecidedBy         *int64
	DecidedAt         *time.Time
	CreatedAt         time.Time
}

// ClaimWithItem связывает обращение с находкой. Репозиторий заполняет только публичные
// поля Item при чтении для пользователя и полную карточку при чтении для сотрудника.
type ClaimWithItem struct {
	Claim Claim
	Item  Item
}

type ClaimRepository interface {
	Create(ctx context.Context, claim Claim) (ClaimWithItem, error)
	ByIDForUser(ctx context.Context, id, userID int64) (ClaimWithItem, error)
	ByID(ctx context.Context, id int64) (ClaimWithItem, error)
	ListForUser(ctx context.Context, userID int64, itemID *int64) ([]ClaimWithItem, error)
	List(ctx context.Context, itemID *int64) ([]ClaimWithItem, error)
}
