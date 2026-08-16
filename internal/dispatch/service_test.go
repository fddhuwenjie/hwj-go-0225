package dispatch

import (
	"sync"
	"testing"
	"time"
)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(duration time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(duration)
	c.mu.Unlock()
}

func newTestService(t *testing.T) (*Service, *fakeClock) {
	t.Helper()
	clock := &fakeClock{now: time.Date(2032, 4, 5, 9, 0, 0, 0, time.UTC)}
	service := NewService(clock)
	return service, clock
}

func registerTestEngineer(t *testing.T, service *Service, id string, shift Shift) {
	t.Helper()
	_, err := service.RegisterEngineer(Engineer{
		ID: id, Name: "工程师 " + id, Skills: []string{"network"}, Regions: []string{"east"}, Shift: shift,
	})
	if err != nil {
		t.Fatalf("register engineer: %v", err)
	}
}

func createTestTicket(t *testing.T, service *Service, id string, priority int) {
	t.Helper()
	_, err := service.CreateTicket(Ticket{ID: id, Title: "链路异常", Region: "east", RequiredSkill: "network", Priority: priority})
	if err != nil {
		t.Fatalf("create ticket: %v", err)
	}
}

func TestDispatchUsesGlobalPriorityAndStableEngineerLoad(t *testing.T) {
	service, _ := newTestService(t)
	registerTestEngineer(t, service, "eng-b", Shift{StartMinute: 0, EndMinute: 0})
	registerTestEngineer(t, service, "eng-a", Shift{StartMinute: 0, EndMinute: 0})
	createTestTicket(t, service, "ticket-low", 1)
	createTestTicket(t, service, "ticket-high", 5)

	dispatched, err := service.DispatchNext()
	if err != nil {
		t.Fatal(err)
	}
	if dispatched.ID != "ticket-high" || dispatched.AssignedEngineerID != "eng-a" {
		t.Fatalf("unexpected dispatch: %+v", dispatched)
	}
}

func TestConcurrentClaimHasSingleWinner(t *testing.T) {
	service, _ := newTestService(t)
	registerTestEngineer(t, service, "eng-1", Shift{StartMinute: 0, EndMinute: 0})
	createTestTicket(t, service, "ticket-1", 3)

	const attempts = 24
	var wg sync.WaitGroup
	results := make(chan error, attempts)
	for attempt := 0; attempt < attempts; attempt++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := service.Claim("ticket-1", "eng-1")
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("claim successes = %d, want 1", successes)
	}
}

func TestPauseTimeIsExcludedFromProcessingDuration(t *testing.T) {
	service, clock := newTestService(t)
	registerTestEngineer(t, service, "eng-1", Shift{StartMinute: 0, EndMinute: 0})
	createTestTicket(t, service, "ticket-1", 3)
	clock.Advance(2 * time.Minute)
	if _, err := service.Claim("ticket-1", "eng-1"); err != nil {
		t.Fatal(err)
	}
	clock.Advance(time.Minute)
	if _, err := service.Accept("ticket-1", "eng-1"); err != nil {
		t.Fatal(err)
	}
	clock.Advance(5 * time.Minute)
	if _, err := service.Pause("ticket-1", "eng-1"); err != nil {
		t.Fatal(err)
	}
	clock.Advance(11 * time.Minute)
	if _, err := service.Resume("ticket-1", "eng-1"); err != nil {
		t.Fatal(err)
	}
	clock.Advance(7 * time.Minute)
	completed, err := service.Complete("ticket-1", "eng-1")
	if err != nil {
		t.Fatal(err)
	}
	if completed.ResponseSeconds != 180 || completed.ProcessingSeconds != 720 {
		t.Fatalf("durations = response %d processing %d", completed.ResponseSeconds, completed.ProcessingSeconds)
	}
}

func TestFailedTransferKeepsOriginalAssignment(t *testing.T) {
	service, _ := newTestService(t)
	registerTestEngineer(t, service, "eng-1", Shift{StartMinute: 0, EndMinute: 0})
	registerTestEngineer(t, service, "eng-2", Shift{StartMinute: 600, EndMinute: 660})
	createTestTicket(t, service, "ticket-1", 3)
	if _, err := service.Claim("ticket-1", "eng-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Transfer("ticket-1", "eng-1", "eng-2"); err == nil {
		t.Fatal("transfer to off-shift engineer unexpectedly succeeded")
	}
	ticket, err := service.GetTicket("ticket-1")
	if err != nil {
		t.Fatal(err)
	}
	engineer, err := service.GetEngineer("eng-1")
	if err != nil {
		t.Fatal(err)
	}
	if ticket.AssignedEngineerID != "eng-1" || engineer.ActiveTicketID != "ticket-1" {
		t.Fatalf("assignment changed after failed transfer: ticket=%+v engineer=%+v", ticket, engineer)
	}
}

func TestOvernightShiftMatchesBothSidesOfMidnight(t *testing.T) {
	clock := &fakeClock{now: time.Date(2032, 4, 5, 23, 30, 0, 0, time.UTC)}
	service := NewService(clock)
	registerTestEngineer(t, service, "eng-night", Shift{StartMinute: 22 * 60, EndMinute: 6 * 60})
	createTestTicket(t, service, "ticket-1", 3)
	if _, err := service.Claim("ticket-1", "eng-night"); err != nil {
		t.Fatalf("claim before midnight: %v", err)
	}
	if _, err := service.Accept("ticket-1", "eng-night"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Complete("ticket-1", "eng-night"); err != nil {
		t.Fatal(err)
	}
	clock.now = time.Date(2032, 4, 6, 2, 0, 0, 0, time.UTC)
	createTestTicket(t, service, "ticket-2", 3)
	if _, err := service.Claim("ticket-2", "eng-night"); err != nil {
		t.Fatalf("claim after midnight: %v", err)
	}
}

func TestListSortsBeforePagination(t *testing.T) {
	service, clock := newTestService(t)
	for _, item := range []struct {
		id       string
		priority int
	}{{"ticket-1", 1}, {"ticket-2", 5}, {"ticket-3", 3}} {
		createTestTicket(t, service, item.id, item.priority)
		clock.Advance(time.Second)
	}
	items, err := service.ListTickets(TicketQuery{Limit: 1, Offset: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ID != "ticket-3" {
		t.Fatalf("unexpected page: %+v", items)
	}
}

func TestStateTransitionsRejectReversedClockWithoutMutation(t *testing.T) {
	service, clock := newTestService(t)
	registerTestEngineer(t, service, "eng-1", Shift{StartMinute: 0, EndMinute: 0})
	createTestTicket(t, service, "ticket-1", 3)
	clock.Advance(time.Minute)
	if _, err := service.Claim("ticket-1", "eng-1"); err != nil {
		t.Fatal(err)
	}
	clock.Advance(-2 * time.Minute)
	if _, err := service.Accept("ticket-1", "eng-1"); err == nil {
		t.Fatal("accept with reversed clock unexpectedly succeeded")
	}
	ticket, err := service.GetTicket("ticket-1")
	if err != nil {
		t.Fatal(err)
	}
	if ticket.Status != StatusAssigned || ticket.AcceptedAt != nil {
		t.Fatalf("failed transition mutated ticket: %+v", ticket)
	}
}
