package domain

import "time"

const (
	ClaimPending   = "pending"
	ClaimApproved  = "approved"
	ClaimCompleted = "completed"
	ClaimRejected  = "rejected"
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
	// Решение сотрудника: до рассмотрения обоих полей нет.
	DecidedBy *int64
	DecidedAt *time.Time
	CreatedAt time.Time
}
