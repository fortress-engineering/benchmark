package receiving

import "testing"

func TestAllocationPreservesLargeAward(t *testing.T) {
	p := Order(Terms{Units: 1000000, Price: 100000, Tax: 49999999999, Gross: 149999999999})
	gross, tax := p.allocate(999999)
	if tax != 49999949999 || gross != 149999849999 {
		t.Fatal(gross, tax)
	}
	final, remainder := p.allocate(1)
	if gross+final != p.Gross || tax+remainder != p.Tax {
		t.Fatal(final, remainder)
	}
}
