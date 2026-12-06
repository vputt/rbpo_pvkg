//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/vputt/rbpo_pvkg/internal/domain"
	"github.com/vputt/rbpo_pvkg/internal/httpapi"
	"github.com/vputt/rbpo_pvkg/internal/service"
	"github.com/vputt/rbpo_pvkg/internal/storage/postgres"
)

func TestDecisionsAndIssuance(t *testing.T) {
	pool := prepareDatabase(t)
	staff := createTrainingStaff(t, pool)
	userA := createTrainingUser(t, pool)
	userB := createDecisionUser(t, pool, "decision-user-b")
	userC := createDecisionUser(t, pool, "decision-user-c")
	router := productRouter(pool)
	staffToken := loginToken(t, pool, "demo-staff")
	userToken := loginToken(t, pool, "demo-user")
	itemID := registerItem(t, router, staffToken, itemRequestBody)
	claimA := createClaim(t, router, userToken, itemID, "метка A", "утрата A")
	claimB := createClaim(t, router, loginToken(t, pool, userB.Login), itemID, "метка B", "утрата B")
	claimC := createClaim(t, router, loginToken(t, pool, userC.Login), itemID, "метка C", "утрата C")

	t.Run("user cannot approve", func(t *testing.T) {
		before := readDecisionState(t, pool, itemID)
		response := decisionPost(router, userToken, fmt.Sprintf("/api/claims/%d/approve", claimA))
		if response.Code != http.StatusForbidden {
			t.Fatalf("status=%d want 403", response.Code)
		}
		assertDecisionState(t, before, readDecisionState(t, pool, itemID))
	})

	t.Run("pending cannot be issued", func(t *testing.T) {
		before := readDecisionState(t, pool, itemID)
		response := decisionPost(router, staffToken, fmt.Sprintf("/api/claims/%d/issue", claimA))
		if response.Code != http.StatusConflict {
			t.Fatalf("status=%d want 409", response.Code)
		}
		assertDecisionState(t, before, readDecisionState(t, pool, itemID))
	})

	response := decisionPost(router, staffToken, fmt.Sprintf("/api/claims/%d/approve", claimA))
	if response.Code != http.StatusOK {
		t.Fatalf("approve status=%d: %s", response.Code, response.Body.String())
	}
	approved := readDecisionState(t, pool, itemID)
	if approved.ItemStatus != domain.StatusReserved || approved.Claims[claimA] != domain.ClaimApproved {
		t.Fatalf("approved state=%+v", approved)
	}
	if approved.DecidedBy[claimA] != staff.ID {
		t.Fatalf("decided_by=%d want %d", approved.DecidedBy[claimA], staff.ID)
	}

	t.Run("owner reads approved claim without private fields", func(t *testing.T) {
		path := fmt.Sprintf("/api/claims/%d", claimA)
		own := claimGet(router, userToken, path)
		if own.Code != http.StatusOK || !strings.Contains(own.Body.String(), `"status":"approved"`) {
			t.Fatalf("status=%d: %s", own.Code, own.Body.String())
		}
		assertNoPrivateData(t, own.Body.String())
		full := claimGet(router, staffToken, path)
		if !strings.Contains(full.Body.String(), "гравировка ВМ-114") {
			t.Fatalf("staff sees no private marks, so the check above proves nothing: %s", full.Body.String())
		}
		t.Logf("owner: %s", own.Body.String())
		t.Logf("staff: %s", full.Body.String())
	})

	for name, path := range map[string]string{
		"repeat approval": fmt.Sprintf("/api/claims/%d/approve", claimA),
		"second approval": fmt.Sprintf("/api/claims/%d/approve", claimB),
		"reject approved": fmt.Sprintf("/api/claims/%d/reject", claimA),
	} {
		t.Run(name, func(t *testing.T) {
			before := readDecisionState(t, pool, itemID)
			r := decisionPost(router, staffToken, path)
			if r.Code != http.StatusConflict {
				t.Fatalf("status=%d want 409", r.Code)
			}
			assertDecisionState(t, before, readDecisionState(t, pool, itemID))
		})
	}
	if state := readDecisionState(t, pool, itemID); state.Claims[claimB] != domain.ClaimPending {
		t.Fatalf("second claim=%s want pending", state.Claims[claimB])
	}

	response = decisionPost(router, staffToken, fmt.Sprintf("/api/claims/%d/reject", claimB))
	if response.Code != http.StatusOK {
		t.Fatalf("reject status=%d: %s", response.Code, response.Body.String())
	}
	if state := readDecisionState(t, pool, itemID); state.Claims[claimB] != domain.ClaimRejected || state.ItemStatus != domain.StatusReserved {
		t.Fatalf("reject changed wrong rows: %+v", state)
	}

	t.Run("rejected cannot be issued", func(t *testing.T) {
		before := readDecisionState(t, pool, itemID)
		r := decisionPost(router, staffToken, fmt.Sprintf("/api/claims/%d/issue", claimB))
		if r.Code != http.StatusConflict {
			t.Fatalf("status=%d want 409", r.Code)
		}
		assertDecisionState(t, before, readDecisionState(t, pool, itemID))
	})

	response = decisionPost(router, staffToken, fmt.Sprintf("/api/claims/%d/issue", claimA))
	if response.Code != http.StatusOK {
		t.Fatalf("issue status=%d: %s", response.Code, response.Body.String())
	}
	issued := readDecisionState(t, pool, itemID)
	if issued.ItemStatus != domain.StatusIssued || issued.Claims[claimA] != domain.ClaimCompleted || issued.Claims[claimB] != domain.ClaimRejected || issued.Claims[claimC] != domain.ClaimRejected || issued.Issuances != 1 {
		t.Fatalf("issued state=%+v", issued)
	}

	t.Run("repeat issuance", func(t *testing.T) {
		before := readDecisionState(t, pool, itemID)
		r := decisionPost(router, staffToken, fmt.Sprintf("/api/claims/%d/issue", claimA))
		if r.Code != http.StatusConflict {
			t.Fatalf("status=%d want 409", r.Code)
		}
		assertDecisionState(t, before, readDecisionState(t, pool, itemID))
	})
	_ = userA
}

