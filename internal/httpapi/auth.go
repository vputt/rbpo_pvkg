package httpapi

import (
	"context"
	"errors"
	"log"
	"net/http"

	"github.com/vputt/rbpo_pvkg/internal/httpapi/dto"
	"github.com/vputt/rbpo_pvkg/internal/service"
)

type Authenticator interface {
	Login(ctx context.Context, login, password string) (service.LoginResult, error)
}

type AuthHandlers struct {
	Login http.HandlerFunc
}

func NewAuthHandlers(auth Authenticator) *AuthHandlers {
	return &AuthHandlers{Login: loginHandler(auth)}
}

func loginHandler(auth Authenticator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var request dto.LoginRequest
		if !decodeRequest(w, r, &request, "ожидаются только поля login и password") {
			return
		}

		result, err := auth.Login(r.Context(), request.Login, request.Password)
		switch {
		case errors.Is(err, service.ErrInvalidCredentials):
			writeError(w, http.StatusUnauthorized, codeInvalidCredentials, "неверный логин или пароль")
			return
		case errors.Is(err, service.ErrLoginLocked):
			writeError(w, http.StatusTooManyRequests, codeTooManyAttempts, "слишком много неудачных попыток входа, попробуйте позже")
			return
		case err != nil:
			log.Printf("вход: %v", err)
			writeError(w, http.StatusInternalServerError, codeInternalError, messageInternalError)
			return
		}

		writeJSON(w, http.StatusOK, dto.LoginResponse{Token: result.Token, ExpiresAt: result.ExpiresAt})
	}
}
