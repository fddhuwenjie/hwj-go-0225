package dispatch

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

type HTTPHandler struct {
	service *Service
}

func NewHTTPHandler(service *Service) http.Handler {
	return &HTTPHandler{service: service}
}

func (h *HTTPHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	path := strings.Trim(r.URL.Path, "/")
	switch {
	case r.Method == http.MethodPost && path == "engineers":
		h.registerEngineer(w, r)
	case r.Method == http.MethodGet && strings.HasPrefix(path, "engineers/"):
		h.getEngineer(w, strings.TrimPrefix(path, "engineers/"))
	case r.Method == http.MethodPost && path == "tickets":
		h.createTicket(w, r)
	case r.Method == http.MethodGet && path == "tickets":
		h.listTickets(w, r)
	case r.Method == http.MethodPost && path == "dispatch":
		h.dispatchNext(w, r)
	case strings.HasPrefix(path, "tickets/"):
		h.ticketRoute(w, r, strings.TrimPrefix(path, "tickets/"))
	case r.Method == http.MethodGet && path == "healthz":
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"code": "route_not_found", "message": "接口不存在"})
	}
}

func (h *HTTPHandler) dispatchNext(w http.ResponseWriter, r *http.Request) {
	var input struct{}
	if err := decodeJSON(w, r, &input); err != nil {
		return
	}
	ticket, err := h.service.DispatchNext()
	h.writeResult(w, http.StatusOK, ticket, err)
}

func (h *HTTPHandler) registerEngineer(w http.ResponseWriter, r *http.Request) {
	var input Engineer
	if err := decodeJSON(w, r, &input); err != nil {
		return
	}
	engineer, err := h.service.RegisterEngineer(input)
	h.writeResult(w, http.StatusCreated, engineer, err)
}

func (h *HTTPHandler) getEngineer(w http.ResponseWriter, engineerID string) {
	engineer, err := h.service.GetEngineer(engineerID)
	h.writeResult(w, http.StatusOK, engineer, err)
}

func (h *HTTPHandler) createTicket(w http.ResponseWriter, r *http.Request) {
	var input Ticket
	if err := decodeJSON(w, r, &input); err != nil {
		return
	}
	ticket, err := h.service.CreateTicket(input)
	h.writeResult(w, http.StatusCreated, ticket, err)
}

func (h *HTTPHandler) listTickets(w http.ResponseWriter, r *http.Request) {
	limit, err := parseIntQuery(r, "limit", 50)
	if err != nil {
		writeServiceError(w, invalid("limit 必须是整数"))
		return
	}
	offset, err := parseIntQuery(r, "offset", 0)
	if err != nil {
		writeServiceError(w, invalid("offset 必须是整数"))
		return
	}
	tickets, err := h.service.ListTickets(TicketQuery{Status: TicketStatus(r.URL.Query().Get("status")), Limit: limit, Offset: offset})
	h.writeResult(w, http.StatusOK, map[string]any{"items": tickets, "limit": limit, "offset": offset}, err)
}

func (h *HTTPHandler) ticketRoute(w http.ResponseWriter, r *http.Request, suffix string) {
	parts := strings.Split(suffix, "/")
	if len(parts) == 1 && r.Method == http.MethodGet {
		ticket, err := h.service.GetTicket(parts[0])
		h.writeResult(w, http.StatusOK, ticket, err)
		return
	}
	if len(parts) != 2 || r.Method != http.MethodPost {
		writeJSON(w, http.StatusNotFound, map[string]string{"code": "route_not_found", "message": "接口不存在"})
		return
	}
	var input struct {
		EngineerID     string `json:"engineer_id"`
		FromEngineerID string `json:"from_engineer_id"`
		ToEngineerID   string `json:"to_engineer_id"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		return
	}
	var ticket Ticket
	var err error
	switch parts[1] {
	case "claim":
		ticket, err = h.service.Claim(parts[0], input.EngineerID)
	case "accept":
		ticket, err = h.service.Accept(parts[0], input.EngineerID)
	case "transfer":
		ticket, err = h.service.Transfer(parts[0], input.FromEngineerID, input.ToEngineerID)
	case "pause":
		ticket, err = h.service.Pause(parts[0], input.EngineerID)
	case "resume":
		ticket, err = h.service.Resume(parts[0], input.EngineerID)
	case "complete":
		ticket, err = h.service.Complete(parts[0], input.EngineerID)
	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"code": "route_not_found", "message": "接口不存在"})
		return
	}
	h.writeResult(w, http.StatusOK, ticket, err)
}

func (h *HTTPHandler) writeResult(w http.ResponseWriter, successStatus int, value any, err error) {
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, successStatus, value)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"code": "invalid_json", "message": fmt.Sprintf("请求体不是合法 JSON：%v", err)})
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"code": "invalid_json", "message": "请求体只能包含一个 JSON 对象"})
		return errors.New("trailing JSON content")
	}
	return nil
}

func parseIntQuery(r *http.Request, name string, fallback int) (int, error) {
	value := r.URL.Query().Get(name)
	if value == "" {
		return fallback, nil
	}
	return strconv.Atoi(value)
}

func writeServiceError(w http.ResponseWriter, err error) {
	code, message := DescribeError(err)
	status := http.StatusConflict
	if code == "invalid_argument" {
		status = http.StatusBadRequest
	} else if strings.HasSuffix(code, "_not_found") {
		status = http.StatusNotFound
	} else if code == "internal_error" {
		status = http.StatusInternalServerError
	}
	writeJSON(w, status, map[string]string{"code": code, "message": message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
