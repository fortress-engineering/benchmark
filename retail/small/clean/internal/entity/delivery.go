package entity

type Delivery struct {
	Recipient string
	Tries     int
	Sent      bool
}

func (d Delivery) Status() string {
	if d.Sent {
		return "delivered"
	}
	if d.Tries >= 3 {
		return "dead"
	}
	return "pending"
}
func (d *Delivery) Retry() bool {
	if d.Status() != "dead" {
		return false
	}
	d.Tries = 0
	return true
}
func (d *Delivery) Send(failed bool) bool {
	if d.Status() != "pending" {
		return false
	}
	d.Tries++
	d.Sent = !failed
	return true
}
