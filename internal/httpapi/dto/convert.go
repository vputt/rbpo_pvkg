package dto

import "github.com/vputt/rbpo_pvkg/internal/domain"

func ItemPublic(item domain.Item) ItemPublicResponse {
	return ItemPublicResponse{ItemID: item.ID, Category: item.Category,
		PublicDescription: item.PublicDescription, FoundPlace: item.FoundPlace,
		FoundAt: item.FoundAt, Status: item.Status}
}

func ItemFull(item domain.Item) ItemFullResponse {
	return ItemFullResponse{ItemID: item.ID, Category: item.Category,
		PublicDescription: item.PublicDescription, FoundPlace: item.FoundPlace,
		FoundAt: item.FoundAt, StorageLocation: item.StorageLocation,
		PrivateMarks: item.PrivateMarks, Status: item.Status,
		CreatedBy: item.CreatedBy, CreatedAt: item.CreatedAt}
}

func ItemsPublic(items []domain.Item) []ItemPublicResponse {
	responses := make([]ItemPublicResponse, 0, len(items))
	for _, item := range items {
		responses = append(responses, ItemPublic(item))
	}
	return responses
}

func ItemsFull(items []domain.Item) []ItemFullResponse {
	responses := make([]ItemFullResponse, 0, len(items))
	for _, item := range items {
		responses = append(responses, ItemFull(item))
	}
	return responses
}

func ClaimPublic(view domain.ClaimWithItem) ClaimResponse {
	claim := view.Claim
	return ClaimResponse{ClaimID: claim.ID, Item: ItemPublic(view.Item),
		OwnershipMarks: claim.OwnershipMarks, LossCircumstances: claim.LossCircumstances,
		Status: claim.Status, CreatedAt: claim.CreatedAt}
}

// ClaimWithItem сохранён как имя преобразования для существующих проверок D-02.
func ClaimWithItem(claim domain.Claim, item domain.Item) ClaimResponse {
	return ClaimPublic(domain.ClaimWithItem{Claim: claim, Item: item})
}

func ClaimFull(view domain.ClaimWithItem) ClaimFullResponse {
	claim := view.Claim
	return ClaimFullResponse{ClaimID: claim.ID, UserID: claim.UserID,
		Item: ItemFull(view.Item), OwnershipMarks: claim.OwnershipMarks,
		LossCircumstances: claim.LossCircumstances, Status: claim.Status,
		DecidedBy: claim.DecidedBy, DecidedAt: claim.DecidedAt, CreatedAt: claim.CreatedAt}
}

func ClaimsPublic(claims []domain.ClaimWithItem) []ClaimResponse {
	responses := make([]ClaimResponse, 0, len(claims))
	for _, claim := range claims {
		responses = append(responses, ClaimPublic(claim))
	}
	return responses
}

func Issuance(issuance domain.Issuance) IssuanceResponse {
	return IssuanceResponse{IssuanceID: issuance.ID, ItemID: issuance.ItemID,
		ClaimID: issuance.ClaimID, IssuedBy: issuance.IssuedBy, IssuedAt: issuance.IssuedAt}
}

func ClaimsFull(claims []domain.ClaimWithItem) []ClaimFullResponse {
	responses := make([]ClaimFullResponse, 0, len(claims))
	for _, claim := range claims {
		responses = append(responses, ClaimFull(claim))
	}
	return responses
}
