package warehouse

// Item owns balances and room for returns independently of sales.
type Item struct{ price, received, held int }

func (i *Item) Reprice(cents int) string {
	if cents <= 0 || cents > 1000000 {
		return "invalid"
	}
	i.price = cents
	return "ok"
}
func (i *Item) Receive(n int) string {
	if n <= 0 || n > 1000000-i.received {
		return "invalid"
	}
	i.received += n
	return "ok"
}
func (i Item) Available() int { return i.received - i.held }
func (i Item) Price() int     { return i.price }
func (i *Item) Hold(n int) bool {
	if n <= 0 || n > i.Available() {
		return false
	}
	i.held += n
	return true
}
func (i *Item) Release(n int) {
	if n <= 0 || n > i.held {
		panic("unbalanced release")
	}
	i.held -= n
}

func (i *Item) Adjust(delta int) bool {
	if delta > 0 {
		return i.Hold(delta)
	}
	if delta < 0 {
		i.Release(-delta)
	}
	return true
}
