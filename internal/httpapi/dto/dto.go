// Пакет dto содержит контракты HTTP-запросов и ответов. Домен в них не участвует:
// по D-02 состав каждого ответа задан явным списком полей, поэтому новое поле в
// таблице или в доменной структуре не попадает в ответ само собой.
package dto

import "time"

type ItemCreateRequest struct {
	Category          string    `json:"category"`
	PublicDescription string    `json:"public_description"`
	FoundPlace        string    `json:"found_place"`
	FoundAt           time.Time `json:"found_at"`
	StorageLocation   string    `json:"storage_location"`
	PrivateMarks      string    `json:"private_marks"`
}

type ItemPublicResponse struct {
	ItemID            int64     `json:"item_id"`
	Category          string    `json:"category"`
	PublicDescription string    `json:"public_description"`
	FoundPlace        string    `json:"found_place"`
	FoundAt           time.Time `json:"found_at"`
	Status            string    `json:"status"`
}

type ItemFullResponse struct {
	ItemID            int64     `json:"item_id"`
	Category          string    `json:"category"`
	PublicDescription string    `json:"public_description"`
	FoundPlace        string    `json:"found_place"`
	FoundAt           time.Time `json:"found_at"`
	StorageLocation   string    `json:"storage_location"`
	PrivateMarks      string    `json:"private_marks"`
	Status            string    `json:"status"`
	CreatedBy         int64     `json:"created_by"`
	CreatedAt         time.Time `json:"created_at"`
}

type ClaimCreateRequest struct {
	ItemID            int64  `json:"item_id"`
	OwnershipMarks    string `json:"ownership_marks"`
	LossCircumstances string `json:"loss_circumstances"`
}

// ClaimResponse - пользовательский ответ: без автора, решения и закрытых полей находки.
type ClaimResponse struct {
	ClaimID           int64              `json:"claim_id"`
	Item              ItemPublicResponse `json:"item"`
	OwnershipMarks    string             `json:"ownership_marks"`
	LossCircumstances string             `json:"loss_circumstances"`
	Status            string             `json:"status"`
	CreatedAt         time.Time          `json:"created_at"`
}

// ClaimFullResponse нужен сотруднику для рассмотрения: содержит автора, решение и
// полную карточку находки. Обычному пользователю эта структура не возвращается.
type ClaimFullResponse struct {
	ClaimID           int64            `json:"claim_id"`
	UserID            int64            `json:"user_id"`
	Item              ItemFullResponse `json:"item"`
	OwnershipMarks    string           `json:"ownership_marks"`
	LossCircumstances string           `json:"loss_circumstances"`
	Status            string           `json:"status"`
	DecidedBy         *int64           `json:"decided_by"`
	DecidedAt         *time.Time       `json:"decided_at"`
	CreatedAt         time.Time        `json:"created_at"`
}

type IssuanceResponse struct {
	IssuanceID int64     `json:"issuance_id"`
	ItemID     int64     `json:"item_id"`
	ClaimID    int64     `json:"claim_id"`
	IssuedBy   int64     `json:"issued_by"`
	IssuedAt   time.Time `json:"issued_at"`
}

type LoginRequest struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

type LoginResponse struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

type ErrorResponse struct {
	Error ErrorDetails `json:"error"`
}

type ErrorDetails struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
