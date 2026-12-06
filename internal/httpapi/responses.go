package httpapi

import (
	"encoding/json"
	"io"
	"log"
	"net/http"

	"github.com/vputt/rbpo_pvkg/internal/httpapi/dto"
)

const (
	codeInvalidRequest     = "invalid_request"
	codeInvalidCredentials = "invalid_credentials"
	codeTooManyAttempts    = "too_many_attempts"
	codeUnauthorized       = "unauthorized"
	codeForbidden          = "forbidden"
	codeNotFound           = "not_found"
	codeConflict           = "conflict"
	codeInternalError      = "internal_error"
)

const (
	messageInternalError    = "внутренняя ошибка"
	messageUnauthorized     = "требуется действующий токен сессии"
	messageForbidden        = "операция доступна только сотруднику"
	messageItemNotFound     = "находка не найдена"
	messageClaimNotFound    = "обращение не найдено"
	messageClaimConflict    = "обращение нельзя создать для этой находки"
	messageDecisionConflict = "операция недопустима в текущем состоянии"
)

// writeError отдаёт тело ошибки в одном виде на весь API. Подробности сюда не попадают:
// ни SQL, ни имена таблиц, ни пути, ни стек.
func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, dto.ErrorResponse{Error: dto.ErrorDetails{Code: code, Message: message}})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	body, err := json.Marshal(payload)
	if err != nil {
		log.Printf("ответ не сформирован: %v", err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		writeBody(w, []byte(`{"error":{"code":"internal_error","message":"внутренняя ошибка"}}`))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	writeBody(w, body)
}

func writeBody(w http.ResponseWriter, body []byte) {
	n, err := w.Write(body)
	if err != nil {
		log.Printf("ошибка записи HTTP-ответа: %v", err)
		return
	}
	if n != len(body) {
		log.Printf("ошибка записи HTTP-ответа: %v", io.ErrShortWrite)
	}
}
