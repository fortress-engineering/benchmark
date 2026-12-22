package payroll

import (
	"strconv"
	"strings"

	"network/group/workforce/internal/exchange"
	"network/wire"
)

// Keep peer schemas outside payroll. In particular, the wage and hour
// threshold on a worker projection are never earnings evidence.
type peers struct{ call wire.Call }

func (p peers) identity(worker string) (string, string) {
	fields, code := exchange.Read(p.call, "roster", "worker", worker, 5)
	if code != "" {
		return "", code
	}
	return fields[1], ""
}

func (p peers) approved(shift string) (attendance, string) {
	f, code := exchange.Read(p.call, "roster", "record", shift, 10)
	if code != "" {
		return attendance{}, code
	}
	start, e1 := strconv.Atoi(f[5])
	end, e2 := strconv.Atoi(f[6])
	wage, e3 := strconv.ParseInt(f[7], 10, 64)
	contracted, e4 := strconv.Atoi(f[8])
	flags := f[9]
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil ||
		start < 1 || end > 1000001 || end <= start || end-start > 12 ||
		wage < 1 || wage > 1000000 || contracted < 1 || contracted > 48 ||
		len(flags) != end-start || strings.Trim(flags, "01") != "" {
		return attendance{}, "disputed"
	}
	return attendance{Company: f[3], Worker: f[0],
		Work: work{Identity: f[4], Start: start, End: end, Wage: wage, Contracted: contracted, Flags: flags}}, ""
}

func (p peers) week(worker string, week int) (map[string]hourTotals, string) {
	rows, code := exchange.Request(p.call, "roster", wire.Command{Op: "week", ID: worker, Day: week})
	if code != "" {
		return nil, code
	}
	if rows == nil {
		return nil, "disputed"
	}
	result := map[string]hourTotals{}
	for id, row := range rows {
		a, b, ok := strings.Cut(row, ":")
		worked, e1 := strconv.Atoi(a)
		holiday, e2 := strconv.Atoi(b)
		if !ok || e1 != nil || e2 != nil || worked < 1 || holiday < 0 || holiday > worked {
			return nil, "disputed"
		}
		result[id] = hourTotals{worked, holiday}
	}
	return result, ""
}

func (p peers) sign(a authorization) string {
	_, code := exchange.Request(p.call, "charter", wire.Command{
		Op: "sign", ID: a.Run, Ref: a.Mandate, Site: a.Unit, Actor: a.Approver,
		Key: "payroll", Kind: "release", Amount: a.Count,
	})
	return code
}

func (p peers) settlement(reference string) (settlement, string) {
	f, code := exchange.Read(p.call, "treasury", "wire", reference, 8)
	if code != "" {
		return settlement{}, code
	}
	amount, err := strconv.ParseInt(f[1], 10, 64)
	if err != nil {
		return settlement{}, "disputed"
	}
	return settlement{Final: f[7] == "final", Principal: amount}, ""
}
