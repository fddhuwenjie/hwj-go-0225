package dispatch

import "time"

type TicketStatus string

const (
	StatusQueued    TicketStatus = "queued"
	StatusAssigned  TicketStatus = "assigned"
	StatusAccepted  TicketStatus = "accepted"
	StatusPaused    TicketStatus = "paused"
	StatusCompleted TicketStatus = "completed"
)

type Shift struct {
	StartMinute int `json:"start_minute"`
	EndMinute   int `json:"end_minute"`
}

type Engineer struct {
	ID               string    `json:"id"`
	Name             string    `json:"name"`
	Skills           []string  `json:"skills"`
	Regions          []string  `json:"regions"`
	Shift            Shift     `json:"shift"`
	ActiveTicketID   string    `json:"active_ticket_id,omitempty"`
	CompletedTickets int       `json:"completed_tickets"`
	RegisteredAt     time.Time `json:"registered_at"`
}

type Ticket struct {
	ID                 string        `json:"id"`
	Title              string        `json:"title"`
	Region             string        `json:"region"`
	RequiredSkill      string        `json:"required_skill"`
	Priority           int           `json:"priority"`
	Status             TicketStatus  `json:"status"`
	AssignedEngineerID string        `json:"assigned_engineer_id,omitempty"`
	CreatedAt          time.Time     `json:"created_at"`
	AssignedAt         *time.Time    `json:"assigned_at,omitempty"`
	AcceptedAt         *time.Time    `json:"accepted_at,omitempty"`
	PausedAt           *time.Time    `json:"paused_at,omitempty"`
	CompletedAt        *time.Time    `json:"completed_at,omitempty"`
	AccumulatedPause   time.Duration `json:"-"`
	ResponseSeconds    int64         `json:"response_seconds"`
	ProcessingSeconds  int64         `json:"processing_seconds"`
}

type TicketQuery struct {
	Status TicketStatus
	Limit  int
	Offset int
}

type ServiceError struct {
	Code    string
	Message string
}

func (e *ServiceError) Error() string { return e.Message }
