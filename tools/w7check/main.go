// Command w7check compares Beagle's EAGLE 7.x output with Eagle's: each
// drawing under DIR96 (as Eagle 9.6.1 saved it) is written with
// eagle.Write7 and compared byte for byte with Eagle's WRITE 7 of the same
// drawing under DIR7 (the same relative path).
//
//	w7check DIR96 DIR7
package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"beagle/internal/eagle"
)

func main() {
	same, diff := 0, 0
	filepath.Walk(os.Args[1], func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(p))
		if ext != ".sch" && ext != ".brd" && ext != ".lbr" {
			return nil
		}
		rel, _ := filepath.Rel(os.Args[1], p)
		want, err := os.ReadFile(filepath.Join(os.Args[2], rel))
		if err != nil {
			return nil
		}
		f, err := eagle.ReadFile(p)
		if err != nil {
			fmt.Println("READ", rel, err)
			return nil
		}
		var got bytes.Buffer
		if err := eagle.Write7(&got, f.Eagle); err != nil {
			fmt.Println("WRITE", rel, err)
			return nil
		}
		if bytes.Equal(got.Bytes(), want) {
			same++
			return nil
		}
		diff++
		g, w := strings.Split(got.String(), "\n"), strings.Split(string(want), "\n")
		for i := 0; i < len(g) || i < len(w); i++ {
			var a, b string
			if i < len(g) {
				a = g[i]
			}
			if i < len(w) {
				b = w[i]
			}
			if a != b {
				fmt.Printf("DIFF %s line %d (%d vs %d lines)\n  beagle: %.200s\n  eagle:  %.200s\n", rel, i+1, len(g), len(w), a, b)
				break
			}
		}
		return nil
	})
	fmt.Printf("%d same, %d different\n", same, diff)
}
