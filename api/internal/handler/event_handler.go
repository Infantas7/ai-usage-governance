package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type EventRequest struct {
	EventID     string  `json:"event_id"`
	DeveloperID string  `json:"developer_id"`
	Tool        string  `json:"tool"`
	Quantity    float64 `json:"quantity"`
	CostUSD     float64 `json:"cost_usd"`
	Timestamp   string  `json:"timestamp"`
}

type ToolSummary struct {
	Quantity float64 `json:"quantity"`
	CostUSD  float64 `json:"cost_usd"`
	Events   int     `json:"events"`
}

type SummaryResponse struct {
	DeveloperID  string                 `json:"developer_id"`
	Month        string                 `json:"month"`
	TotalCostUSD float64                `json:"total_cost_usd"`
	TotalEvents  int                    `json:"total_events"`
	ByTool       map[string]ToolSummary `json:"by_tool"`
	LastActivity string                 `json:"last_activity"`
}

type EventItem struct {
	EventID   string  `json:"event_id"`
	Tool      string  `json:"tool"`
	Quantity  float64 `json:"quantity"`
	CostUSD   float64 `json:"cost_usd"`
	Timestamp string  `json:"timestamp"`
}

type EventsResponse struct {
	Items []EventItem `json:"items"`
}

var (
	ErrNotFound   = errors.New("not found")
	ErrBadRequest = errors.New("bad request")
	ErrConflict   = errors.New("conflict")
)


type UsageService interface {
	CreateEvent(ctx context.Context, req EventRequest) ([]ValidationError, error)
	ListEvents(ctx context.Context, developerID string, limit int, month string) (EventsResponse, error)
	GetSummary(ctx context.Context, developerID string, month string) (SummaryResponse, error)
	Health(ctx context.Context) error
}

type EventHandler struct {
	service UsageService
	logger  *slog.Logger
}

func NewEventHandler(service UsageService, logger *slog.Logger) *EventHandler {
	return &EventHandler{service: service, logger: logger}
}

func (h *EventHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /health", h.Health)
	mux.HandleFunc("POST /events", h.CreateEvent)
	mux.HandleFunc("GET /developers/{developer_id}/events", h.ListEvents)
	mux.HandleFunc("GET /developers/{developer_id}/summary", h.GetSummary)
}

func (h *EventHandler) Health(w http.ResponseWriter, r *http.Request) {
	if err := h.service.Health(r.Context()); err != nil {
		h.logger.Error("healthcheck failed", "error", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unhealthy"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}


func (h *EventHandler) CreateEvent(w http.ResponseWriter, r *http.Request) {
	var req EventRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"errors": []ValidationError{{Field: "body", Message: "JSON inválido"}},
		})
		return
	}

	validationErrs, err := h.service.CreateEvent(r.Context(), req)
	if len(validationErrs) > 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"errors": validationErrs})
		return
	}
	if err != nil {
		if errors.Is(err, ErrConflict) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "evento duplicado"})
			return
		}
		h.logger.Error("failed to create event", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "falha ao gravar evento"})
		return
	}

	writeJSON(w, http.StatusCreated, map[string]string{"status": "created"})
}


func (h *EventHandler) ListEvents(w http.ResponseWriter, r *http.Request) {
	developerID := strings.TrimSpace(r.PathValue("developer_id"))
	if developerID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "developer_id obrigatório"})
		return
	}

	month := strings.TrimSpace(r.URL.Query().Get("month"))
	if month != "" {
		if _, err := time.Parse("2006-01", month); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "parâmetro month inválido (use YYYY-MM)"})
			return
		}
	}

	limit := 20
	if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed <= 0 || parsed > 100 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "limit deve ser um inteiro entre 1 e 100"})
			return
		}
		limit = parsed
	}

	resp, err := h.service.ListEvents(r.Context(), developerID, limit, month)
	if err != nil {
		if errors.Is(err, ErrBadRequest) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if errors.Is(err, ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "nenhum evento encontrado"})
			return
		}
		h.logger.Error("failed to list events", "developer_id", developerID, "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "falha ao consultar eventos"})
		return
	}

	writeJSON(w, http.StatusOK, resp)
}

func (h *EventHandler) GetSummary(w http.ResponseWriter, r *http.Request) {
	developerID := strings.TrimSpace(r.PathValue("developer_id"))
	if developerID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "developer_id obrigatório"})
		return
	}

	month := strings.TrimSpace(r.URL.Query().Get("month"))
	if month == "" {
		month = time.Now().UTC().Format("2006-01")
	} else if _, err := time.Parse("2006-01", month); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "parâmetro month inválido (use YYYY-MM)"})
		return
	}

	resp, err := h.service.GetSummary(r.Context(), developerID, month)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "sem dados para o mês informado"})
			return
		}
		h.logger.Error("failed to get summary", "developer_id", developerID, "month", month, "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "falha ao calcular resumo"})
		return
	}

	writeJSON(w, http.StatusOK, resp)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
