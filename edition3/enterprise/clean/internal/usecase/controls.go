package usecase

func (i Interactor) govern(b *Book, c Command) string {
	switch c.Op {
	case "budget":
		if c.Role != "treasury" || c.Actor == "" {
			return "forbidden"
		}
		listed := i.Gateway.Country("en", c.Country) != ""
		return b.Network.Ceiling(c.Country, listed, c.Points, b.Manifest.View().Routes, b.Awards.Records())
	case "interpret":
		return b.Network.Interpret(b.Awards, c.Case, c.Actor, i.Gateway.Language(c.Locale, c.Language))
	case "countersign":
		return b.Awards.Countersign(c.Case, c.Actor, c.Role)
	case "inspect":
		sale, ok := b.Sales[c.ID]
		if !ok {
			return "unknown_order"
		}
		return b.Network.Inspect(c.ID, c.Actor, c.Role, sale, c.Units)
	default:
		return b.Network.Recover(c.ID, c.Actor, c.Role, c.Units)
	}
}
