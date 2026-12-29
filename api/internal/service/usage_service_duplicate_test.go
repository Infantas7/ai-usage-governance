
package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/seu-usuario/ai-usage-governance/api/internal/handler"
)

type duplicateRepoStub struct {
	putErr error
}

func (s *duplicateRepoStub) PutEvent(_ context.Context, _ EventRecord) error {
	return s.putErr
}

func (s *duplicateRepoStub) ListEventsByDeveloper(_ context.Context, _ string, _ int) ([]EventRecord, error) {
	return nil, nil
}

func (s *duplicateRepoStub) ListEventsByDeveloperAndMonth(_ context.Context, _ string, _ string) ([]EventRecord, error) {
	return nil, nil
}

func (s *duplicateRepoStub) Ping(_ context.Context) error {
	return nil
}

func TestCreateEvent_MapsDuplicateEventToHandlerErrConflict(t *testing.T) {
	repo := &duplicateRepoStub{putErr: ErrDuplicateEvent}
	fixedNow := time.Date(2026, 12, 29, 17, 0, 0, 0, time.UTC)
	svc := NewUsageService(repo, func() time.Time { return fixedNow })

	req := handler.EventRequest{
		EventID:     "22222222-2222-4222-8222-222222222222",
		DeveloperID: "dev-123",
		Tool:        "bedrock",
		Quantity:    500,
		CostUSD:     0.25,
		Timestamp:   "2026-12-29T16:59:00Z",
	}

	validationErrs, err := svc.CreateEvent(context.Background(), req)
	if len(validationErrs) != 0 {
		t.Fatalf("expected no validation errors, got %+v", validationErrs)
	}
	if !errors.Is(err, handler.ErrConflict) {
		t.Fatalf("expected handler.ErrConflict, got %v", err)
	}
}
