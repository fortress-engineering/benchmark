package count

import "network/application"

type Audit struct {
	Site                                                                   string
	Day, Applied, Obsolete, Abandoned, Within, Net, Absolute, Largest, Due int
}

func (o *Office) Seal(id, site string) application.Status {
	if _, exists := o.Audits[id]; exists {
		return application.Duplicate
	}
	a := Audit{Site: site, Day: o.Today, Due: len(o.Due(site))}
	for _, s := range o.Sheets {
		if o.Lines[s.Line].Site != site {
			continue
		}
		switch s.Status {
		case "applied":
			a.Applied++
			if s.Within {
				a.Within++
			}
			a.Net += s.Value
			a.Absolute += magnitude(s.Value)
			a.Largest = max(a.Largest, -s.Value)
		case "obsolete":
			a.Obsolete++
		case "abandoned":
			a.Abandoned++
		}
	}
	o.Audits[id] = a
	return application.OK
}
