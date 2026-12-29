package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/seu-usuario/ai-usage-governance/api/internal/handler"
)

type fakeRepo struct {
	records  []EventRecord
	pingErr  error
	putErr   error
	listErr  error
	monthErr error
}

func (f *fakeRepo) PutEvent(_ context.Context, record EventRecord) error {
	if f.putErr != nil {
		return f.putErr
	}
	f.records = append(f.records, record)
	return nil
}

func (f *fakeRepo) ListEventsByDeveloper(_ context.Context, developerID string, limit int) ([]EventRecord, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	var out []EventRecord
	for _, r := range f.records {
		if r.DeveloperID == developerID {
			out = append(out, r)
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (f *fakeRepo) ListEventsByDeveloperAndMonth(_ context.Context, developerID string, month string) ([]EventRecord, error) {
	if f.monthErr != nil {
		return nil, f.monthErr
	}
	var out []EventRecord
	for _, r := range f.records {
		if r.DeveloperID == developerID && r.Timestamp.UTC().Format("2006-01") == month {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeRepo) Ping(_ context.Context) error {
	return f.pingErr
}

func TestCreateEvent_AccumulatesValidationErrors(t *testing.T) {
	repo := &fakeRepo{}
	fixedNow := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	svc := NewUsageService(repo, func() time.Time { return fixedNow })

	errs, err := svc.CreateEvent(context.Background(), handler.EventRequest{
		EventID:     "invalid-uuid",
		DeveloperID: "",
		Tool:        "cursor",
		Quantity:    0,
		CostUSD:     -1,
		Timestamp:   "2030-01-01T00:00:00Z",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(errs) != 6 {
		t.Fatalf("expected 6 validation errors, got %d: %+v", len(errs), errs)
	}
}

func TestCreateEvent_PropagatesRepositoryError(t *testing.T) {
	repo := &fakeRepo{putErr: errors.New("dynamodb unavailable")}
	fixedNow := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	svc := NewUsageService(repo, func() time.Time { return fixedNow })

	errs, err := svc.CreateEvent(context.Background(), handler.EventRequest{
		EventID:     "8bcdd97c-6fc0-4659-a0db-16bf54e8879d",
		DeveloperID: "dev-123",
		Tool:        "bedrock",
		Quantity:    100,
		CostUSD:     1.5,
		Timestamp:   "2026-12-20T09:00:00Z",
	})
	if len(errs) != 0 {
		t.Fatalf("expected no validation errors, got %+v", errs)
	}
	if err == nil {
		t.Fatal("expected repository error, got nil")
	}
}

func TestListEvents_SortsDescendingByTimestampAndEventIDWithLimit(t *testing.T) {
	sameTS := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	repo := &fakeRepo{
		records: []EventRecord{
			{EventID: "evt-a", DeveloperID: "dev-123", Tool: "copilot", Timestamp: sameTS},
			{EventID: "evt-older", DeveloperID: "dev-123", Tool: "devin", Timestamp: time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)},
			{EventID: "evt-z", DeveloperID: "dev-123", Tool: "bedrock", Timestamp: sameTS},
			{EventID: "evt-newest", DeveloperID: "dev-123", Tool: "devin", Timestamp: time.Date(2026, 12, 20, 14, 0, 0, 0, time.UTC)},
			{EventID: "evt-other-dev", DeveloperID: "dev-456", Tool: "devin", Timestamp: time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)},
		},
	}
	svc := NewUsageService(repo, nil)

	resp, err := svc.ListEvents(context.Background(), "dev-123", 3, "2026-12")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Items) != 3 {
		t.Fatalf("expected 3 items, got %d", len(resp.Items))
	}

	wantOrder := []string{"evt-newest", "evt-z", "evt-a"}
	for i, wantID := range wantOrder {
		if resp.Items[i].EventID != wantID {
			t.Fatalf("index %d: expected %s, got %s", i, wantID, resp.Items[i].EventID)
		}
	}
}

func TestListEvents_FiltersByMonth(t *testing.T) {
	repo := &fakeRepo{
		records: []EventRecord{
			{EventID: "evt-nov", DeveloperID: "dev-123", Tool: "copilot", Timestamp: time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)},
			{EventID: "evt-dec-1", DeveloperID: "dev-123", Tool: "devin", Timestamp: time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)},
			{EventID: "evt-dec-2", DeveloperID: "dev-123", Tool: "bedrock", Timestamp: time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)},
		},
	}
	svc := NewUsageService(repo, nil)

	resp, err := svc.ListEvents(context.Background(), "dev-123", 10, "2026-12")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Items) != 2 {
		t.Fatalf("expected 2 items for 2026-12, got %d", len(resp.Items))
	}
	if resp.Items[0].EventID != "evt-dec-2" || resp.Items[1].EventID != "evt-dec-1" {
		t.Fatalf("unexpected order: %+v", resp.Items)
	}
}

func TestListEvents_ReturnsErrNotFoundWhenEmpty(t *testing.T) {
	repo := &fakeRepo{}
	svc := NewUsageService(repo, nil)

	_, err := svc.ListEvents(context.Background(), "dev-sem-dados", 10, "2026-12")
	if !errors.Is(err, handler.ErrNotFound) {
		t.Fatalf("expected handler.ErrNotFound, got %v", err)
	}
}

func TestGetSummary_AggregatesByToolAndLastActivity(t *testing.T) {
	repo := &fakeRepo{
		records: []EventRecord{
			{DeveloperID: "dev-123", Tool: "devin", Quantity: 10, CostUSD: 20.5, Timestamp: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)},
			{DeveloperID: "dev-123", Tool: "copilot", Quantity: 100, CostUSD: 4.25, Timestamp: time.Date(2026, 12, 15, 18, 30, 0, 0, time.UTC)},
			{DeveloperID: "dev-123", Tool: "devin", Quantity: 5, CostUSD: 10.25, Timestamp: time.Date(2026, 12, 12, 11, 0, 0, 0, time.UTC)},
		},
	}
	svc := NewUsageService(repo, nil)

	summary, err := svc.GetSummary(context.Background(), "dev-123", "2026-12")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if summary.TotalEvents != 3 {
		t.Fatalf("expected 3 events, got %d", summary.TotalEvents)
	}
	if summary.TotalCostUSD != 35 {
		t.Fatalf("expected total cost 35, got %v", summary.TotalCostUSD)
	}
	if summary.ByTool["devin"].Events != 2 || summary.ByTool["devin"].Quantity != 15 {
		t.Fatalf("unexpected devin summary: %+v", summary.ByTool["devin"])
	}
	if summary.LastActivity != "2026-12-15T18:30:00Z" {
		t.Fatalf("unexpected last_activity: %s", summary.LastActivity)
	}
}

func TestGetSummary_PropagatesRepositoryError(t *testing.T) {
	repo := &fakeRepo{monthErr: errors.New("query failed")}
	svc := NewUsageService(repo, nil)

	_, err := svc.GetSummary(context.Background(), "dev-123", "2026-12")
	if err == nil {
		t.Fatal("expected repository error, got nil")
	}
}