func TestConcurrentApprovalOnlyOneSucceeds(t *testing.T) {
	pool := prepareDatabase(t)
	ctx := context.Background()
	createTrainingStaff(t, pool)
	createTrainingUser(t, pool)
	other := createDecisionUser(t, pool, "concurrent-user")
	staffToken := loginToken(t, pool, "demo-staff")
	userAToken := loginToken(t, pool, "demo-user")
	userBToken := loginToken(t, pool, other.Login)
	dsn := os.Getenv(testDSNEnvironment)
	poolA, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer poolA.Close()
	poolB, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer poolB.Close()
	routerA := productRouter(poolA)
	routerB := productRouter(poolB)
	setupRouter := productRouter(pool)
	for iteration := 0; iteration < 20; iteration++ {
		itemID := registerItem(t, setupRouter, staffToken, itemRequestBody)
		claimA := createClaim(t, setupRouter, userAToken, itemID, fmt.Sprintf("A-%d", iteration), "утрата A")
		claimB := createClaim(t, setupRouter, userBToken, itemID, fmt.Sprintf("B-%d", iteration), "утрата B")
		start := make(chan struct{})
		codes := make(chan int, 2)
		var ready sync.WaitGroup
		ready.Add(2)
		run := func(router http.Handler, claimID int64) {
			ready.Done()
			<-start
			codes <- decisionPost(router, staffToken, fmt.Sprintf("/api/claims/%d/approve", claimID)).Code
		}
		go run(routerA, claimA)
		go run(routerB, claimB)
		ready.Wait()
		close(start)
		first, second := <-codes, <-codes
		if !((first == http.StatusOK && second == http.StatusConflict) || (second == http.StatusOK && first == http.StatusConflict)) {
			t.Fatalf("iteration %d statuses=%d,%d", iteration, first, second)
		}
		state := readDecisionState(t, pool, itemID)
		approved, pending := 0, 0
		for _, status := range state.Claims {
			if status == domain.ClaimApproved {
				approved++
			}
			if status == domain.ClaimPending {
				pending++
			}
		}
		if approved != 1 || pending != 1 || state.ItemStatus != domain.StatusReserved {
			t.Fatalf("iteration %d state=%+v", iteration, state)
		}
	}
}

