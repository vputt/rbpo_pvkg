package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/vputt/rbpo_pvkg/internal/domain"
)

// itemColumns перечисляет колонки явно и в том же порядке, в котором их читает scanItem:
// `SELECT *` отдавал бы в домен любое поле, добавленное в таблицу позже.
const itemColumns = `id, category, public_description, found_place, found_at,
		storage_location, private_marks, status, created_by, created_at`

type ItemStore struct {
	db DB
}

var _ domain.ItemRepository = (*ItemStore)(nil)

func NewItemStore(db DB) *ItemStore {
	return &ItemStore{db: db}
}

// Create записывает находку как она пришла из сценария: состояние и автора назначает
// вызывающий код, а не клиент (SR-06). Возвращаются присвоенный идентификатор,
// сохранённое состояние и время создания по часам сервера БД.
func (s *ItemStore) Create(ctx context.Context, item domain.Item) (domain.Item, error) {
	err := s.db.QueryRow(ctx, `
		INSERT INTO items (category, public_description, found_place, found_at,
			storage_location, private_marks, status, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, status, created_at
	`, item.Category, item.PublicDescription, item.FoundPlace, item.FoundAt,
		item.StorageLocation, item.PrivateMarks, item.Status, item.CreatedBy).
		Scan(&item.ID, &item.Status, &item.CreatedAt)
	if err != nil {
		return domain.Item{}, fmt.Errorf("создание находки: %w", err)
	}
	return item, nil
}

func (s *ItemStore) ByID(ctx context.Context, id int64) (domain.Item, error) {
	var item domain.Item
	err := scanItem(s.db.QueryRow(ctx, `SELECT `+itemColumns+` FROM items WHERE id = $1`, id), &item)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Item{}, domain.ErrItemNotFound
	}
	if err != nil {
		return domain.Item{}, fmt.Errorf("чтение находки: %w", err)
	}
	return item, nil
}

func (s *ItemStore) List(ctx context.Context) ([]domain.Item, error) {
	rows, err := s.db.Query(ctx, `SELECT `+itemColumns+` FROM items ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("чтение каталога: %w", err)
	}
	defer rows.Close()

	items := make([]domain.Item, 0)
	for rows.Next() {
		var item domain.Item
		if err := scanItem(rows, &item); err != nil {
			return nil, fmt.Errorf("чтение находки: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("чтение каталога: %w", err)
	}
	return items, nil
}

func scanItem(row pgx.Row, item *domain.Item) error {
	return row.Scan(&item.ID, &item.Category, &item.PublicDescription, &item.FoundPlace,
		&item.FoundAt, &item.StorageLocation, &item.PrivateMarks, &item.Status,
		&item.CreatedBy, &item.CreatedAt)
}

// itemPublicColumns - публичный состав находки. Закрытых колонок здесь нет: запрос их
// не выбирает, поэтому в публичном ответе они не могут появиться даже при ошибке
// в преобразовании (SR-05).
const itemPublicColumns = `id, category, public_description, found_place, found_at, status`

func (s *ItemStore) AvailablePublicByID(ctx context.Context, id int64) (domain.Item, error) {
	var item domain.Item
	err := scanPublicItem(s.db.QueryRow(ctx, `
		SELECT `+itemPublicColumns+`
		FROM items
		WHERE id = $1 AND status = $2
	`, id, domain.StatusAvailable), &item)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Item{}, domain.ErrItemNotFound
	}
	if err != nil {
		return domain.Item{}, fmt.Errorf("чтение находки: %w", err)
	}
	return item, nil
}

func (s *ItemStore) ListAvailablePublic(ctx context.Context) ([]domain.Item, error) {
	rows, err := s.db.Query(ctx, `
		SELECT `+itemPublicColumns+`
		FROM items
		WHERE status = $1
		ORDER BY id
	`, domain.StatusAvailable)
	if err != nil {
		return nil, fmt.Errorf("чтение каталога: %w", err)
	}
	defer rows.Close()

	items := make([]domain.Item, 0)
	for rows.Next() {
		var item domain.Item
		if err := scanPublicItem(rows, &item); err != nil {
			return nil, fmt.Errorf("чтение находки: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("чтение каталога: %w", err)
	}
	return items, nil
}

func scanPublicItem(row pgx.Row, item *domain.Item) error {
	return row.Scan(&item.ID, &item.Category, &item.PublicDescription, &item.FoundPlace,
		&item.FoundAt, &item.Status)
}
