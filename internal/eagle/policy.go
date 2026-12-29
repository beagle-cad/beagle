package eagle

// Writer conventions that the DTD does not express, taken from files that
// Eagle 9.6.1 itself writes (see tools/xmlstats and the re-saved corpus
// produced by tools/refharness resave).

// alwaysWrite reports whether Eagle writes the attribute key ("elem.attr")
// even when its value equals the DTD default. parent is the enclosing
// element name and v the element being written.
func alwaysWrite(key, parent string, v any) bool {
	switch key {
	case "grid.style", "grid.multiple", "grid.display",
		"layer.visible", "layer.active",
		"net.class",
		"class.width", "class.drill",
		"clearance.value",
		"device.name",
		"technology.name",
		"port.direction",
		"module.prefix":
		return true
	case "description.language":
		return parent == "designrules"
	case "pass.active":
		p, ok := v.(*Pass)
		return ok && p.Refer.Set
	}
	return false
}

// selfClosing reports whether an element whose DTD content model allows
// children, but which has none, is written as <x .../> (true) or as
// <x ...>\n</x> (false). DTD-EMPTY elements always self-close. Eagle
// self-closes only the elements whose children are attribute lists.
func selfClosing(name string) bool {
	switch name {
	case "technology", "part", "instance", "element", "moduleinst",
		"schematic_group", "board_group":
		return true
	}
	return false
}

func (w *writer) selfClosing(name string) bool { return selfClosing(name) }
