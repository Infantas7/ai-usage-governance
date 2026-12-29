package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"sort"

	"github.com/google/uuid"
	"github.com/seu-usuario/ai-usage-governance/api/internal/handler"
)

var ErrDuplicateEvent = errors.New("duplicate event")

type EventRecord struct {
	EventID     string
	DeveloperID string
	SK          string
	Tool        string
	Quantity    float64
	CostUSD     float64
	Timestamp   time.Time
}

type EventRepository interface {
	PutEvent(ctx context.Context, record EventRecord) error
	ListEventsByDeveloper(ctx context.Context, developerID string, limit int) ([]EventRecord, error)
	ListEventsByDeveloperAndMonth(ctx context.Context, developerID string, month string) ([]EventRecord, error)
	Ping(ctx context.Context) error
}

type UsageService struct {
	repo EventRepository
	now  func() time.Time
}

func NewUsageService(repo EventRepository, now func() time.Time) *UsageService {
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return &UsageService{repo: repo, now: now}
}

func (s *UsageService) Health(ctx context.Context) error {
	return s.repo.Ping(ctx)
}

func (s *UsageService) CreateEvent(ctx context.Context, req handler.EventRequest) ([]handler.ValidationError, error) {
	var errs []handler.ValidationError

	eventID := strings.TrimSpace(req.EventID)
	if eventID == "" {
		errs = append(errs, handler.ValidationError{Field: "event_id", Message: "é obrigatório"})
	} else if _, err := uuid.Parse(eventID); err != nil {
		errs = append(errs, handler.ValidationError{Field: "event_id", Message: "deve ser um UUID válido"})
	}

	developerID := strings.TrimSpace(req.DeveloperID)
	if developerID == "" {
		errs = append(errs, handler.ValidationError{Field: "developer_id", Message: "não pode ser vazio"})
	}

	tool := strings.TrimSpace(strings.ToLower(req.Tool))
	switch tool {
	case "devin", "copilot", "bedrock":
	default:
		errs = append(errs, handler.ValidationError{Field: "tool", Message: "deve ser um de: devin, copilot, bedrock"})
	}

	if math.IsNaN(req.Quantity) || math.IsInf(req.Quantity, 0) || req.Quantity <= 0 {
		errs = append(errs, handler.ValidationError{Field: "quantity", Message: "deve ser maior que 0"})
	}

	if math.IsNaN(req.CostUSD) || math.IsInf(req.CostUSD, 0) || req.CostUSD < 0 {
		errs = append(errs, handler.ValidationError{Field: "cost_usd", Message: "deve ser maior ou igual a 0"})
	}

	var parsedTS time.Time
	tsRaw := strings.TrimSpace(req.Timestamp)
	if tsRaw == "" {
		errs = append(errs, handler.ValidationError{Field: "timestamp", Message: "é obrigatório no formato ISO-8601"})
	} else {
		t, err := time.Parse(time.RFC3339, tsRaw)
		if err != nil {
			errs = append(errs, handler.ValidationError{Field: "timestamp", Message: "deve estar no formato ISO-8601 (ex.: 2026-12-15T10:30:00Z)"})
		} else {
			parsedTS = t.UTC()
			if parsedTS.After(s.now().UTC()) {
				errs = append(errs, handler.ValidationError{Field: "timestamp", Message: "não pode estar no futuro"})
			}
		}
	}

	if len(errs) > 0 {
		return errs, nil
	}

	record := EventRecord{
		EventID:     eventID,
		DeveloperID: developerID,
		SK:          fmt.Sprintf("TS#%s#EVT#%s", parsedTS.Format(time.RFC3339Nano), eventID),
		Tool:        tool,
		Quantity:    req.Quantity,
		CostUSD:     req.CostUSD,
		Timestamp:   parsedTS,
	}

			if err := s.repo.PutEvent(ctx, record); err != nil {
		if errors.Is(err, ErrDuplicateEvent) {
			return nil, fmt.Errorf("%w: %v", handler.ErrConflict, err)
		}
		return nil, err
	}
	return nil, nil

}

func (s *UsageService) ListEvents(ctx context.Context, developerID string, limit int, month string) (handler.EventsResponse, error) {
	var (
		records []EventRecord
		err     error
	)

	if month != "" {
		records, err = s.repo.ListEventsByDeveloperAndMonth(ctx, developerID, month)
	} else {
		records, err = s.repo.ListEventsByDeveloper(ctx, developerID, limit)
	}
	if err != nil {
		return handler.EventsResponse{}, err
	}
	if len(records) == 0 {
		return handler.EventsResponse{}, handler.ErrNotFound
	}

	sort.Slice(records, func(i, j int) bool {
		if records[i].Timestamp.Equal(records[j].Timestamp) {
			return records[i].EventID > records[j].EventID
		}
		return records[i].Timestamp.After(records[j].Timestamp)
	})

	if month != "" && limit > 0 && len(records) > limit {
		records = records[:limit]
	}

	items := make([]handler.EventItem, 0, len(records))
	for _, r := range records {
		items = append(items, handler.EventItem{
			EventID:   r.EventID,
			Tool:      r.Tool,
			Quantity:  r.Quantity,
			CostUSD:   r.CostUSD,
			Timestamp: r.Timestamp.UTC().Format(time.RFC3339),
		})
	}

	return handler.EventsResponse{Items: items}, nil
}


func (s *UsageService) GetSummary(ctx context.Context, developerID string, month string) (handler.SummaryResponse, error) {
	records, err := s.repo.ListEventsByDeveloperAndMonth(ctx, developerID, month)
	if err != nil {
		return handler.SummaryResponse{}, err
	}
	if len(records) == 0 {
		return handler.SummaryResponse{}, handler.ErrNotFound
	}

	byTool := make(map[string]handler.ToolSummary)
	var totalCost float64
	var lastActivity time.Time

	for _, r := range records {
		totalCost += r.CostUSD
		entry := byTool[r.Tool]
		entry.Quantity += r.Quantity
		entry.CostUSD += r.CostUSD
		entry.Events++
		byTool[r.Tool] = entry

		if r.Timestamp.After(lastActivity) {
			lastActivity = r.Timestamp
		}
	}

	totalCost = math.Round(totalCost*100) / 100
	for k, v := range byTool {
		v.CostUSD = math.Round(v.CostUSD*100) / 100
		byTool[k] = v
	}

	return handler.SummaryResponse{
		DeveloperID:  developerID,
		Month:        month,
		TotalCostUSD: totalCost,
		TotalEvents:  len(records),
		ByTool:       byTool,
		LastActivity: lastActivity.UTC().Format(time.RFC3339),
	}, nil
}
