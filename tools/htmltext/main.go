// Command htmltext converts Eagle's help HTML into plain text with section
// markers, for local reading (the output stays in git-ignored docs/ref).
//
//	htmltext in.htm out.txt
package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"golang.org/x/net/html"
)

func main() {
	in, err := os.Open(os.Args[1])
	if err != nil {
		panic(err)
	}
	defer in.Close()
	doc, err := html.Parse(in)
	if err != nil {
		panic(err)
	}
	out, err := os.Create(os.Args[2])
	if err != nil {
		panic(err)
	}
	defer out.Close()
	w := bufio.NewWriter(out)
	defer w.Flush()
	var walk func(n *html.Node, pre bool)
	walk = func(n *html.Node, pre bool) {
		switch n.Type {
		case html.TextNode:
			t := n.Data
			if !pre {
				t = strings.Join(strings.Fields(t), " ")
				if t == "" {
					return
				}
				t += " "
			}
			w.WriteString(t)
			return
		case html.ElementNode:
			switch n.Data {
			case "script", "style":
				return
			case "h1", "h2", "h3":
				w.WriteString("\n\n=== ")
				for c := n.FirstChild; c != nil; c = c.NextSibling {
					walk(c, pre)
				}
				w.WriteString("\n")
				return
			case "br", "p", "div", "tr", "li", "dt", "dd", "table":
				w.WriteString("\n")
			case "pre":
				w.WriteString("\n")
				for c := n.FirstChild; c != nil; c = c.NextSibling {
					walk(c, true)
				}
				w.WriteString("\n")
				return
			case "td", "th":
				w.WriteString(" | ")
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, pre)
		}
	}
	walk(doc, false)
	fmt.Fprintln(w)
}
