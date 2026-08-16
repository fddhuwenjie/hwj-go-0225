package dispatch

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHTTPRejectsUnknownAndTrailingJSON(t *testing.T) {
	service := NewService(&fakeClock{now: time.Date(2032, 4, 5, 9, 0, 0, 0, time.UTC)})
	handler := NewHTTPHandler(service)
	for _, body := range []string{
		`{"id":"eng-1","name":"李工","skills":["network"],"regions":["east"],"shift":{"start_minute":0,"end_minute":0},"extra":true}`,
		`{"id":"eng-1","name":"李工","skills":["network"],"regions":["east"],"shift":{"start_minute":0,"end_minute":0}} {}`,
	} {
		request := httptest.NewRequest(http.MethodPost, "/engineers", strings.NewReader(body))
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
		}
	}
}

func TestHTTPWorkflow(t *testing.T) {
	service := NewService(&fakeClock{now: time.Date(2032, 4, 5, 9, 0, 0, 0, time.UTC)})
	handler := NewHTTPHandler(service)
	requests := []struct {
		path string
		body string
		want int
	}{
		{"/engineers", `{"id":"eng-1","name":"李工","skills":["network"],"regions":["east"],"shift":{"start_minute":0,"end_minute":0}}`, http.StatusCreated},
		{"/tickets", `{"id":"ticket-1","title":"链路异常","region":"east","required_skill":"network","priority":5}`, http.StatusCreated},
		{"/dispatch", `{}`, http.StatusOK},
		{"/tickets/ticket-1/accept", `{"engineer_id":"eng-1"}`, http.StatusOK},
		{"/tickets/ticket-1/complete", `{"engineer_id":"eng-1"}`, http.StatusOK},
	}
	for _, item := range requests {
		request := httptest.NewRequest(http.MethodPost, item.path, strings.NewReader(item.body))
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != item.want {
			t.Fatalf("%s status = %d, body = %s", item.path, response.Code, response.Body.String())
		}
	}
}

func TestHTTPDispatchUsesStrictJSON(t *testing.T) {
	service := NewService(&fakeClock{now: time.Date(2032, 4, 5, 9, 0, 0, 0, time.UTC)})
	handler := NewHTTPHandler(service)
	request := httptest.NewRequest(http.MethodPost, "/dispatch", strings.NewReader(`{"unexpected":true}`))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
}
