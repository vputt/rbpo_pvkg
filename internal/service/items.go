package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/vputt/rbpo_pvkg/internal/domain"
)

// ErrItemInvalid - отказ по предметным условиям. Причина дописывается к ошибке и уходит
// клиенту в теле `400`, поэтому оборачивать этой ошибкой что-либо, кроме проверки полей,
// нельзя: так в ответ попали бы внутренние подробности.
var ErrItemInvalid = errors.New("находка заполнена неверно")

type Items struct {
	repository domain.ItemRepository
}

func NewItems(repository domain.ItemRepository) *Items {
	return &Items{repository: repository}
}

// Register создаёт карточку находки. Состояние и автора назначает сервер: из запроса они
// не принимаются (SR-06), автор приходит из личности запроса (SR-07).
func (s *Items) Register(ctx context.Context, item domain.Item, authorID int64) (domain.Item, error) {
	item.Category = strings.TrimSpace(item.Category)
	item.PublicDescription = strings.TrimSpace(item.PublicDescription)
	item.FoundPlace = strings.TrimSpace(item.FoundPlace)
	item.StorageLocation = strings.TrimSpace(item.StorageLocation)
	item.PrivateMarks = strings.TrimSpace(item.PrivateMarks)

	required := []struct {
		value  string
		reason string
	}{
		{item.Category, "категория не заполнена"},
		{item.PublicDescription, "открытое описание не заполнено"},
		{item.FoundPlace, "место обнаружения не заполнено"},
		{item.StorageLocation, "место хранения не заполнено"},
		{item.PrivateMarks, "закрытые признаки не заполнены"},
	}
	for _, field := range required {
		if field.value == "" {
			return domain.Item{}, fmt.Errorf("%w: %s", ErrItemInvalid, field.reason)
		}
	}

	switch {
	case item.FoundAt.IsZero():
		return domain.Item{}, fmt.Errorf("%w: время обнаружения не заполнено", ErrItemInvalid)
	case item.FoundAt.After(time.Now()):
		return domain.Item{}, fmt.Errorf("%w: время обнаружения в будущем", ErrItemInvalid)
	case authorID == 0:
		return domain.Item{}, fmt.Errorf("%w: автор не определён", ErrItemInvalid)
	}

	item.Status = domain.StatusAvailable
	item.CreatedBy = authorID
	return s.repository.Create(ctx, item)
}

// Catalog и Card выбирают состав по роли уже на уровне запроса: сотруднику - полные
// строки, обычному пользователю - только публичные колонки и только находки в состоянии
// `available`. Второй уровень ограничения - структура ответа в пакете dto (D-02).
func (s *Items) Catalog(ctx context.Context, role string) ([]domain.Item, error) {
	if role == domain.RoleStaff {
		return s.repository.List(ctx)
	}
	return s.repository.ListAvailablePublic(ctx)
}

func (s *Items) Card(ctx context.Context, role string, id int64) (domain.Item, error) {
	if role == domain.RoleStaff {
		return s.repository.ByID(ctx, id)
	}
	return s.repository.AvailablePublicByID(ctx, id)
}
