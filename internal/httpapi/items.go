package httpapi

import (
	"context"
	"errors"
	"log"
	"net/http"

	"github.com/vputt/rbpo_pvkg/internal/domain"
	"github.com/vputt/rbpo_pvkg/internal/httpapi/dto"
	"github.com/vputt/rbpo_pvkg/internal/service"
)

const expectedItemFields = "ожидаются только поля category, public_description, found_place, found_at, storage_location, private_marks"

type ItemRegistrar interface {
	Register(ctx context.Context, item domain.Item, authorID int64) (domain.Item, error)
}

type ItemHandlers struct {
	items ItemRegistrar
}

func NewItemHandlers(items ItemRegistrar) *ItemHandlers {
	return &ItemHandlers{items: items}
}

// Create регистрирует находку. Маршрут закрыт проверкой сессии и ролью `staff` в роутере,
// поэтому тело разбирается уже после обеих проверок.
func (h *ItemHandlers) Create(w http.ResponseWriter, r *http.Request) {
	identity, ok := IdentityFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, codeUnauthorized, messageUnauthorized)
		return
	}

	var request dto.ItemCreateRequest
	if !decodeRequest(w, r, &request, expectedItemFields) {
		return
	}

	created, err := h.items.Register(r.Context(), domain.Item{
		Category:          request.Category,
		PublicDescription: request.PublicDescription,
		FoundPlace:        request.FoundPlace,
		FoundAt:           request.FoundAt,
		StorageLocation:   request.StorageLocation,
		PrivateMarks:      request.PrivateMarks,
	}, identity.UserID)
	switch {
	case errors.Is(err, service.ErrItemInvalid):
		writeError(w, http.StatusBadRequest, codeInvalidRequest, err.Error())
		return
	case err != nil:
		log.Printf("регистрация находки: %v", err)
		writeError(w, http.StatusInternalServerError, codeInternalError, messageInternalError)
		return
	}

	writeJSON(w, http.StatusCreated, dto.ItemFull(created))
}
