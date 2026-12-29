package command

import (
	"fmt"
	"strings"
)

// Match finds the keyword that word abbreviates. An exact match (case
// insensitive) always wins; otherwise the abbreviation must be a prefix of
// exactly one keyword. It returns "" and an error if there is no match or
// the abbreviation is ambiguous.
func Match(word string, keywords []string) (string, error) {
	w := strings.ToUpper(word)
	if w == "" {
		return "", fmt.Errorf("empty keyword")
	}
	var found []string
	for _, k := range keywords {
		ku := strings.ToUpper(k)
		if ku == w {
			return k, nil
		}
		if strings.HasPrefix(ku, w) {
			found = append(found, k)
		}
	}
	switch len(found) {
	case 0:
		return "", fmt.Errorf("unknown keyword %q", word)
	case 1:
		return found[0], nil
	}
	return "", fmt.Errorf("ambiguous keyword %q (%s)", word, strings.Join(found, ", "))
}

// Statement is one command with its parameters, as split by semicolons.
type Statement struct {
	Tokens []Token
	// Terminated reports whether the statement ended with a semicolon.
	Terminated bool
}

// Split groups tokens into statements at semicolons.
func Split(toks []Token) []Statement {
	var out []Statement
	var cur []Token
	for _, t := range toks {
		if t.Kind == Semi {
			out = append(out, Statement{Tokens: cur, Terminated: true})
			cur = nil
			continue
		}
		cur = append(cur, t)
	}
	if len(cur) > 0 {
		out = append(out, Statement{Tokens: cur})
	}
	return out
}
