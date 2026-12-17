package pulse

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/Asif-Faizal/SpiceLedger-Backend/pulse/source"
)

// Mapping statuses.
const (
	MappingMapped     = "mapped"
	MappingUnmapped   = "unmapped"
	MappingInvalid    = "invalid"
	MappingUnresolved = "unresolved" // Control catalog unavailable; retried next run
	MappingWithdrawn  = "withdrawn"  // no longer listed by its source
)

// ControlGrade is an existing Control grade (read-only to Pulse).
type ControlGrade struct {
	ID        string `json:"id"`
	ProductID string `json:"product_id"`
	Name      string `json:"name"`
	Status    string `json:"status"`
}

// Catalog is the read-only view of Control master data Pulse matches against.
type Catalog struct {
	ProductID   string                  `json:"product_id"`
	ProductName string                  `json:"product_name"`
	Found       bool                    `json:"found"`
	Grades      map[string]ControlGrade `json:"grades"`
	Error       string                  `json:"error,omitempty"`
}

// Resolution is the mapping outcome for one external grade.
type Resolution struct {
	Status    string
	ProductID string
	GradeID   string
	Note      string
}

// FindProduct picks the Control product for the configured name: exact (case-insensitive) match first,
// otherwise the single active product whose name contains it. Ambiguity resolves to none.
func FindProduct(products []ControlProduct, name string) (ControlProduct, bool) {
	want := strings.ToLower(strings.TrimSpace(name))
	var contains []ControlProduct
	for _, p := range products {
		n := strings.ToLower(strings.TrimSpace(p.Name))
		if n == want {
			return p, true
		}
		if strings.Contains(n, want) && p.Status == "active" {
			contains = append(contains, p)
		}
	}
	if len(contains) == 1 {
		return contains[0], true
	}
	return ControlProduct{}, false
}

// Resolve maps an external grade to an existing Control grade.
//  1. An active migration-controlled mapping (source-specific before '*'), validated against Control.
//  2. Otherwise an exact normalised name match to an existing grade of the cardamom product.
//  3. Otherwise unmapped. Pulse never creates grades or guesses.
func Resolve(cat *Catalog, mappings []Mapping, src, grade, size string) Resolution {
	if cat == nil || cat.Error != "" {
		return Resolution{Status: MappingUnresolved, Note: "control catalog unavailable"}
	}
	gk, sk := source.Key(grade), source.Key(size)
	var pick *Mapping
	for i := range mappings {
		m := &mappings[i]
		if !m.Active || source.Key(m.ExternalGrade) != gk || source.Key(m.ExternalSize) != sk {
			continue
		}
		if m.Source == src {
			pick = m
			break
		}
		if m.Source == "*" && pick == nil {
			pick = m
		}
	}
	if pick != nil {
		g, ok := cat.Grades[pick.ControlGradeID]
		switch {
		case !ok:
			return Resolution{Status: MappingInvalid, Note: fmt.Sprintf("mapping %d: control grade %s not found", pick.ID, pick.ControlGradeID)}
		case g.ProductID != pick.ControlProductID:
			return Resolution{Status: MappingInvalid, Note: fmt.Sprintf("mapping %d: grade does not belong to product %s", pick.ID, pick.ControlProductID)}
		case g.Status != "active":
			return Resolution{Status: MappingInvalid, Note: fmt.Sprintf("mapping %d: control grade inactive", pick.ID)}
		}
		return Resolution{Status: MappingMapped, ProductID: g.ProductID, GradeID: g.ID, Note: fmt.Sprintf("mapping %d", pick.ID)}
	}
	if !cat.Found {
		return Resolution{Status: MappingUnmapped, Note: "control product not found"}
	}
	full := strings.TrimSpace(gk + " " + sk)
	var hits []ControlGrade
	for _, g := range cat.Grades {
		if g.ProductID == cat.ProductID && g.Status == "active" && source.Key(g.Name) == full {
			hits = append(hits, g)
		}
	}
	if len(hits) == 1 {
		return Resolution{Status: MappingMapped, ProductID: hits[0].ProductID, GradeID: hits[0].ID, Note: "exact name match"}
	}
	if len(hits) > 1 {
		return Resolution{Status: MappingUnmapped, Note: "ambiguous control grade name"}
	}
	return Resolution{Status: MappingUnmapped, Note: "no matching control grade"}
}

// WeightedPrice is a grade-wise daily price computed from genuine grade rows.
type WeightedPrice struct {
	Date      string
	ProductID string
	GradeID   string
	Price     decimal.Decimal // sold-quantity weighted average, scale 4
	Qty       decimal.Decimal
	Rows      int
}

// WeightedAverages groups rows by (date, grade) and computes Σ(price×qty)/Σqty exactly.
// Rows with no sold quantity are not transactions and are ignored.
func WeightedAverages(rows []GradeRow) []WeightedPrice {
	type acc struct {
		w WeightedPrice
		v decimal.Decimal
	}
	m := map[string]*acc{}
	for _, r := range rows {
		if !r.Qty.IsPositive() || !r.Price.IsPositive() {
			continue
		}
		k := r.Date + "|" + r.GradeID
		a, ok := m[k]
		if !ok {
			a = &acc{w: WeightedPrice{Date: r.Date, ProductID: r.ProductID, GradeID: r.GradeID}}
			m[k] = a
		}
		a.v = a.v.Add(r.Price.Mul(r.Qty))
		a.w.Qty = a.w.Qty.Add(r.Qty)
		a.w.Rows++
	}
	out := make([]WeightedPrice, 0, len(m))
	for _, a := range m {
		a.w.Price = a.v.DivRound(a.w.Qty, 4)
		out = append(out, a.w)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date < out[j].Date
		}
		return out[i].GradeID < out[j].GradeID
	})
	return out
}

// LoadCatalog reads the cardamom product and its grades from Control (read-only RPCs).
func LoadCatalog(ctx context.Context, c ControlAPI, productName string) *Catalog {
	cat := &Catalog{Grades: map[string]ControlGrade{}}
	products, err := c.ListProducts(ctx)
	if err != nil {
		cat.Error = err.Error()
		return cat
	}
	p, ok := FindProduct(products, productName)
	if !ok {
		return cat
	}
	cat.ProductID, cat.ProductName, cat.Found = p.ID, p.Name, true
	grades, err := c.ListGrades(ctx, p.ID)
	if err != nil {
		cat.Error = err.Error()
		return cat
	}
	for _, g := range grades {
		cat.Grades[g.ID] = g
	}
	return cat
}
