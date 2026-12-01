//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/vputt/rbpo_pvkg/internal/domain"
	"github.com/vputt/rbpo_pvkg/internal/service"
	"github.com/vputt/rbpo_pvkg/internal/storage/postgres"
)

const unknownItemID = int64(1000000)

func TestItemStoreSavesWholeCardAndAssignsIdentity(t *testing.T) {
	pool := prepareDatabase(t)
	ctx := context.Background()
	staff := createTrainingStaff(t, pool)
	store := postgres.NewItemStore(pool)

	foundAt := time.Date(2026, 12, 1, 10, 30, 0, 0, time.UTC)
	created, err := store.Create(ctx, domain.Item{
		Category:          "телефон",
		PublicDescription: "чёрный смартфон в силиконовом чехле",
		FoundPlace:        "читальный зал",
		FoundAt:           foundAt,
		StorageLocation:   "сейф 7, полка 3",
		PrivateMarks:      "гравировка ВМ-114",
		Status:            domain.StatusAvailable,
		CreatedBy:         staff.ID,
	})
	if err != nil {
		t.Fatalf("create item: %v", err)
	}

	if created.ID == 0 {
		t.Error("identifier is assigned by the database, it must come back from the insert")
	}
	if created.Status != domain.StatusAvailable {
		t.Errorf("status = %q, want %q", created.Status, domain.StatusAvailable)
	}
	if created.CreatedAt.IsZero() {
		t.Error("created_at is set by the database clock, it must come back from the insert")
	}

	read, err := store.ByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("read item: %v", err)
	}
	if read.StorageLocation != created.StorageLocation || read.PrivateMarks != created.PrivateMarks {
		t.Errorf("closed data of the card = %q / %q, want it stored as given", read.StorageLocation, read.PrivateMarks)
	}
	if !read.FoundAt.Equal(foundAt) || read.CreatedBy != staff.ID {
		t.Errorf("found_at = %s, created_by = %d, want %s and %d", read.FoundAt, read.CreatedBy, foundAt, staff.ID)
	}
	if read.Category != created.Category || read.PublicDescription != created.PublicDescription || read.FoundPlace != created.FoundPlace {
		t.Errorf("open fields of the card came back changed: %+v", read)
	}

	items, err := store.List(ctx)
	if err != nil {
		t.Fatalf("list items: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("list returned %d cards, want 1", len(items))
	}
	listed := items[0]
	sameRow := listed.ID == read.ID && listed.Category == read.Category &&
		listed.PublicDescription == read.PublicDescription && listed.FoundPlace == read.FoundPlace &&
		listed.StorageLocation == read.StorageLocation && listed.PrivateMarks == read.PrivateMarks &&
		listed.Status == read.Status && listed.CreatedBy == read.CreatedBy &&
		listed.FoundAt.Equal(read.FoundAt) && listed.CreatedAt.Equal(read.CreatedAt)
	if !sameRow {
		t.Errorf("list = %+v, want the same columns as the single-card read %+v", listed, read)
	}
}

func TestItemStoreReportsMissingCard(t *testing.T) {
	pool := prepareDatabase(t)

	if _, err := postgres.NewItemStore(pool).ByID(context.Background(), unknownItemID); !errors.Is(err, domain.ErrItemNotFound) {
		t.Errorf("read of an unknown card = %v, want domain.ErrItemNotFound", err)
	}
}

func TestItemStoreListsEmptyCatalogAsEmptySlice(t *testing.T) {
	pool := prepareDatabase(t)

	items, err := postgres.NewItemStore(pool).List(context.Background())
	if err != nil {
		t.Fatalf("list items: %v", err)
	}
	if items == nil || len(items) != 0 {
		t.Errorf("empty catalog = %#v, want an empty slice", items)
	}
}

// Состояние находки назначает сценарий, но ограничение схемы остаётся второй проверкой:
// значение не из набора `available`/`reserved`/`issued` в таблицу не попадёт.
func TestItemStoreRefusesUnknownStatus(t *testing.T) {
	pool := prepareDatabase(t)
	staff := createTrainingStaff(t, pool)

	_, err := postgres.NewItemStore(pool).Create(context.Background(), domain.Item{
		Category:          "телефон",
		PublicDescription: "описание",
		FoundPlace:        "читальный зал",
		FoundAt:           time.Now(),
		StorageLocation:   "сейф 7",
		PrivateMarks:      "гравировка",
		Status:            "одобрено",
		CreatedBy:         staff.ID,
	})
	if err == nil {
		t.Fatal("a status outside the documented set must be refused by the schema")
	}
}

func createTrainingStaff(t *testing.T, pool *pgxpool.Pool) domain.User {
	t.Helper()
	staff, err := service.NewUsers(postgres.NewUserStore(pool)).Create(context.Background(), "demo-staff", trainingPassword, domain.RoleStaff)
	if err != nil {
		t.Fatalf("create training staff: %v", err)
	}
	return staff
}
