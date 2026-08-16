package dispatch

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

type Clock interface {
	Now() time.Time
}

type RealClock struct{}

func (RealClock) Now() time.Time { return time.Now().UTC() }

type Service struct {
	mu        sync.Mutex
	clock     Clock
	engineers map[string]*Engineer
	tickets   map[string]*Ticket
}

func NewService(clock Clock) *Service {
	if clock == nil {
		clock = RealClock{}
	}
	return &Service{
		clock:     clock,
		engineers: make(map[string]*Engineer),
		tickets:   make(map[string]*Ticket),
	}
}

func (s *Service) RegisterEngineer(engineer Engineer) (Engineer, error) {
	engineer.ID = strings.TrimSpace(engineer.ID)
	engineer.Name = strings.TrimSpace(engineer.Name)
	engineer.Skills = normalizeValues(engineer.Skills)
	engineer.Regions = normalizeValues(engineer.Regions)
	if engineer.ID == "" || engineer.Name == "" {
		return Engineer{}, invalid("工程师 id 和 name 不能为空")
	}
	if len(engineer.Skills) == 0 || len(engineer.Regions) == 0 {
		return Engineer{}, invalid("工程师至少需要一个技能和一个服务区域")
	}
	if err := validateShift(engineer.Shift); err != nil {
		return Engineer{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.engineers[engineer.ID]; exists {
		return Engineer{}, conflict("engineer_exists", "工程师已存在")
	}
	engineer.ActiveTicketID = ""
	engineer.CompletedTickets = 0
	engineer.RegisteredAt = s.clock.Now()
	s.engineers[engineer.ID] = cloneEngineer(&engineer)
	return *cloneEngineer(&engineer), nil
}

func (s *Service) CreateTicket(ticket Ticket) (Ticket, error) {
	ticket.ID = strings.TrimSpace(ticket.ID)
	ticket.Title = strings.TrimSpace(ticket.Title)
	ticket.Region = normalizeValue(ticket.Region)
	ticket.RequiredSkill = normalizeValue(ticket.RequiredSkill)
	if ticket.ID == "" || ticket.Title == "" || ticket.Region == "" || ticket.RequiredSkill == "" {
		return Ticket{}, invalid("工单 id、title、region 和 required_skill 不能为空")
	}
	if ticket.Priority < 1 || ticket.Priority > 5 {
		return Ticket{}, invalid("priority 必须在 1 到 5 之间")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.tickets[ticket.ID]; exists {
		return Ticket{}, conflict("ticket_exists", "工单已存在")
	}
	now := s.clock.Now()
	ticket.Status = StatusQueued
	ticket.AssignedEngineerID = ""
	ticket.CreatedAt = now
	ticket.AssignedAt = nil
	ticket.AcceptedAt = nil
	ticket.PausedAt = nil
	ticket.CompletedAt = nil
	ticket.AccumulatedPause = 0
	s.tickets[ticket.ID] = cloneTicket(&ticket)
	return snapshotTicket(&ticket, now), nil
}

func (s *Service) DispatchNext() (Ticket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock.Now()
	queued := make([]*Ticket, 0)
	for _, ticket := range s.tickets {
		if ticket.Status == StatusQueued {
			queued = append(queued, ticket)
		}
	}
	slices.SortFunc(queued, compareTickets)
	for _, ticket := range queued {
		engineer := s.bestEngineerLocked(ticket, now)
		if engineer == nil {
			continue
		}
		s.assignLocked(ticket, engineer, now)
		return snapshotTicket(ticket, now), nil
	}
	return Ticket{}, conflict("no_dispatch_candidate", "当前没有可派发的工单与工程师组合")
}

func (s *Service) Claim(ticketID, engineerID string) (Ticket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ticket, engineer, err := s.claimInputsLocked(ticketID, engineerID)
	if err != nil {
		return Ticket{}, err
	}
	now := s.clock.Now()
	if !engineerMatches(engineer, ticket, now) {
		return Ticket{}, conflict("engineer_unavailable", "工程师当前不满足技能、区域、班次或空闲条件")
	}
	s.assignLocked(ticket, engineer, now)
	return snapshotTicket(ticket, now), nil
}

func (s *Service) Accept(ticketID, engineerID string) (Ticket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ticket, err := s.assignedTicketLocked(ticketID, engineerID)
	if err != nil {
		return Ticket{}, err
	}
	if ticket.Status != StatusAssigned {
		return Ticket{}, conflict("invalid_status", "只有已派发工单可以接单")
	}
	now := s.clock.Now()
	if ticket.AssignedAt != nil && now.Before(*ticket.AssignedAt) {
		return Ticket{}, conflict("clock_reversed", "当前时间早于派发时间")
	}
	ticket.Status = StatusAccepted
	ticket.AcceptedAt = timePtr(now)
	return snapshotTicket(ticket, now), nil
}

func (s *Service) Transfer(ticketID, fromEngineerID, toEngineerID string) (Ticket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ticket, err := s.assignedTicketLocked(ticketID, fromEngineerID)
	if err != nil {
		return Ticket{}, err
	}
	if ticket.Status != StatusAssigned && ticket.Status != StatusAccepted {
		return Ticket{}, conflict("invalid_status", "只有已派发或已接单工单可以转派")
	}
	if fromEngineerID == toEngineerID {
		return Ticket{}, invalid("不能转派给当前工程师")
	}
	source := s.engineers[strings.TrimSpace(fromEngineerID)]
	if source == nil {
		return Ticket{}, notFound("engineer_not_found", "原工程师不存在")
	}
	target := s.engineers[strings.TrimSpace(toEngineerID)]
	if target == nil {
		return Ticket{}, notFound("engineer_not_found", "目标工程师不存在")
	}
	now := s.clock.Now()
	latest := ticket.AssignedAt
	if ticket.AcceptedAt != nil {
		latest = ticket.AcceptedAt
	}
	if latest != nil && now.Before(*latest) {
		return Ticket{}, conflict("clock_reversed", "当前时间早于工单最近状态时间")
	}
	if !engineerMatches(target, ticket, now) {
		return Ticket{}, conflict("engineer_unavailable", "目标工程师当前不可用")
	}
	source.ActiveTicketID = ""
	target.ActiveTicketID = ticket.ID
	ticket.AssignedEngineerID = target.ID
	ticket.AssignedAt = timePtr(now)
	return snapshotTicket(ticket, now), nil
}

func (s *Service) Pause(ticketID, engineerID string) (Ticket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ticket, err := s.assignedTicketLocked(ticketID, engineerID)
	if err != nil {
		return Ticket{}, err
	}
	if ticket.Status != StatusAccepted {
		return Ticket{}, conflict("invalid_status", "只有处理中工单可以暂停")
	}
	now := s.clock.Now()
	if ticket.AcceptedAt != nil && now.Before(*ticket.AcceptedAt) {
		return Ticket{}, conflict("clock_reversed", "当前时间早于接单时间")
	}
	ticket.Status = StatusPaused
	ticket.PausedAt = timePtr(now)
	return snapshotTicket(ticket, now), nil
}

func (s *Service) Resume(ticketID, engineerID string) (Ticket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ticket, err := s.assignedTicketLocked(ticketID, engineerID)
	if err != nil {
		return Ticket{}, err
	}
	if ticket.Status != StatusPaused || ticket.PausedAt == nil {
		return Ticket{}, conflict("invalid_status", "只有暂停中的工单可以恢复")
	}
	now := s.clock.Now()
	if now.Before(*ticket.PausedAt) {
		return Ticket{}, conflict("clock_reversed", "当前时间早于暂停时间")
	}
	ticket.AccumulatedPause += now.Sub(*ticket.PausedAt)
	ticket.PausedAt = nil
	ticket.Status = StatusAccepted
	return snapshotTicket(ticket, now), nil
}

func (s *Service) Complete(ticketID, engineerID string) (Ticket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ticket, err := s.assignedTicketLocked(ticketID, engineerID)
	if err != nil {
		return Ticket{}, err
	}
	if ticket.Status != StatusAccepted {
		return Ticket{}, conflict("invalid_status", "只有处理中工单可以完成")
	}
	now := s.clock.Now()
	if ticket.AcceptedAt != nil && now.Before(*ticket.AcceptedAt) {
		return Ticket{}, conflict("clock_reversed", "当前时间早于接单时间")
	}
	ticket.Status = StatusCompleted
	ticket.CompletedAt = timePtr(now)
	engineer := s.engineers[engineerID]
	engineer.ActiveTicketID = ""
	engineer.CompletedTickets++
	return snapshotTicket(ticket, now), nil
}

func (s *Service) GetTicket(ticketID string) (Ticket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ticket := s.tickets[strings.TrimSpace(ticketID)]
	if ticket == nil {
		return Ticket{}, notFound("ticket_not_found", "工单不存在")
	}
	return snapshotTicket(ticket, s.clock.Now()), nil
}

func (s *Service) ListTickets(query TicketQuery) ([]Ticket, error) {
	if query.Limit == 0 {
		query.Limit = 50
	}
	if query.Limit < 1 || query.Limit > 100 || query.Offset < 0 {
		return nil, invalid("limit 必须在 1 到 100 之间，offset 不能为负数")
	}
	if query.Status != "" && !validStatus(query.Status) {
		return nil, invalid("status 不合法")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock.Now()
	items := make([]*Ticket, 0, len(s.tickets))
	for _, ticket := range s.tickets {
		if query.Status == "" || ticket.Status == query.Status {
			items = append(items, ticket)
		}
	}
	slices.SortFunc(items, compareTickets)
	if query.Offset >= len(items) {
		return []Ticket{}, nil
	}
	end := min(query.Offset+query.Limit, len(items))
	result := make([]Ticket, 0, end-query.Offset)
	for _, ticket := range items[query.Offset:end] {
		result = append(result, snapshotTicket(ticket, now))
	}
	return result, nil
}

func (s *Service) GetEngineer(engineerID string) (Engineer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	engineer := s.engineers[strings.TrimSpace(engineerID)]
	if engineer == nil {
		return Engineer{}, notFound("engineer_not_found", "工程师不存在")
	}
	return *cloneEngineer(engineer), nil
}

func (s *Service) claimInputsLocked(ticketID, engineerID string) (*Ticket, *Engineer, error) {
	ticket := s.tickets[strings.TrimSpace(ticketID)]
	if ticket == nil {
		return nil, nil, notFound("ticket_not_found", "工单不存在")
	}
	if ticket.Status != StatusQueued {
		return nil, nil, conflict("ticket_claimed", "工单已被领取")
	}
	engineer := s.engineers[strings.TrimSpace(engineerID)]
	if engineer == nil {
		return nil, nil, notFound("engineer_not_found", "工程师不存在")
	}
	return ticket, engineer, nil
}

func (s *Service) assignedTicketLocked(ticketID, engineerID string) (*Ticket, error) {
	ticket := s.tickets[strings.TrimSpace(ticketID)]
	if ticket == nil {
		return nil, notFound("ticket_not_found", "工单不存在")
	}
	if ticket.AssignedEngineerID != strings.TrimSpace(engineerID) {
		return nil, conflict("not_assignee", "当前工程师不是工单负责人")
	}
	return ticket, nil
}

func (s *Service) bestEngineerLocked(ticket *Ticket, now time.Time) *Engineer {
	candidates := make([]*Engineer, 0)
	for _, engineer := range s.engineers {
		if engineerMatches(engineer, ticket, now) {
			candidates = append(candidates, engineer)
		}
	}
	slices.SortFunc(candidates, func(a, b *Engineer) int {
		if value := cmp.Compare(a.CompletedTickets, b.CompletedTickets); value != 0 {
			return value
		}
		return cmp.Compare(a.ID, b.ID)
	})
	if len(candidates) == 0 {
		return nil
	}
	return candidates[0]
}

func (s *Service) assignLocked(ticket *Ticket, engineer *Engineer, now time.Time) {
	ticket.Status = StatusAssigned
	ticket.AssignedEngineerID = engineer.ID
	ticket.AssignedAt = timePtr(now)
	engineer.ActiveTicketID = ticket.ID
}

func compareTickets(a, b *Ticket) int {
	if value := cmp.Compare(b.Priority, a.Priority); value != 0 {
		return value
	}
	if value := a.CreatedAt.Compare(b.CreatedAt); value != 0 {
		return value
	}
	return cmp.Compare(a.ID, b.ID)
}

func engineerMatches(engineer *Engineer, ticket *Ticket, now time.Time) bool {
	return engineer.ActiveTicketID == "" &&
		contains(engineer.Skills, ticket.RequiredSkill) &&
		contains(engineer.Regions, ticket.Region) &&
		shiftContains(engineer.Shift, now)
}

func shiftContains(shift Shift, now time.Time) bool {
	minute := now.UTC().Hour()*60 + now.UTC().Minute()
	if shift.StartMinute == shift.EndMinute {
		return true
	}
	if shift.StartMinute < shift.EndMinute {
		return minute >= shift.StartMinute && minute < shift.EndMinute
	}
	return minute >= shift.StartMinute || minute < shift.EndMinute
}

func validateShift(shift Shift) error {
	if shift.StartMinute < 0 || shift.StartMinute > 1439 || shift.EndMinute < 0 || shift.EndMinute > 1439 {
		return invalid("班次分钟数必须在 0 到 1439 之间，起止相同表示全天")
	}
	return nil
}

func snapshotTicket(ticket *Ticket, now time.Time) Ticket {
	result := *cloneTicket(ticket)
	if ticket.AcceptedAt != nil {
		response := ticket.AcceptedAt.Sub(ticket.CreatedAt)
		if response > 0 {
			result.ResponseSeconds = int64(response / time.Second)
		}
		end := now
		if ticket.CompletedAt != nil {
			end = *ticket.CompletedAt
		}
		paused := ticket.AccumulatedPause
		if ticket.Status == StatusPaused && ticket.PausedAt != nil && end.After(*ticket.PausedAt) {
			paused += end.Sub(*ticket.PausedAt)
		}
		processing := end.Sub(*ticket.AcceptedAt) - paused
		if processing > 0 {
			result.ProcessingSeconds = int64(processing / time.Second)
		}
	}
	return result
}

func cloneTicket(ticket *Ticket) *Ticket {
	copy := *ticket
	copy.AssignedAt = cloneTime(ticket.AssignedAt)
	copy.AcceptedAt = cloneTime(ticket.AcceptedAt)
	copy.PausedAt = cloneTime(ticket.PausedAt)
	copy.CompletedAt = cloneTime(ticket.CompletedAt)
	return &copy
}

func cloneEngineer(engineer *Engineer) *Engineer {
	copy := *engineer
	copy.Skills = slices.Clone(engineer.Skills)
	copy.Regions = slices.Clone(engineer.Regions)
	return &copy
}

func cloneTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func timePtr(value time.Time) *time.Time { return &value }

func normalizeValues(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = normalizeValue(value)
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	slices.Sort(result)
	return result
}

func normalizeValue(value string) string { return strings.ToLower(strings.TrimSpace(value)) }

func contains(values []string, target string) bool { return slices.Contains(values, target) }

func validStatus(status TicketStatus) bool {
	return status == StatusQueued || status == StatusAssigned || status == StatusAccepted || status == StatusPaused || status == StatusCompleted
}

func invalid(message string) error { return &ServiceError{Code: "invalid_argument", Message: message} }

func conflict(code, message string) error { return &ServiceError{Code: code, Message: message} }

func notFound(code, message string) error { return &ServiceError{Code: code, Message: message} }

func DescribeError(err error) (string, string) {
	if serviceErr, ok := err.(*ServiceError); ok {
		return serviceErr.Code, serviceErr.Message
	}
	return "internal_error", fmt.Sprintf("内部错误：%v", err)
}
