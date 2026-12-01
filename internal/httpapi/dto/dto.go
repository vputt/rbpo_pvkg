// Пакет dto содержит контракты HTTP-запросов и ответов. Домен в них не участвует:
// по D-02 состав каждого ответа задан явным списком полей, поэтому новое поле в
// таблице или в доменной структуре не попадает в ответ само собой.
package dto

import "time"

// ItemCreateRequest - то, что сотрудник присылает при регистрации находки.
// Состояние и автора назначает сервер, поэтому их здесь нет.
type ItemCreateRequest struct {
	Category          string    `json:"category"`
	PublicDescription string    `json:"public_description"`
	FoundPlace        string    `json:"found_place"`
	FoundAt           time.Time `json:"found_at"`
	StorageLocation   string    `json:"storage_location"`
	PrivateMarks      string    `json:"private_marks"`
}

// ItemPublicResponse - состав находки для обычного пользователя: без private_marks
// и storage_location. Используется и во вложенных объектах, иначе закрытые признаки
// уходят пользователю через собственное обращение (SR-05, пересмотр D-02).
type ItemPublicResponse struct {
	ItemID            int64     `json:"item_id"`
	Category          string    `json:"category"`
	PublicDescription string    `json:"public_description"`
	FoundPlace        string    `json:"found_place"`
	FoundAt           time.Time `json:"found_at"`
	Status            string    `json:"status"`
}

// ItemFullResponse возвращается только роли staff.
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

// ClaimCreateRequest - состав обращения по D-02: только находка и доводы заявителя.
type ClaimCreateRequest struct {
	ItemID            int64  `json:"item_id"`
	OwnershipMarks    string `json:"ownership_marks"`
	LossCircumstances string `json:"loss_circumstances"`
}

type ClaimResponse struct {
	ClaimID           int64              `json:"claim_id"`
	Item              ItemPublicResponse `json:"item"`
	OwnershipMarks    string             `json:"ownership_marks"`
	LossCircumstances string             `json:"loss_circumstances"`
	Status            string             `json:"status"`
	CreatedAt         time.Time          `json:"created_at"`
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
