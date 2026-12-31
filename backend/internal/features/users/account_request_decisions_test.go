package users

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// Approval gives roles the way any other grant does, so the applications hear
// of the new access.
func TestApprovalGrantsRaiseAccessEvents(t *testing.T) {
	f := newAccountRequestFixture()
	hook := &recordingAccountEvents{}
	f.service.SetAccountEventHook(hook)
	request := submitted(t, f)
	result, err := f.service.ApproveAccountRequest(context.Background(), request.ID, approval(), uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	var access []string
	for _, event := range hook.events {
		if strings.HasPrefix(event, AccountEventAccessChanged+" "+result.UserID+" ") {
			access = append(access, event)
		}
	}
	if len(access) != 2 || !strings.Contains(access[0], " clims +clims_access,clims_lab") || !strings.Contains(access[1], " poesgo +") {
		t.Fatalf("access events %v", hook.events)
	}
}

// While one reviewer holds a request, nobody else can approve or reject it,
// and nothing is created.
func TestALockedRequestCannotBeDecided(t *testing.T) {
	ctx := context.Background()
	f := newAccountRequestFixture()
	request := submitted(t, f)
	unlock, err := f.store.Lock(ctx, request.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.ApproveAccountRequest(ctx, request.ID, approval(), uuid.New()); !errors.Is(err, ErrAccountRequestBusy) {
		t.Fatalf("approve while held: %v", err)
	}
	if _, err := f.service.RejectAccountRequest(ctx, request.ID, "", true, uuid.New()); !errors.Is(err, ErrAccountRequestBusy) {
		t.Fatalf("reject while held: %v", err)
	}
	if len(f.repo.writes) != 0 || f.store.requests[0].Status != AccountRequestPending {
		t.Fatal("a held request was changed")
	}
	unlock()
	if _, err := f.service.ApproveAccountRequest(ctx, request.ID, approval(), uuid.New()); err != nil {
		t.Fatalf("approve after release: %v", err)
	}
	// The approval released the request again.
	if again, err := f.store.Lock(ctx, request.ID); err != nil {
		t.Fatalf("lock after approval: %v", err)
	} else {
		again()
	}
}
