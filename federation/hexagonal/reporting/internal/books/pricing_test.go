package books

import "testing"

type sale int64

func (s sale) ReceivableBase(string) (int64, string)  { return int64(s), "" }
func (s sale) InvoiceTotal(string) (int64, string)    { panic("unexpected invoice") }
func (s sale) Principal(string) (int64, bool, string) { panic("unexpected transfer") }

func TestSmallShareLeavesDraftUnallocated(t *testing.T) {
	l := New()
	l.Books["B"] = &Book{Controller: "Controller", Status: "open"}
	if failure := l.Acquire("A", "B", "S", "trade", "Maker", sale(7)); failure != "" {
		t.Fatal(failure)
	}
	for id, price := range map[string]int64{"a": 2, "b": 3, "c": 1, "large": 1000000} {
		if failure := l.Split(id, "A", price, 1, 2, "straight"); failure != "" {
			t.Fatal(failure)
		}
	}
	if failure := l.Submit("A"); failure != "small" {
		t.Fatalf("submit returned %q", failure)
	}
	for _, line := range l.Lines {
		if line.Allocation != 0 || line.Status != "planned" {
			t.Fatal("partial allocation")
		}
	}
	if failure := l.Remove("large"); failure != "" {
		t.Fatal(failure)
	}
	if failure := l.Submit("A"); failure != "" {
		t.Fatal(failure)
	}
	for id, want := range map[string]int64{"a": 2, "b": 4, "c": 1, "large": 0} {
		if got := l.Lines[id].Allocation; got != want {
			t.Errorf("line %s got %d want %d", id, got, want)
		}
	}
}
