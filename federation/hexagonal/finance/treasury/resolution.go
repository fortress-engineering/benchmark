package treasury

func (t *Transfer) review(actor string) string {
	if t.Status != "posted" {
		return "conflict"
	}
	if actor == t.Maker || actor == t.Approver {
		return "separation"
	}
	return "ok"
}

func (t *Transfer) Accept(mandate, actor string, auth Authority) string {
	if code := t.review(actor); code != "ok" {
		return code
	}
	code := auth.Sign("a/"+t.id, mandate, t.to.Unit, actor, "receive", t.Principal)
	if code == "ok" {
		t.to.Blocked -= t.Principal
		t.Status = "final"
	}
	return code
}

func (t *Transfer) Dispute(actor string) string {
	if code := t.review(actor); code != "ok" {
		return code
	}
	t.Status = "contested"
	return "ok"
}

func (t *Transfer) Resolve(recall bool) string {
	if t.Status != "contested" {
		return "conflict"
	}
	if recall {
		t.Status = "recalling"
	} else {
		t.Status = "posted"
	}
	return "ok"
}

func (t *Transfer) Compensate(c Clearing) string {
	if t.Status != "recalling" {
		return "conflict"
	}
	if code := c.Reverse(t.id, t.instruction()); code != "ok" {
		return code
	}
	// The toll remains paid even after reversal.
	t.to.Cash -= t.Principal
	t.to.Blocked -= t.Principal
	t.from.Cash += t.Principal
	t.Status = "reversed"
	return "ok"
}

func (t *Transfer) Reconcile(c Clearing) (string, string) {
	i, status, code := c.Record(t.id)
	if code == "missing" {
		switch t.Status {
		case "draft", "held", "ready", "pending", "cancelled":
			return "absent", "ok"
		}
		return "", "mismatch"
	}
	if code != "ok" {
		return "", code
	}
	if i != t.instruction() {
		return "", "mismatch"
	}
	switch status {
	case "committed":
		switch t.Status {
		case "pending", "sent", "posted", "final", "contested", "recalling":
			return status, "ok"
		}
	case "reversed":
		if t.Status == "recalling" || t.Status == "reversed" {
			return status, "ok"
		}
	case "rejected":
		if t.Status == "pending" || t.Status == "rejected" {
			return status, "ok"
		}
	}
	return "", "mismatch"
}
