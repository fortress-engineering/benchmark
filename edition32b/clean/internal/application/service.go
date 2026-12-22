package application

import "network/internal/domain"

type ServiceCommand struct {
	Command
	Key string
}

type Entitlements interface {
	Entitlement(order string) (sku string, remaining int, fault domain.Fault)
}

type ComponentStock interface {
	Reserve(id, site, sku string, units int) domain.Fault
	Dispatch(id string) domain.Fault
}

type ServiceProviders interface {
	Entitlements
	ComponentStock
	Shipping
}

type Service struct {
	Today    int
	Policies map[string]*domain.Policy
	Devices  map[string]*domain.Device
	Recalls  map[string]*domain.Bulletin
	Tickets  map[string]*domain.Ticket
	Parts    map[string]*domain.Component
	Shifts   map[string]*domain.Shift
	Payments map[string]*domain.RepairPayment
	Claims   map[string]*domain.RepairClaim
	Reports  map[string]*domain.ServiceReport
}

func NewService() *Service {
	return &Service{
		Today:    1,
		Policies: make(map[string]*domain.Policy),
		Devices:  make(map[string]*domain.Device),
		Recalls:  make(map[string]*domain.Bulletin),
		Tickets:  make(map[string]*domain.Ticket),
		Parts:    make(map[string]*domain.Component),
		Shifts:   make(map[string]*domain.Shift),
		Payments: make(map[string]*domain.RepairPayment),
		Claims:   make(map[string]*domain.RepairClaim),
		Reports:  make(map[string]*domain.ServiceReport),
	}
}

func (s *Service) Handle(c ServiceCommand, peers ServiceProviders) Result {
	switch c.Op {
	case "advance":
		if c.Day > domain.LastServiceDay {
			return outcome("invalid")
		}
		if c.Day <= s.Today {
			return outcome("stale")
		}
		s.Today = c.Day
		return Result{}
	case "policy", "retire", "recall", "lift":
		return outcome(s.coverage(c.Command))
	case "enroll":
		return outcome(s.enroll(c, peers))
	case "transfer", "retiredevice":
		d := s.Devices[c.ID]
		if d == nil {
			return outcome(missing)
		}
		return outcome(d.ChangeOwner(c.Actor, c.Ref, c.Op == "retiredevice"))
	case "ticket":
		return outcome(s.intake(c, peers))
	case "diagnose", "cancel", "consent", "part", "remove":
		return outcome(s.quotation(c.Command))
	case "bench":
		return outcome(s.bench(c.Command))
	case "schedule", "reschedule", "complete":
		return outcome(s.visit(c.Command))
	case "reserve", "install":
		return outcome(s.component(c.Command, peers))
	case "payment":
		return outcome(s.collectRepair(c.Command))
	case "release", "close":
		return outcome(s.delivery(c.Command, peers))
	case "file", "assess", "appeal", "decide", "accept":
		return outcome(s.claim(c.Command))
	case "snapshot":
		return outcome(s.snapshot(c.ID, c.Site))
	default:
		return s.queryService(c.Command)
	}
}
