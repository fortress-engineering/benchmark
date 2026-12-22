package spares

import "sort"

type Part struct {
	SKU, Material string
	Units         int
}
type Materials struct{ parts map[string]Part }

func (m Materials) Add(key, sku, material string, units int) string {
	if units < 1 || units > 100 {
		return "invalid"
	}
	if code := unused(m.parts, key); code != "ok" {
		return code
	}
	graph := make(map[string][]string)
	for _, part := range m.parts {
		if part.SKU == sku && part.Material == material {
			return "duplicate"
		}
		graph[part.SKU] = append(graph[part.SKU], part.Material)
	}
	if descendants(graph, material)[sku] {
		return "cycle"
	}
	m.parts[key] = Part{sku, material, units}
	return "ok"
}

func (m Materials) Remove(key string) string {
	if _, exists := m.parts[key]; !exists {
		return "missing"
	}
	delete(m.parts, key)
	return "ok"
}

func (m Materials) direct(sku string) []Part {
	var parts []Part
	for _, p := range m.parts {
		if p.SKU == sku {
			parts = append(parts, p)
		}
	}
	sort.Slice(parts, func(i, j int) bool { return parts[i].Material < parts[j].Material })
	return parts
}

// A shared traversal for the design graph and the separate physical
// provenance graph. The origin itself is always reachable.
func descendants(graph map[string][]string, origin string) map[string]bool {
	seen := map[string]bool{origin: true}
	queue := []string{origin}
	for len(queue) > 0 {
		key := queue[0]
		queue = queue[1:]
		for _, child := range graph[key] {
			if !seen[child] {
				seen[child] = true
				queue = append(queue, child)
			}
		}
	}
	return seen
}
