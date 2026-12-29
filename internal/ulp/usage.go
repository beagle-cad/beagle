package ulp

// Usage returns the #usage text of a ULP's source (English, or the first
// language), as the Control Panel shows it; "" when it has none.
func Usage(src string) string {
	toks, err := lex("", src)
	if err != nil {
		return ""
	}
	for _, t := range toks {
		if t.kind == tDirective && t.text == "usage" {
			return usageText(t.raw)
		}
	}
	return ""
}
