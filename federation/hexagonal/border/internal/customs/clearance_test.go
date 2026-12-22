package customs_test

import (
	"testing"

	"network/group/border/internal/customs"
)

type inspectionOffice struct {
	result string
	count  int
}

func (o *inspectionOffice) SignInspection(id, mandate, unit, actor string, items int) string {
	o.count = items
	return o.result
}

func TestNoReleaseWithoutSignature(t *testing.T) {
	r := customs.New()
	r.Importers["I"] = &customs.Importer{Unit: "U", Broker: "B", Status: "suspended"}
	r.Bonds["G"] = &customs.Bond{Importer: "I", Exposure: 20}
	d := &customs.Declaration{Importer: "I", Bond: "G", Inspector: "P", Status: "examined", Duty: 10, Paid: 10}
	r.Declarations["D"] = d
	r.Items["X"] = &customs.Item{Declaration: "D", Status: "removed"}
	r.Items["Y"] = &customs.Item{Declaration: "D", Status: "bonded"}
	r.Items["Z"] = &customs.Item{Declaration: "D", Status: "bonded"}
	office := &inspectionOffice{result: "denied"}
	if result := r.Authorize("D", "M", "A", office); result != "denied" || office.count != 2 {
		t.Fatalf("got %q with count %d", result, office.count)
	}
	if d.Status != "examined" || r.Items["Y"].Status != "bonded" || r.Bonds["G"].Exposure != 20 {
		t.Fatal("rejected inspection released the declaration")
	}
	if result := r.Authorize("D", "N", "C", &inspectionOffice{}); result != "" ||
		r.Items["X"].Status != "removed" || r.Items["Z"].Status != "free" || r.Bonds["G"].Exposure != 10 {
		t.Fatal("authorization failed to release exactly this declaration")
	}
}
