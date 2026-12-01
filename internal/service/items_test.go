package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/vputt/rbpo_pvkg/internal/domain"
	"github.com/vputt/rbpo_pvkg/internal/service"
)

type itemRepositoryStub struct {
	calls   int
	saved   domain.Item
	used    string
	failure error
}

func (s *itemRepositoryStub) Create(ctx context.Context, item domain.Item) (domain.Item, error) {
	s.calls++
	s.saved = item
	if s.failure != nil {
		return domain.Item{}, s.failure
	}
	item.ID = 1
	return item, nil
}

// used запоминает, каким методом хранилища воспользовался сценарий: именно выбор метода
// определяет, выбираются ли закрытые колонки запросом.
func (s *itemRepositoryStub) ByID(ctx context.Context, id int64) (domain.Item, error) {
	s.used = "ByID"
	return domain.Item{ID: id, Status: domain.StatusReserved, PrivateMarks: "гравировка"}, nil
}

func (s *itemRepositoryStub) List(ctx context.Context) ([]domain.Item, error) {
	s.used = "List"
	return []domain.Item{{ID: 1, Status: domain.StatusReserved, PrivateMarks: "гравировка"}}, nil
}

func (s *itemRepositoryStub) AvailablePublicByID(ctx context.Context, id int64) (domain.Item, error) {
	s.used = "AvailablePublicByID"
	return domain.Item{ID: id, Status: domain.StatusAvailable}, nil
}

func (s *itemRepositoryStub) ListAvailablePublic(ctx context.Context) ([]domain.Item, error) {
	s.used = "ListAvailablePublic"
	return []domain.Item{{ID: 1, Status: domain.StatusAvailable}}, nil
}

func draft() domain.Item {
	return domain.Item{
		Category:          "телефон",
		PublicDescription: "чёрный смартфон",
		FoundPlace:        "читальный зал",
		FoundAt:           time.Date(2026, 12, 1, 10, 30, 0, 0, time.UTC),
		StorageLocation:   "сейф 7",
		PrivateMarks:      "гравировка ВМ-114",
	}
}

func TestRegisterAssignsStatusAndAuthor(t *testing.T) {
	repository := &itemRepositoryStub{}

	created, err := service.NewItems(repository).Register(context.Background(), draft(), 9)
	if err != nil {
		t.Fatalf("register: %v", err)
	}

	if created.Status != domain.StatusAvailable {
		t.Errorf("status = %q, want %q: состояние назначает сервер", created.Status, domain.StatusAvailable)
	}
	if created.CreatedBy != 9 {
		t.Errorf("created_by = %d, want 9", created.CreatedBy)
	}
	if repository.saved.Status != domain.StatusAvailable || repository.saved.CreatedBy != 9 {
		t.Errorf("в хранилище ушло %+v, want состояние available и автора 9", repository.saved)
	}
}

// Состояние и автор из запроса не принимаются даже если дошли до сценария: их
// перезаписывает сам сценарий.
func TestRegisterOverwritesStatusAndAuthorFromRequest(t *testing.T) {
	repository := &itemRepositoryStub{}
	item := draft()
	item.Status = domain.StatusIssued
	item.CreatedBy = 1

	created, err := service.NewItems(repository).Register(context.Background(), item, 9)
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if created.Status != domain.StatusAvailable || created.CreatedBy != 9 {
		t.Errorf("created = %+v, want available и автора 9", created)
	}
}

func TestRegisterTrimsTextFields(t *testing.T) {
	repository := &itemRepositoryStub{}
	item := draft()
	item.Category = "  телефон  "
	item.PrivateMarks = "\tгравировка ВМ-114\n"

	if _, err := service.NewItems(repository).Register(context.Background(), item, 9); err != nil {
		t.Fatalf("register: %v", err)
	}
	if repository.saved.Category != "телефон" || repository.saved.PrivateMarks != "гравировка ВМ-114" {
		t.Errorf("в хранилище ушло %q / %q, want без крайних пробелов", repository.saved.Category, repository.saved.PrivateMarks)
	}
}

func TestRegisterRefusesIncompleteCard(t *testing.T) {
	cases := map[string]func(*domain.Item){
		"без категории":           func(i *domain.Item) { i.Category = "   " },
		"без описания":            func(i *domain.Item) { i.PublicDescription = "" },
		"без места обнаружения":   func(i *domain.Item) { i.FoundPlace = "" },
		"без места хранения":      func(i *domain.Item) { i.StorageLocation = "" },
		"без закрытых признаков":  func(i *domain.Item) { i.PrivateMarks = "" },
		"без времени обнаружения": func(i *domain.Item) { i.FoundAt = time.Time{} },
		"время в будущем":         func(i *domain.Item) { i.FoundAt = time.Now().Add(time.Hour) },
	}

	for name, spoil := range cases {
		repository := &itemRepositoryStub{}
		item := draft()
		spoil(&item)

		_, err := service.NewItems(repository).Register(context.Background(), item, 9)
		if !errors.Is(err, service.ErrItemInvalid) {
			t.Errorf("%s: err = %v, want service.ErrItemInvalid", name, err)
		}
		if repository.calls != 0 {
			t.Errorf("%s: неполная карточка не должна доходить до хранилища", name)
		}
	}
}

func TestRegisterRefusesUnknownAuthor(t *testing.T) {
	repository := &itemRepositoryStub{}

	_, err := service.NewItems(repository).Register(context.Background(), draft(), 0)
	if !errors.Is(err, service.ErrItemInvalid) {
		t.Errorf("err = %v, want service.ErrItemInvalid", err)
	}
	if repository.calls != 0 {
		t.Error("без автора запись не должна доходить до хранилища")
	}
}

// Роль решает не только состав ответа, но и то, какой запрос уходит в базу.
func TestCatalogAndCardChooseTheReadByRole(t *testing.T) {
	cases := []struct {
		role        string
		wantCatalog string
		wantCard    string
	}{
		{domain.RoleStaff, "List", "ByID"},
		{domain.RoleUser, "ListAvailablePublic", "AvailablePublicByID"},
		{"", "ListAvailablePublic", "AvailablePublicByID"},
	}

	for _, testCase := range cases {
		repository := &itemRepositoryStub{}
		items := service.NewItems(repository)

		if _, err := items.Catalog(context.Background(), testCase.role); err != nil {
			t.Fatalf("role %q: catalog: %v", testCase.role, err)
		}
		if repository.used != testCase.wantCatalog {
			t.Errorf("role %q: каталог прочитан методом %s, want %s", testCase.role, repository.used, testCase.wantCatalog)
		}

		if _, err := items.Card(context.Background(), testCase.role, 5); err != nil {
			t.Fatalf("role %q: card: %v", testCase.role, err)
		}
		if repository.used != testCase.wantCard {
			t.Errorf("role %q: карточка прочитана методом %s, want %s", testCase.role, repository.used, testCase.wantCard)
		}
	}
}