func TestIssuanceRollbackAfterInsertedRow(t *testing.T) {
	pool := prepareDatabase(t)
	ctx := context.Background()
	createTrainingStaff(t, pool)
	createTrainingUser(t, pool)
	other := createDecisionUser(t, pool, "rollback-user")
	staffToken := loginToken(t, pool, "demo-staff")
	userAToken := loginToken(t, pool, "demo-user")
	userBToken := loginToken(t, pool, other.Login)
	baseRouter := productRouter(pool)
	itemID := registerItem(t, baseRouter, staffToken, itemRequestBody)
	claimA := createClaim(t, baseRouter, userAToken, itemID, "A", "утрата A")
	createClaim(t, baseRouter, userBToken, itemID, "B", "утрата B")
	if code := decisionPost(baseRouter, staffToken, fmt.Sprintf("/api/claims/%d/approve", claimA)).Code; code != http.StatusOK {
		t.Fatalf("approve status=%d", code)
	}

	decisions := service.NewDecisions(postgres.NewTransactionRunner(pool))
	service.SetIssuanceFailureForTest(decisions, func() error { return errors.New("sensitive forced failure after issuance insert") })
	router := httpapi.NewRouter(httpapi.Dependencies{Claims: httpapi.NewClaimHandlers(service.NewClaims(postgres.NewClaimStore(pool)), decisions), Identify: service.NewSessions(postgres.NewSessionStore(pool))})
	observer, err := pgxpool.New(ctx, os.Getenv(testDSNEnvironment))
	if err != nil {
		t.Fatal(err)
	}
	defer observer.Close()
	before := readDecisionState(t, observer, itemID)
	response := decisionPost(router, staffToken, fmt.Sprintf("/api/claims/%d/issue", claimA))
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d want 500", response.Code)
	}
	if strings.Contains(response.Body.String(), "sensitive") || strings.Contains(response.Body.String(), "issuance") {
		t.Fatalf("internal detail leaked: %s", response.Body.String())
	}
	after := readDecisionState(t, observer, itemID)
	assertDecisionState(t, before, after)
	service.SetIssuanceFailureForTest(decisions, nil)
	if response := decisionPost(router, staffToken, fmt.Sprintf("/api/claims/%d/issue", claimA)); response.Code != http.StatusOK {
		t.Fatalf("issue after hook removal=%d: %s", response.Code, response.Body.String())
	}
	if final := readDecisionState(t, observer, itemID); final.ItemStatus != domain.StatusIssued || final.Issuances != 1 {
		t.Fatalf("final=%+v", final)
	}
}

type decisionState struct {
	ItemStatus string
	Claims     map[int64]string
	DecidedBy  map[int64]int64
	Issuances  int
}

func readDecisionState(t *testing.T, pool *pgxpool.Pool, itemID int64) decisionState {
	t.Helper()
	ctx := context.Background()
	state := decisionState{Claims: map[int64]string{}, DecidedBy: map[int64]int64{}}
	if err := pool.QueryRow(ctx, `SELECT status FROM items WHERE id=$1`, itemID).Scan(&state.ItemStatus); err != nil {
		t.Fatal(err)
	}
	rows, err := pool.Query(ctx, `SELECT id,status,COALESCE(decided_by,0) FROM claims WHERE item_id=$1 ORDER BY id`, itemID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, decided int64
		var status string
		if err := rows.Scan(&id, &status, &decided); err != nil {
			t.Fatal(err)
		}
		state.Claims[id] = status
		state.DecidedBy[id] = decided
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM issuances WHERE item_id=$1`, itemID).Scan(&state.Issuances); err != nil {
		t.Fatal(err)
	}
	return state
}
func assertDecisionState(t *testing.T, want, got decisionState) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("state changed\nwant=%+v\ngot=%+v", want, got)
	}
}
func decisionPost(router http.Handler, token, path string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, path, nil)
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}
func createDecisionUser(t *testing.T, pool *pgxpool.Pool, login string) domain.User {
	t.Helper()
	user, err := service.NewUsers(postgres.NewUserStore(pool)).Create(context.Background(), login, trainingPassword, domain.RoleUser)
	if err != nil {
		t.Fatal(err)
	}
	return user
}
