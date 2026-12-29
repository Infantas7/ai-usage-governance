package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"io"
	"log/slog"
)

type usageServiceStub struct {
	createErr error
}

func (s *usageServiceStub) CreateEvent(_ context.Context, _ EventRequest) ([]ValidationError, error) {
	return nil, s.createErr
}

func (s *usageServiceStub) ListEvents(_ context.Context, _ string, _ int, _ string) (EventsResponse, error) {
	return EventsResponse{}, nil
}

func (s *usageServiceStub) GetSummary(_ context.Context, _ string, _ string) (SummaryResponse, error) {
	return SummaryResponse{}, nil
}

func (s *usageServiceStub) Health(_ context.Context) error {
	return nil
}

func TestCreateEvent_Returns409OnConflict(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := NewEventHandler(&usageServiceStub{createErr: ErrConflict}, logger)

	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	body := []byte(`{
		"event_id":"22222222-2222-4222-8222-222222222222",
		"developer_id":"dev-123",
		"tool":"bedrock",
		"quantity":500,
		"cost_usd":0.25,
		"timestamp":"2026-12-29T16:59:00Z"
	}`)

	req := httptest.NewRequest(http.MethodPost, "/events", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict, got %d (body=%s)", rec.Code, rec.Body.String())
	}

	var resp map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if resp["error"] != "evento duplicado" {
		t.Fatalf("expected error='evento duplicado', got %q", resp["error"])
	}
}
