package dto_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/vputt/rbpo_pvkg/internal/domain"
	"github.com/vputt/rbpo_pvkg/internal/httpapi/dto"
)

// Значения закрытых полей выбраны так, чтобы их можно было искать в готовом JSON:
// SR-05 требует отсутствия не только имён полей, но и самих сведений.
const (
	storageLocation = "сейф 7, полка 3"
	privateMarks    = "гравировка ВМ-114 на внутренней стороне"
)

func foundItem() domain.Item {
	return domain.Item{
		ID:                42,
		Category:          "телефон",
		PublicDescription: "чёрный смартфон в силиконовом чехле",
		FoundPlace:        "читальный зал",
		FoundAt:           time.Date(2026, 12, 1, 10, 30, 0, 0, time.UTC),
		StorageLocation:   storageLocation,
		PrivateMarks:      privateMarks,
		Status:            domain.StatusAvailable,
		CreatedBy:         7,
		CreatedAt:         time.Date(2026, 12, 1, 11, 0, 0, 0, time.UTC),
	}
}

func marshal(t *testing.T, payload any) string {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(body)
}

func assertNoPrivateData(t *testing.T, where, body string) {
	t.Helper()
	for _, forbidden := range []string{"storage_location", "private_marks", storageLocation, privateMarks} {
		if strings.Contains(body, forbidden) {
			t.Errorf("%s: ответ содержит %q: %s", where, forbidden, body)
		}
	}
}

func TestPublicItemHidesStorageAndPrivateMarks(t *testing.T) {
	body := marshal(t, dto.ItemPublic(foundItem()))

	assertNoPrivateData(t, "карточка находки", body)
	for _, wanted := range []string{`"item_id":42`, `"category":"телефон"`, `"status":"available"`} {
		if !strings.Contains(body, wanted) {
			t.Errorf("карточка находки: нет %s: %s", wanted, body)
		}
	}
}

// Пользователь видит находку и во вложенном объекте собственного обращения: именно этот
// путь раскрытия нашёл разбор D-02, поэтому он проверяется отдельно.
func TestClaimResponseNestsOnlyPublicItem(t *testing.T) {
	claim := domain.Claim{
		ID:                11,
		ItemID:            42,
		UserID:            3,
		OwnershipMarks:    "царапина на углу",
		LossCircumstances: "оставил на столе",
		Status:            domain.ClaimApproved,
		CreatedAt:         time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC),
	}

	body := marshal(t, dto.ClaimWithItem(claim, foundItem()))

	assertNoPrivateData(t, "обращение", body)
	if !strings.Contains(body, `"claim_id":11`) || !strings.Contains(body, `"item_id":42`) {
		t.Errorf("обращение: нет идентификаторов обращения и находки: %s", body)
	}
	if !strings.Contains(body, `"status":"approved"`) {
		t.Errorf("обращение: состояние обращения не попало в ответ: %s", body)
	}
}

func TestCatalogForUserHidesPrivateDataOfEveryItem(t *testing.T) {
	items := []domain.Item{foundItem(), foundItem()}

	assertNoPrivateData(t, "каталог", marshal(t, dto.ItemsPublic(items)))

	if body := marshal(t, dto.ItemsPublic(nil)); body != "[]" {
		t.Errorf("пустой каталог = %s, want []", body)
	}
}

// Полный состав возвращается только сотруднику: если бы и он не содержал закрытых полей,
// предыдущие проверки проходили бы при любом преобразовании.
func TestFullItemKeepsPrivateDataForStaff(t *testing.T) {
	body := marshal(t, dto.ItemFull(foundItem()))

	for _, wanted := range []string{storageLocation, privateMarks, `"created_by":7`} {
		if !strings.Contains(body, wanted) {
			t.Errorf("полная карточка: нет %q: %s", wanted, body)
		}
	}
}
