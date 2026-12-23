package signal

import (
	"fmt"
	"sort"
	"strings"
)

type MemberSpec struct {
	Kind   string
	A      int
	B      int
	Weight float64
}

// Spec is a declarative ensemble description usable as a grid element.
type Spec []MemberSpec

func (s Spec) Build() (*Ensemble, error) {
	var members []Weighted
	for _, m := range s {
		if m.Weight <= 0 {
			continue
		}
		var sig Signal
		switch m.Kind {
		case "emax":
			sig = NewMomentum(m.A, m.B)
		case "meanrev":
			sig = NewMeanRev(m.A)
		case "tsm":
			sig = NewTSM(m.A)
		case "tsmf":
			// A = lookback, B = conviction threshold in hundredths
			sig = NewFiltered(NewTSM(m.A), float64(m.B)/100)
		case "tsmb":
			sig = NewBinary(NewTSM(m.A), float64(m.B)/100)
		case "donchian":
			sig = NewDonchian(m.A, m.B)
		default:
			return nil, fmt.Errorf("signal: unknown kind %q", m.Kind)
		}
		members = append(members, Weighted{Signal: sig, Weight: m.Weight})
	}
	if len(members) == 0 {
		return nil, fmt.Errorf("signal: empty spec")
	}
	return &Ensemble{Members: members}, nil
}

func (s Spec) String() string {
	parts := make([]string, 0, len(s))
	for _, m := range s {
		if m.Weight <= 0 {
			continue
		}
		if m.B > 0 {
			parts = append(parts, fmt.Sprintf("%s(%d/%d)w%.2f", m.Kind, m.A, m.B, m.Weight))
		} else {
			parts = append(parts, fmt.Sprintf("%s(%d)w%.2f", m.Kind, m.A, m.Weight))
		}
	}
	sort.Strings(parts)
	return strings.Join(parts, "+")
}

func (s Spec) MaxLookback() int {
	max := 0
	for _, m := range s {
		if m.Weight <= 0 {
			continue
		}
		if m.A > max {
			max = m.A
		}
		if m.Kind != "tsmf" && m.Kind != "tsmb" && m.B > max {
			max = m.B
		}
	}
	return max
}
