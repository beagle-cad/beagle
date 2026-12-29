package scene

import (
	"beagle/internal/eagle"
	"beagle/internal/geom"
	"beagle/internal/rules"
)

// Package draws a library package at the origin, as the package editor
// shows it.
func Package(pkg *eagle.Package, r *rules.Rules) *Scene {
	s := &Scene{Bounds: geom.EmptyRect()}
	if r == nil {
		r = rules.New()
	}
	el := eagle.NewElement()
	el.Package = pkg.Name
	addElementV(s, el, pkg, r, true)
	return s
}

// Symbol draws a library symbol at the origin, as the symbol editor shows
// it.
func Symbol(sym *eagle.Symbol) *Scene {
	s := &Scene{Bounds: geom.EmptyRect(), ReadableMirror: true}
	addSymbolLiteral(s, sym, geom.Identity, sym)
	return s
}

func addSymbolLiteral(s *Scene, sym *eagle.Symbol, t geom.Xform, owner any) {
	for _, it := range sym.Items {
		switch o := it.(type) {
		case *eagle.Pin:
			addPin(s, o, t, owner, "")
		default:
			addSchPlain(s, it, t, owner, nil)
		}
	}
}

// Deviceset draws a deviceset's gates at their positions, as the device
// editor shows it, with each gate's name next to its origin.
func Deviceset(lib *eagle.Library, ds *eagle.Deviceset) *Scene {
	s := &Scene{Bounds: geom.EmptyRect(), ReadableMirror: true}
	if ds.Gates == nil || lib.Symbols == nil {
		return s
	}
	syms := map[string]*eagle.Symbol{}
	for _, sy := range lib.Symbols.Symbols {
		syms[sy.Name] = sy
	}
	for _, g := range ds.Gates.Gates {
		sym := syms[g.Symbol]
		if sym == nil {
			continue
		}
		t := geom.Translate(g.X.MM(), g.Y.MM())
		addSymbolLiteral(s, sym, t, g)
		spec := TextSpec{Value: g.Name, Size: 1.778, Ratio: 8, Distance: 50, Align: "top-left",
			Place: geom.Translate(g.X.MM()+0.5, g.Y.MM()-0.5)}
		sh, _ := s.text(spec)
		s.add(Item{Layer: LayerInfo, Shape: sh, Ref: g, Owner: ds})
	}
	return s
}

// LayerInfo is the schematic Info layer.
const LayerInfo = 97
