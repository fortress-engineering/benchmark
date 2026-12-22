// Package domain holds the rules for recognizing and consolidating revenue.
package domain

import "sort"

// Failure has an empty zero value indicating success.
type Failure string

const (
	Missing   Failure = "missing"
	Duplicate Failure = "duplicate"
	Conflict  Failure = "conflict"
	Invalid   Failure = "invalid"
)

func Positive(amount int) bool { return amount >= 1 && amount <= 1000000 }

type Book struct {
	Unit, Company, Controller, Status string
}

func (b *Book) Lock() Failure {
	if b.Status != "open" {
		return Conflict
	}
	b.Status = "locked"
	return ""
}

func (b *Book) Unlock() Failure {
	if b.Status != "locked" {
		return Conflict
	}
	b.Status = "open"
	return ""
}

type Source struct {
	Kind, Key string
}

func (s Source) Valid() bool {
	return s.Kind == "trade" || s.Kind == "term" || s.Kind == "transfer"
}

type Contract struct {
	Book, Maker, Status string
	Source
}

type Price struct{ Current, Revision int }

type Agreement struct {
	Contract
	Original int
	Price
}

func (a *Agreement) Cancel(actor string, lines map[string]*Line) Failure {
	if a.Status != "draft" {
		return Conflict
	}
	if actor != a.Maker {
		return "denied"
	}
	a.Status = "void"
	for _, l := range lines {
		l.Status = "void"
	}
	return ""
}

type Line struct {
	Agreement, Kind, Status                         string
	Price, Start, End, Allocation, Delivery, Sealed int
}

func (l Line) Valid(closed int) bool {
	return Positive(l.Price) && l.Start > closed && l.End >= l.Start && l.End-l.Start < 365 && l.End <= 365000 &&
		(l.Kind == "point" || l.Kind == "straight")
}

// Allocate splits the total with the largest-remainder method. No line
// changes until all shares are nonzero, even for retrospective credits.
func Allocate(total int, lines map[string]*Line) Failure {
	if len(lines) == 0 {
		return "empty"
	}
	sum := 0
	for _, l := range lines {
		sum += l.Price
	}
	type share struct {
		id               string
		floor, remainder int
	}
	shares := make([]share, 0, len(lines))
	left := total
	for id, l := range lines {
		product := total * l.Price
		shares = append(shares, share{id, product / sum, product % sum})
		left -= product / sum
	}
	sort.Slice(shares, func(i, j int) bool {
		a, b := shares[i], shares[j]
		if a.remainder == b.remainder {
			return a.id < b.id
		}
		return a.remainder > b.remainder
	})
	for i := range shares {
		if i < left {
			shares[i].floor++
		}
		if shares[i].floor == 0 {
			return "small"
		}
	}
	for _, s := range shares {
		lines[s.id].Allocation = s.floor
	}
	return ""
}

func (l *Line) Deliver(day, today, closed int, pending bool) Failure {
	if l.Status != "live" {
		return Conflict
	}
	if pending {
		return "pending"
	}
	if l.Kind != "point" {
		return "mismatch"
	}
	if day < l.Start || day > l.End || day > today || day <= closed {
		return Invalid
	}
	l.Status = "delivered"
	l.Delivery = day
	return ""
}

func (l Line) Target(day int) int {
	if l.Kind == "point" {
		if l.Delivery > 0 && l.Delivery <= day {
			return l.Allocation
		}
		return 0
	}
	duration := l.End - l.Start + 1
	elapsed := max(0, min(duration, day-l.Start+1))
	return l.Allocation * elapsed / duration
}

type Cut struct {
	Day      int
	Status   string
	Included map[string]bool
	Entries  map[string]string // line -> entry ID, retained after abandonment
}

type Movement struct {
	Cut, Line, Status string
	Delta, Target     int
}

type Proposal struct {
	Agreement, Actor, Status string
	Amount, Revision         int
}

func (p *Proposal) Apply(a *Agreement, lines map[string]*Line) Failure {
	if p.Revision != a.Revision {
		return "stale"
	}
	if err := Allocate(p.Amount, lines); err != "" {
		return err
	}
	a.Current = p.Amount
	a.Revision++
	p.Status = "applied"
	return ""
}
