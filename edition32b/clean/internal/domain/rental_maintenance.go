package domain

func (a *Asset) Inspect(actor, kind string, today int) Fault {
	if a.Status != "available" {
		return Conflict
	}
	if actor == a.Custodian {
		return Forbidden
	}
	switch kind {
	case "clear":
		a.LastInspection = today
	case "fail":
		a.Status = "damaged"
	default:
		return Invalid
	}
	return ""
}

type AssetRepair struct {
	Asset, SKU, Technician, Inspector, Status string
	Units, Labor                              int
}

func (a *Asset) StartRepair(job *AssetRepair) Fault {
	if a.Status != "damaged" {
		return Conflict
	}
	if job.Technician == a.Custodian {
		return Forbidden
	}
	if job.Units < 1 || job.Units > 1_000_000 || job.Labor < 1 || job.Labor > 1_000_000 {
		return Invalid
	}
	a.Status, job.Status = "repairing", "planned"
	return ""
}

func (j *AssetRepair) Certify(a *Asset, actor, kind string, today int) Fault {
	if j.Status != "fitted" {
		return Conflict
	}
	if actor == a.Custodian || actor == j.Technician {
		return Forbidden
	}
	switch kind {
	case "pass":
		j.Status, a.Status, a.LastInspection = "certified", "available", today
	case "fail":
		j.Status, a.Status = "failed", "damaged"
	default:
		return Invalid
	}
	j.Inspector = actor
	return ""
}

func (j AssetRepair) Cost() int {
	if j.Status == "certified" || j.Status == "failed" {
		return j.Labor
	}
	return 0
}
