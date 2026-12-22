package workforce

import (
	"strconv"
	"strings"

	"network/group/workforce/internal/payroll"
	"network/group/workforce/internal/roster"
	"network/wire"
)

// Each method issues exactly one request, including when a peer may have
// committed without acknowledgment. The caller owns the retry.
type charter struct{ call wire.Call }
type attendance struct{ call wire.Call }
type treasury struct{ call wire.Call }

func peerCode(reply wire.Result) string {
	if reply.Code == "offline" || reply.Code == "lost" {
		return "deferred"
	}
	return reply.Code
}

func projection(reply wire.Result, id string, size int) ([]string, string) {
	if code := peerCode(reply); code != "ok" {
		return nil, code
	}
	fields := strings.Split(reply.Rows[id], ":")
	if len(fields) != size {
		return nil, "mismatch"
	}
	return fields, "ok"
}

func (c charter) Unit(id string) (roster.Unit, string) {
	f, code := projection(c.call("charter", wire.Command{Op: "unit", ID: id}), id, 4)
	if code != "ok" {
		return roster.Unit{}, code
	}
	return roster.Unit{Company: f[0], Active: f[3] == "active"}, "ok"
}

func (c charter) SignAttendance(id, mandate, unit, supervisor string, worked int) string {
	return peerCode(c.call("charter", wire.Command{
		Op: "sign", ID: id, Ref: mandate, Site: unit, Actor: supervisor, Key: "roster", Kind: "employ", Amount: worked,
	}))
}

func (c charter) SignRelease(id, mandate, unit, actor string, count int) string {
	return peerCode(c.call("charter", wire.Command{
		Op: "sign", ID: id, Ref: mandate, Site: unit, Actor: actor, Key: "payroll", Kind: "release", Amount: count,
	}))
}

func (a attendance) Identity(worker string) (string, string) {
	f, code := projection(a.call("roster", wire.Command{Op: "worker", ID: worker}), worker, 5)
	if code != "ok" {
		return "", code
	}
	return f[1], "ok"
}

func (a attendance) Approved(shift string) (payroll.Record, string) {
	f, code := projection(a.call("roster", wire.Command{Op: "record", ID: shift}), shift, 10)
	if code != "ok" {
		return payroll.Record{}, code
	}
	record := payroll.Record{Worker: f[0], Company: f[3], Identity: f[4], Flags: f[9]}
	for i, target := range []*int{&record.Start, &record.End, &record.Wage, &record.Contract} {
		n, err := strconv.Atoi(f[5+i])
		if err != nil {
			return payroll.Record{}, "mismatch"
		}
		*target = n
	}
	if record.Start < 1 || record.End <= record.Start || record.End-record.Start != len(record.Flags) || strings.Trim(record.Flags, "01") != "" {
		return payroll.Record{}, "mismatch"
	}
	return record, "ok"
}

func (a attendance) Week(worker string, week int) (map[string]payroll.Hours, string) {
	reply := a.call("roster", wire.Command{Op: "week", ID: worker, Day: week})
	if code := peerCode(reply); code != "ok" {
		return nil, code
	}
	if reply.Rows == nil {
		return nil, "mismatch"
	}
	result := make(map[string]payroll.Hours, len(reply.Rows))
	for id, row := range reply.Rows {
		work, holiday, _ := strings.Cut(row, ":")
		hours, errWork := strconv.Atoi(work)
		count, errHoliday := strconv.Atoi(holiday)
		if errWork != nil || errHoliday != nil {
			return nil, "mismatch"
		}
		result[id] = payroll.Hours{Worked: hours, Holiday: count}
	}
	return result, "ok"
}

func (t treasury) Wire(id string) (payroll.Wire, string) {
	f, code := projection(t.call("treasury", wire.Command{Op: "wire", ID: id}), id, 8)
	if code != "ok" {
		return payroll.Wire{}, code
	}
	principal, err := strconv.ParseInt(f[1], 10, 64)
	if err != nil {
		return payroll.Wire{}, "mismatch"
	}
	return payroll.Wire{Principal: principal, Final: f[7] == "final"}, "ok"
}
