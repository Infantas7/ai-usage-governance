package service

import (
	"context"
	"testing"
	"time"

	"github.com/seu-usuario/ai-usage-governance/api/internal/handler"
)

type fakeRepo struct {
	records []EventRecord
	pingErr error
}

func (f *fakeRepo) PutEvent(_ context.Context, record EventRecord) error {
	f.records = append(f.records, record)
	return nil
}

func (f *fakeRepo) ListEventsByDeveloper(_ context.Context, developerID string, limit int) ([]EventRecord, error) {
	var out []EventRecord
	for _, r := range f.records {
		if r.DeveloperID == developerID {
			out = append(out, r)
		}
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (f *fakeRepo) ListEventsByDeveloperAndMonth(_ context.Context, developerID string, month string) ([]EventRecord, error) {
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
