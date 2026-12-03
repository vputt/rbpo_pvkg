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

const expectedClaimFields = "ожидаются только поля item_id, ownership_marks, loss_circumstances"

type ClaimService interface {
	Submit(ctx context.Context, claim domain.Claim, authorID int64) (domain.ClaimWithItem, error)
	Card(ctx context.Context, identity domain.Identity, id int64) (domain.ClaimWithItem, error)
	List(ctx context.Context, identity domain.Identity, itemID *int64) ([]domain.ClaimWithItem, error)
}

type DecisionService interface {
	Approve(ctx context.Context, claimID, staffID int64) (domain.ClaimWithItem, error)
	Reject(ctx context.Context, claimID, staffID int64) (domain.ClaimWithItem, error)
	Issue(ctx context.Context, claimID, staffID int64) (domain.Issuance, error)
}

type ClaimHandlers struct {
	claims    ClaimService
	decisions DecisionService
}

func (h *ClaimHandlers) hasDecisions() bool { return h != nil && h.decisions != nil }

func NewClaimHandlers(claims ClaimService, decisions ...DecisionService) *ClaimHandlers {
	handlers := &ClaimHandlers{claims: claims}
	if len(decisions) != 0 {
		handlers.decisions = decisions[0]
	}
	return handlers
}

func (h *ClaimHandlers) Create(w http.ResponseWriter, r *http.Request) {
	identity, ok := IdentityFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, codeUnauthorized, messageUnauthorized)
		return
	}

	var request dto.ClaimCreateRequest
	if !decodeRequest(w, r, &request, expectedClaimFields) {
		return
	}

	created, err := h.claims.Submit(r.Context(), domain.Claim{
		ItemID:            request.ItemID,
		OwnershipMarks:    request.OwnershipMarks,
		LossCircumstances: request.LossCircumstances,
	}, identity.UserID)
	switch {
	case errors.Is(err, service.ErrClaimInvalid):
		writeError(w, http.StatusBadRequest, codeInvalidRequest, err.Error())
	case errors.Is(err, domain.ErrClaimConflict):
		writeError(w, http.StatusConflict, codeConflict, messageClaimConflict)
	case err != nil:
		log.Printf("создание обращения: %v", err)
		writeError(w, http.StatusInternalServerError, codeInternalError, messageInternalError)
	default:
		writeJSON(w, http.StatusCreated, dto.ClaimPublic(created))
	}
}

func (h *ClaimHandlers) Card(w http.ResponseWriter, r *http.Request) {
	identity, ok := IdentityFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, codeUnauthorized, messageUnauthorized)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, codeNotFound, messageClaimNotFound)
		return
	}

	claim, err := h.claims.Card(r.Context(), identity, id)
	switch {
	case errors.Is(err, domain.ErrClaimNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, messageClaimNotFound)
	case err != nil:
		log.Printf("чтение обращения: %v", err)
		writeError(w, http.StatusInternalServerError, codeInternalError, messageInternalError)
	case identity.Role == domain.RoleStaff:
		writeJSON(w, http.StatusOK, dto.ClaimFull(claim))
	default:
		writeJSON(w, http.StatusOK, dto.ClaimPublic(claim))
	}
}

func (h *ClaimHandlers) Approve(w http.ResponseWriter, r *http.Request) {
	h.decide(w, r, h.decisions.Approve)
}

func (h *ClaimHandlers) Reject(w http.ResponseWriter, r *http.Request) {
	h.decide(w, r, h.decisions.Reject)
}

func (h *ClaimHandlers) decide(w http.ResponseWriter, r *http.Request, action func(context.Context, int64, int64) (domain.ClaimWithItem, error)) {
	identity, ok := IdentityFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, codeUnauthorized, messageUnauthorized)
		return
	}
	id, ok := positivePathID(w, r, messageClaimNotFound)
	if !ok {
		return
	}
	result, err := action(r.Context(), id, identity.UserID)
	switch {
	case errors.Is(err, domain.ErrClaimNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, messageClaimNotFound)
	case service.IsDecisionConflict(err):
		writeError(w, http.StatusConflict, codeConflict, messageDecisionConflict)
	case err != nil:
		log.Printf("решение по обращению: %v", err)
		writeError(w, http.StatusInternalServerError, codeInternalError, messageInternalError)
	default:
		writeJSON(w, http.StatusOK, dto.ClaimFull(result))
	}
}

func (h *ClaimHandlers) Issue(w http.ResponseWriter, r *http.Request) {
	identity, ok := IdentityFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, codeUnauthorized, messageUnauthorized)
		return
	}
	id, ok := positivePathID(w, r, messageClaimNotFound)
	if !ok {
		return
	}
	issuance, err := h.decisions.Issue(r.Context(), id, identity.UserID)
	switch {
	case errors.Is(err, domain.ErrClaimNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, messageClaimNotFound)
	case service.IsDecisionConflict(err):
		writeError(w, http.StatusConflict, codeConflict, messageDecisionConflict)
	case err != nil:
		log.Printf("выдача находки: %v", err)
		writeError(w, http.StatusInternalServerError, codeInternalError, messageInternalError)
	default:
		writeJSON(w, http.StatusOK, dto.Issuance(issuance))
	}
}

func positivePathID(w http.ResponseWriter, r *http.Request, notFoundMessage string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, codeNotFound, notFoundMessage)
		return 0, false
	}
	return id, true
}

func (h *ClaimHandlers) List(w http.ResponseWriter, r *http.Request) {
	identity, ok := IdentityFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, codeUnauthorized, messageUnauthorized)
		return
	}

	var itemID *int64
	if raw := r.URL.Query().Get("item_id"); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || parsed <= 0 {
			writeError(w, http.StatusBadRequest, codeInvalidRequest, "item_id должен быть положительным целым числом")
			return
		}
		itemID = &parsed
	}

	claims, err := h.claims.List(r.Context(), identity, itemID)
	if err != nil {
		log.Printf("список обращений: %v", err)
		writeError(w, http.StatusInternalServerError, codeInternalError, messageInternalError)
		return
	}
	if identity.Role == domain.RoleStaff {
		writeJSON(w, http.StatusOK, dto.ClaimsFull(claims))
		return
	}
	writeJSON(w, http.StatusOK, dto.ClaimsPublic(claims))
}
