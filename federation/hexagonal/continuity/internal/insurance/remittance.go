package insurance

type Transfer struct {
	Principal int64
	Final     bool
}

type Transfers interface {
	Transfer(id string) (Transfer, string)
}

func (b *Book) Authorize(id, actor, mandate string, signer Signer) string {
	c := b.Claims[id]
	if c == nil {
		return "missing"
	}
	if c.Status != "agreed" {
		return "conflict"
	}
	if b.interested(c, actor) {
		return "separation"
	}
	if c.Reserved == 0 {
		return "empty"
	}
	signature := Signature{"p/" + id, mandate, b.Policies[c.Policy].Unit, actor, "receive", c.Reserved}
	if code := signer.Sign(signature); code != "" {
		return code
	}
	c.Status = "authorized"
	return ""
}

func (b *Book) Clear(id string) string {
	c := b.Claims[id]
	if c == nil {
		return "missing"
	}
	if c.Status != "agreed" || c.Reserved != 0 {
		return "conflict"
	}
	c.Status = "settled"
	return ""
}

func (b *Book) Apply(id, ref string, transfers Transfers) string {
	c := b.Claims[id]
	if c == nil {
		return "missing"
	}
	if c.Status != "authorized" && c.Status != "partial" {
		return "conflict"
	}
	for _, claim := range b.Claims {
		if _, used := claim.Payments[ref]; used {
			return "duplicate"
		}
	}
	payment, code := transfers.Transfer(ref)
	if code != "" {
		return code
	}
	if !payment.Final {
		return "waiting"
	}
	if payment.Principal > c.Reserved {
		return "excess"
	}
	c.Payments[ref] = payment.Principal
	c.Reserved -= payment.Principal
	c.Paid += payment.Principal
	c.Status = "partial"
	if c.Reserved == 0 {
		c.Status = "settled"
	}
	return ""
}
