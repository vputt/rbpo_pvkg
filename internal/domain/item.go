package domain

import (
	"context"
	"errors"
	"time"
)

const (
	StatusAvailable = "available"
	StatusReserved  = "reserved"
	StatusIssued    = "issued"
)

var ErrItemNotFound = errors.New("находка не найдена")

// Item - карточка находки целиком, вместе с закрытыми сведениями. Состав ответа
// клиенту задаётся отдельными структурами пакета dto (D-02), поэтому json-тегов здесь нет.
type Item struct {
	ID                int64
	Category          string
	PublicDescription string
	FoundPlace        string
	FoundAt           time.Time
	StorageLocation   string
	PrivateMarks      string
	Status            string
	CreatedBy         int64
	CreatedAt         time.Time
}

// ItemRepository различает полное и публичное чтение: публичные методы не выбирают
// закрытые колонки запросом, поэтому место хранения и закрытые признаки не попадают
// в домен даже до преобразования в ответ (SR-05).
type ItemRepository interface {
	Create(ctx context.Context, item Item) (Item, error)
	ByID(ctx context.Context, id int64) (Item, error)
	List(ctx context.Context) ([]Item, error)
	AvailablePublicByID(ctx context.Context, id int64) (Item, error)
	ListAvailablePublic(ctx context.Context) ([]Item, error)
}
