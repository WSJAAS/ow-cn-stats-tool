// SPDX-License-Identifier: GPL-3.0-only

package knowledge

import (
	"math"
	"slices"
	"strconv"
	"strings"
)

// Adjustment records one dated comparison, never a claim about the current
// build. Keep sequences, non-numeric changes and original units intact.
type Adjustment struct {
	Date, Mode, Field, Before, After, Unit string
}

func (h Hero) AbilityChanges(name string) []Adjustment {
	return slices.Clone(abilityHistory[h.Key][name])
}

// Percentages are compared in percentage points. Do not infer a buff/nerf
// from the sign: a longer cooldown and a longer duration have different effects.
func (a Adjustment) Delta() string {
	from, e1 := strconv.ParseFloat(a.Before, 64)
	to, e2 := strconv.ParseFloat(a.After, 64)
	if e1 != nil || e2 != nil {
		return ""
	}
	d := to - from
	if math.IsNaN(d) || math.IsInf(d, 0) {
		return ""
	}
	unit := a.Unit
	if unit == "%" {
		unit = "个百分点"
	}
	// Use the precision of the original pair, not binary floating-point noise.
	_, f, _ := strings.Cut(a.Before, ".")
	_, t, _ := strings.Cut(a.After, ".")
	n := strconv.FormatFloat(math.Abs(d), 'f', max(len(f), len(t)), 64)
	if strings.Contains(n, ".") {
		n = strings.TrimRight(strings.TrimRight(n, "0"), ".")
	}
	if d < 0 {
		return "−" + n + unit
	}
	if d > 0 {
		return "+" + n + unit
	}
	return n + unit
}
