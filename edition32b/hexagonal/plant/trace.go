package plant

import "network/application"

type Attribution struct {
	Output, Status          string
	Quantity, Good, Stocked int
}

func (f *Factory) Trace(lot string) map[string]Attribution {
	found := make(map[string]Attribution)
	for _, slip := range f.Slips {
		if slip.Lot != lot || slip.Status != "consumed" {
			continue
		}
		j := f.Jobs[slip.Job]
		found[slip.Job] = Attribution{
			Output: f.Recipes[j.Recipe].SKU, Status: j.Status,
			Quantity: found[slip.Job].Quantity + slip.Units, Good: j.Quality.Good, Stocked: j.Quality.Stocked,
		}
	}
	return found
}

type Source struct {
	Lot, SKU string
	Units    int
}

func (f *Factory) Sources(job string) (map[string]Source, application.Status) {
	j := f.Jobs[job]
	if j == nil {
		return nil, application.Missing
	}
	found := make(map[string]Source)
	for key, slip := range f.Slips {
		if slip.Job == job && slip.Status == "consumed" {
			found[key] = Source{Lot: slip.Lot, SKU: j.Needs[slip.Ingredient].SKU, Units: slip.Units}
		}
	}
	return found, application.OK
}
