package httpapi

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/vputt/rbpo_pvkg/internal/domain"
	"github.com/vputt/rbpo_pvkg/internal/httpapi/dto"
	"github.com/vputt/rbpo_pvkg/internal/service"
)

const expectedItemFields = "ожидаются только поля category, public_description, found_place, found_at, storage_location, private_marks"

type ItemService interface {
	Register(ctx context.Context, item domain.Item, authorID int64) (domain.Item, error)
	Catalog(ctx context.Context, role string) ([]domain.Item, error)
	Card(ctx context.Context, role string, id int64) (domain.Item, error)
}

type ItemHandlers struct {
	items ItemService
}

func NewItemHandlers(items ItemService) *ItemHandlers {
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

// List отдаёт каталог. Состав ответа определяет роль из серверной сессии: сотруднику -
// полные карточки, остальным - публичные.
func (h *ItemHandlers) List(w http.ResponseWriter, r *http.Request) {
	identity, ok := IdentityFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, codeUnauthorized, messageUnauthorized)
		return
	}

	items, err := h.items.Catalog(r.Context(), identity.Role)
	if err != nil {
		log.Printf("каталог находок: %v", err)
		writeError(w, http.StatusInternalServerError, codeInternalError, messageInternalError)
		return
	}

	if identity.Role == domain.RoleStaff {
		writeJSON(w, http.StatusOK, dto.ItemsFull(items))
		return
	}
	writeJSON(w, http.StatusOK, dto.ItemsPublic(items))
}

// Card отдаёт одну находку. Неизвестная находка и находка, недоступная этой роли,
// отвечают одинаково - `404`: по ответу нельзя установить, существует ли запись.
func (h *ItemHandlers) Card(w http.ResponseWriter, r *http.Request) {
	identity, ok := IdentityFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, codeUnauthorized, messageUnauthorized)
		return
	}

	// Из запроса читается только идентификатор находки: личность берётся из сессии (SR-07).
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, codeNotFound, messageItemNotFound)
		return
	}

	item, err := h.items.Card(r.Context(), identity.Role, id)
	switch {
	case errors.Is(err, domain.ErrItemNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, messageItemNotFound)
		return
	case err != nil:
		log.Printf("карточка находки: %v", err)
		writeError(w, http.StatusInternalServerError, codeInternalError, messageInternalError)
		return
	}

	if identity.Role == domain.RoleStaff {
		writeJSON(w, http.StatusOK, dto.ItemFull(item))
		return
	}
	writeJSON(w, http.StatusOK, dto.ItemPublic(item))
}
