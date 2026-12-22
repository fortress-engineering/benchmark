package finance

import (
	"strconv"
	"strings"

	"network/group/finance/domain"
	"network/wire"
)

// peers translates both outward ports. Each method issues one call, with no
// retry inside the transaction.
type peers struct{ call wire.Call }

func (p peers) request(service string, c wire.Command) (map[string]string, domain.Failure) {
	reply := p.call(service, c)
	switch reply.Code {
	case "ok":
		return reply.Rows, ""
	case "lost", "offline":
		return nil, "deferred"
	case "":
		return nil, "mismatch"
	default:
		return nil, domain.Failure(reply.Code)
	}
}

func (p peers) Unit(id string) (string, string, domain.Failure) {
	rows, err := p.request("charter", wire.Command{Op: "unit", ID: id})
	if err != "" {
		return "", "", err
	}
	fields := strings.Split(rows[id], ":")
	if len(rows) != 1 || len(fields) != 4 || fields[0] == "" {
		return "", "", "mismatch"
	}
	return fields[0], fields[3], ""
}

func (p peers) Sign(id string, s domain.Signature) domain.Failure {
	_, err := p.request("charter", wire.Command{
		Op: "sign", ID: id, Ref: s.Mandate, Site: s.Unit,
		Actor: s.Holder, Key: "treasury", Kind: s.Role, Amount: s.Amount,
	})
	return err
}

func (p peers) send(op, id string, payment domain.Payment) domain.Failure {
	_, err := p.request("switchboard", wire.Command{
		Op: op, ID: id, Ref: payment.Source, Key: payment.Target,
		Kind: payment.Channel, Amount: payment.Principal, Tax: payment.Toll,
	})
	return err
}

func (p peers) Commit(id string, payment domain.Payment) domain.Failure {
	return p.send("commit", id, payment)
}
func (p peers) Find(id string, payment domain.Payment) domain.Failure {
	return p.send("find", id, payment)
}
func (p peers) Reverse(id string, payment domain.Payment) domain.Failure {
	return p.send("reverse", id, payment)
}

func (p peers) Record(id string) (domain.Payment, string, domain.Failure) {
	var payment domain.Payment
	rows, err := p.request("switchboard", wire.Command{Op: "record", ID: id})
	if err != "" {
		return payment, "", err
	}
	fields := strings.Split(rows[id], ":")
	if len(rows) != 1 || len(fields) != 6 {
		return payment, "", "mismatch"
	}
	amount, aErr := strconv.Atoi(fields[3])
	toll, tErr := strconv.Atoi(fields[4])
	if aErr != nil || tErr != nil || strconv.Itoa(amount) != fields[3] || strconv.Itoa(toll) != fields[4] {
		return payment, "", "mismatch"
	}
	payment = domain.Payment{Source: fields[0], Target: fields[1], Channel: fields[2], Principal: amount, Toll: toll}
	return payment, fields[5], ""
}
