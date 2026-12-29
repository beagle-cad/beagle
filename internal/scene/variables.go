package scene

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"beagle/internal/eagle"
)

// Context is what a drawing's text variables need beyond the file: its
// name and times. The editor registers it per document (SetContext).
type Context struct {
	Name     string    // file name without extension (>DRAWING_NAME)
	Modified time.Time // last save (>LAST_DATE_TIME)
	Module   string    // the module whose sheets are shown (>MODULE)
}

var contexts sync.Map // *eagle.Eagle -> Context

// SetContext registers a document's context for its text variables.
func SetContext(e *eagle.Eagle, c Context) { contexts.Store(e, c) }

// DropContext forgets a document's context (a copy checked and done with).
func DropContext(e *eagle.Eagle) { contexts.Delete(e) }

// ContextOf is a document's registered context.
func ContextOf(e *eagle.Eagle) Context { return contextOf(e) }

func contextOf(e *eagle.Eagle) Context {
	if c, ok := contexts.Load(e); ok {
		return c.(Context)
	}
	return Context{}
}

// dateTime formats times as Eagle's text variables show them.
func dateTime(t time.Time) string { return t.Format("1/2/2006 3:04 PM") }

// drawingVars returns the lookup of the drawing-wide text variables
// (>DRAWING_NAME, >SHEET, ...) for a sheet (0-based; -1 for boards).
func drawingVars(e *eagle.Eagle, sheet int) func(key string) (string, bool) {
	c := contextOf(e)
	return func(key string) (string, bool) {
		switch key {
		case "DRAWING_NAME":
			return c.Name, true
		case "LAST_DATE_TIME":
			if c.Modified.IsZero() {
				return dateTime(time.Now()), true
			}
			return dateTime(c.Modified), true
		case "PLOT_DATE_TIME":
			return dateTime(time.Now()), true
		case "ASSEMBLY_VARIANT":
			if e.Drawing != nil && e.Drawing.Schematic != nil {
				return e.Drawing.Schematic.Variantdefs.Current(), true
			}
			if e.Drawing != nil && e.Drawing.Board != nil {
				return e.Drawing.Board.Variantdefs.Current(), true
			}
			return "", true
		}
		if sheet < 0 || e.Drawing == nil || e.Drawing.Schematic == nil || e.Drawing.Schematic.Sheets == nil {
			return "", false
		}
		sch := e.Drawing.Schematic
		n := len(sch.Sheets.Sheets)
		total := n
		if sch.Modules != nil {
			for _, m := range sch.Modules.Modules {
				if m.Sheets != nil {
					total += len(m.Sheets.Sheets)
				}
			}
		}
		switch key {
		case "SHEETNR", "SHEETNR_TOTAL":
			return fmt.Sprint(sheet + 1), true
		case "SHEETS":
			return fmt.Sprint(n), true
		case "SHEETS_TOTAL":
			return fmt.Sprint(total), true
		case "SHEET":
			return fmt.Sprintf("%d/%d", sheet+1, n), true
		case "SHEET_TOTAL":
			return fmt.Sprintf("%d/%d", sheet+1, total), true
		case "MODULE":
			return c.Module, true
		case "SHEET_HEADLINE":
			if sheet < n {
				if d := sch.Sheets.Sheets[sheet].Description; d != nil {
					return strings.TrimSpace(strings.SplitN(d.Text, "\n", 2)[0]), true
				}
			}
			return "", true
		}
		return "", false
	}
}

// withVars falls back on the drawing-wide variables.
func withVars(lookup, vars func(string) (string, bool)) func(string) (string, bool) {
	return func(key string) (string, bool) {
		if lookup != nil {
			if v, ok := lookup(key); ok {
				return v, true
			}
		}
		if vars == nil {
			return "", false
		}
		return vars(key)
	}
}
