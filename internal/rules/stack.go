package rules

import (
	"fmt"
	"strconv"
	"strings"
)

// StackRow is one row of the DRC dialog's layer table: a copper layer, or
// the dielectric under one ("Core" where the setup joins layers with "*",
// "Prepreg" where it joins them with "+").
type StackRow struct {
	Layer     int     // 0 for a dielectric
	Material  string  // Copper, Core, Prepreg
	Thickness float64 // mm
	Index     int     // index into mtCopper (copper) or mtIsolate (dielectric)
}

// ViaPair is a via span of the setup: Through (outermost layers) or Blind.
type ViaPair struct {
	Type     string
	From, To int
}

// Stack reads a layer setup such as "(1*2+15*16)" with the copper
// (mtCopper) and isolation (mtIsolate) thicknesses: the dielectric after
// layer n is mtIsolate[n-1] (as Eagle 9.6.1 shows them).
func Stack(setup, copper, isolate string) ([]StackRow, []ViaPair) {
	cu := splitMM(copper)
	iso := splitMM(isolate)
	at := func(v []float64, i int) float64 {
		if i >= 0 && i < len(v) {
			return v[i]
		}
		return 0
	}
	var rows []StackRow
	var layers []int
	num := ""
	flush := func() int {
		if num == "" {
			return 0
		}
		n, _ := strconv.Atoi(num)
		num = ""
		if n < 1 || n > 16 {
			return 0
		}
		layers = append(layers, n)
		rows = append(rows, StackRow{Layer: n, Material: "Copper", Thickness: at(cu, n-1), Index: n - 1})
		return n
	}
	last := 0
	var blind []ViaPair
	var open []int // layers where a "[" started
	for _, r := range setup {
		switch {
		case r >= '0' && r <= '9':
			num += string(r)
		default:
			if n := flush(); n != 0 {
				last = n
			}
			switch r {
			case '*', '+':
				m := "Core"
				if r == '+' {
					m = "Prepreg"
				}
				if last != 0 {
					rows = append(rows, StackRow{Material: m, Thickness: at(iso, last-1), Index: last - 1})
				}
			case '[':
				open = append(open, len(layers))
			case ']':
				if k := len(open) - 1; k >= 0 && open[k] < len(layers) {
					blind = append(blind, ViaPair{"Blind", layers[open[k]], layers[len(layers)-1]})
					open = open[:k]
				}
			}
		}
	}
	flush()
	var vias []ViaPair
	if len(layers) > 0 {
		vias = append(vias, ViaPair{"Through", layers[0], layers[len(layers)-1]})
	}
	return rows, append(vias, blind...)
}

// Thickness is the total of a stack's rows (mm).
func Thickness(rows []StackRow) float64 {
	t := 0.0
	for _, r := range rows {
		t += r.Thickness
	}
	return t
}

// StandardSetup is the setup the DRC dialog's layer count list gives (2,
// 4, ... 16 layers; Eagle 9.6.1): layers 1..n/2 and their mirrors down to
// 16; the inner layers form cores in pairs, joined by prepreg.
func StandardSetup(n int) string {
	n = max(2, min(16, n/2*2))
	if n == 2 {
		return "(1*16)"
	}
	var inner []int
	for l := 2; l <= n/2; l++ {
		inner = append(inner, l)
	}
	for l := 17 - n/2; l <= 15; l++ {
		inner = append(inner, l)
	}
	parts := []string{"1"}
	for k := 0; k+1 < len(inner); k += 2 {
		parts = append(parts, fmt.Sprintf("%d*%d", inner[k], inner[k+1]))
	}
	parts = append(parts, "16")
	return "(" + strings.Join(parts, "+") + ")"
}

// LayerCount is the number of copper layers of a setup.
func LayerCount(setup string) int {
	rows, _ := Stack(setup, "", "")
	n := 0
	for _, r := range rows {
		if r.Layer != 0 {
			n++
		}
	}
	return n
}

func splitMM(s string) []float64 {
	var out []float64
	for _, f := range strings.Fields(s) {
		out = append(out, Value(f).MM())
	}
	return out
}

// FormatMM writes a thickness as the dialog does ("0.035mm").
func FormatMM(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64) + "mm"
}
