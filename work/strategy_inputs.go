package main

import (
	"cmp"
	"fmt"
	"math"
	"strconv"
	"strings"

	"candle/lang"
	"candle/pine"
)

// strategyInput is one input of a strategy as a table of names and values
// has it, in a worksheet or a CSV file.
type strategyInput struct {
	name  string // no two of a strategy's the same
	value any    // as the settings show it: a float64, a bool or text
}

// strategyInputs are k's inputs at params in the script's order, with those
// not to be set, whose values vm has.
func strategyInputs(k *indKind, params []float64, vm *pine.Machine) []strategyInput {
	var fixed []pine.FixedInput
	if vm != nil {
		fixed = vm.FixedInputs()
	}
	var out []strategyInput
	var groups []string
	add := func(j int, title, group string, value any) {
		title = cmp.Or(strings.TrimSpace(lang.T(title)), lang.F("参数 %d", j+1)) // as the settings read an untitled one out
		out, groups = append(out, strategyInput{title, value}), append(groups, lang.T(group))
	}
	for j := 0; j <= len(k.params); j++ {
		for ; len(fixed) > 0 && fixed[0].At == j; fixed = fixed[1:] {
			add(j, fixed[0].Title, fixed[0].Group, fixed[0].Fixed)
		}
		if j < len(k.params) {
			pd := k.params[j]
			value := pd.shown(params[j])
			if pd.kind == paramFixed {
				value = k.script.Inputs[j].Fixed
			}
			add(j, pd.name, pd.group, value)
		}
	}
	nameApart(out, groups)
	return out
}

// nameApart tells inputs of one title apart: by their groups, then by a
// number each. None keeps the bare title, which could mean any of them.
func nameApart(inputs []strategyInput, groups []string) {
	count := func() map[string]int {
		n := map[string]int{}
		for _, in := range inputs {
			n[in.name]++
		}
		return n
	}
	same := count()
	for i := range inputs {
		if in := &inputs[i]; same[in.name] > 1 && groups[i] != "" {
			in.name += " (" + groups[i] + ")"
		}
	}
	same = count()
	for i := range inputs {
		if in := &inputs[i]; same[in.name] > 1 {
			title := in.name
			for n := 1; same[in.name] > 0; n++ {
				in.name = fmt.Sprintf("%s #%d", title, n)
			}
			same[in.name]++
		}
	}
}

// shown is the parameter's value v as the settings show it.
func (pd paramDef) shown(v float64) any {
	switch pd.kind {
	case paramBool:
		return v != 0
	case paramChoice:
		return lang.T(labelOf(pd.opts, strconv.Itoa(int(v))))
	case paramColor:
		if r, g, b, a, ok := pine.Unpack(v); ok {
			if a == 255 {
				return fmt.Sprintf("#%02x%02x%02x", r, g, b)
			}
			return fmt.Sprintf("#%02x%02x%02x%02x", r, g, b, a)
		}
		return "na"
	}
	if math.IsNaN(v) {
		return "na"
	}
	return v
}
