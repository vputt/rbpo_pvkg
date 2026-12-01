package dto

import "github.com/vputt/rbpo_pvkg/internal/domain"

// Преобразования домена в ответы собраны в одном файле: состав любого ответа видно
// целиком, не переходя по обработчикам.

func ItemPublic(item domain.Item) ItemPublicResponse {
	return ItemPublicResponse{
		ItemID:            item.ID,
		Category:          item.Category,
		PublicDescription: item.PublicDescription,
		FoundPlace:        item.FoundPlace,
		FoundAt:           item.FoundAt,
		Status:            item.Status,
	}
}

func ItemFull(item domain.Item) ItemFullResponse {
	return ItemFullResponse{
		ItemID:            item.ID,
		Category:          item.Category,
		PublicDescription: item.PublicDescription,
		FoundPlace:        item.FoundPlace,
		FoundAt:           item.FoundAt,
		StorageLocation:   item.StorageLocation,
		PrivateMarks:      item.PrivateMarks,
		Status:            item.Status,
		CreatedBy:         item.CreatedBy,
		CreatedAt:         item.CreatedAt,
	}
}

// ItemsPublic и ItemsFull возвращают пустой срез, а не nil: каталог без находок
// отдаётся как [], а не как null.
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

// ClaimWithItem собирает ответ об обращении. Находка вкладывается только в публичном
// составе - в том числе для сотрудника: полная карточка доступна ему отдельным запросом.
func ClaimWithItem(claim domain.Claim, item domain.Item) ClaimResponse {
	return ClaimResponse{
		ClaimID:           claim.ID,
		Item:              ItemPublic(item),
		OwnershipMarks:    claim.OwnershipMarks,
		LossCircumstances: claim.LossCircumstances,
		Status:            claim.Status,
		CreatedAt:         claim.CreatedAt,
	}
}
