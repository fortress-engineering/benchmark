package workforce

import (
	"strconv"
	"strings"

	"network/group/workforce/internal/payroll"
	"network/group/workforce/internal/payroll/model"
	"network/wire"
)

type peers struct{ call wire.Call }

func (p peers) request(service string, c wire.Command) (map[string]string, string) {
	reply := p.call(service, c)
	switch reply.Code {
	case "ok":
		return reply.Rows, ""
	case "offline", "lost":
		return nil, "deferred"
	case "":
		return nil, "disputed"
	default:
		return nil, reply.Code
	}
}

func (p peers) read(service, op, id string, count int) ([]string, string) {
	data, err := p.request(service, wire.Command{Op: op, ID: id})
	if err != "" {
		return nil, err
	}
	fields := strings.Split(data[id], ":")
	if len(fields) != count {
		return nil, "disputed"
	}
	return fields, ""
}

func (p peers) Unit(id string) (string, string, string) {
	f, err := p.read("charter", "unit", id, 4)
	if err != "" {
		return "", "", err
	}
	return f[0], f[3], ""
}

func (p peers) Sign(id, mandate, unit, actor string, hours int) string {
	_, err := p.request("charter", wire.Command{Op: "sign", ID: id, Ref: mandate, Site: unit, Actor: actor, Key: "roster", Kind: "employ", Amount: hours})
	return err
}

func (p peers) Authorize(id, mandate, unit, actor string, count int) string {
	_, err := p.request("charter", wire.Command{Op: "sign", ID: id, Ref: mandate, Site: unit, Actor: actor, Key: "payroll", Kind: "release", Amount: count})
	return err
}

func (p peers) Identity(worker string) (string, string) {
	f, err := p.read("roster", "worker", worker, 5)
	if err != "" {
		return "", err
	}
	return f[1], ""
}

func (p peers) Record(shift string) (payroll.Attendance, string) {
	f, err := p.read("roster", "record", shift, 10)
	if err != "" {
		return payroll.Attendance{}, err
	}
	start, a := strconv.Atoi(f[5])
	end, b := strconv.Atoi(f[6])
	wage, c := strconv.ParseInt(f[7], 10, 64)
	hours, d := strconv.Atoi(f[8])
	if a != nil || b != nil || c != nil || d != nil || start < 1 || end <= start || end > 1000001 || len(f[9]) != end-start || strings.Trim(f[9], "01") != "" {
		return payroll.Attendance{}, "disputed"
	}
	work := model.Work{Identity: f[4], Start: start, End: end, Wage: wage, Hours: hours, Flags: f[9]}
	return payroll.Attendance{Worker: f[0], Company: f[3], Work: work}, ""
}

func (p peers) Week(worker string, week int) (map[string]model.Counts, string) {
	data, err := p.request("roster", wire.Command{Op: "week", ID: worker, Day: week})
	if err != "" {
		return nil, err
	}
	result := map[string]model.Counts{}
	for id, value := range data {
		first, last, ok := strings.Cut(value, ":")
		hours, a := strconv.Atoi(first)
		holidays, b := strconv.Atoi(last)
		if !ok || a != nil || b != nil {
			return nil, "disputed"
		}
		result[id] = model.Counts{Hours: hours, Holidays: holidays}
	}
	return result, ""
}

func (p peers) Wire(id string) (int64, string, string) {
	f, err := p.read("treasury", "wire", id, 8)
	if err != "" {
		return 0, "", err
	}
	amount, e := strconv.ParseInt(f[1], 10, 64)
	if e != nil {
		return 0, "", "disputed"
	}
	return amount, f[7], ""
}
