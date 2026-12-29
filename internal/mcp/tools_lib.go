package mcp

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"beagle/internal/editor"
)

// libIndex is what search_library searches: the libraries in use,
// indexed once.
type libIndex struct {
	libs    []*editor.LibInfo
	skipped int
}

func (s *Server) index(refresh bool) *libIndex {
	if s.libs != nil && !refresh {
		return s.libs
	}
	paths := s.opt.Settings.UsedLibraryFiles()
	out := make([]*editor.LibInfo, len(paths))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i, p := range paths {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			out[i] = editor.IndexLibrary(p)
		}()
	}
	wg.Wait()
	ix := &libIndex{}
	for _, li := range out {
		if li == nil || li.Err != nil {
			ix.skipped++
			continue
		}
		ix.libs = append(ix.libs, li)
	}
	s.libs = ix
	return ix
}

// --- search_library -------------------------------------------------------------

type searchArgs struct {
	Query   string `json:"query"`
	Kind    string `json:"kind"`
	Limit   int    `json:"limit"`
	Refresh bool   `json:"refresh"`
}

type hit struct {
	Add         string `json:"add"`
	Device      string `json:"device,omitempty"`
	Package     string `json:"package,omitempty"`
	Library     string `json:"library"`
	Description string `json:"description,omitempty"`
	SMD         bool   `json:"smd"`
	rank        int
	pop         int
	name        string
	matched     int
}

var searchTool = def("search_library", "Search the libraries",
	"Finds devices (or packages, with kind: package) in the libraries in use. Every word must match: a plain "+
		"word anywhere in the name (555 finds NE555N) or a whole word of the description; * and ? make a word a "+
		"pattern for the whole name or a description word. Each hit's add is the exact name add_part takes, e.g. "+
		"NE555N@linear. Use describe_device to see a device's gates, pins and pads.",
	true,
	map[string]any{
		"query":   str("Words to match, e.g. '555 timer' or 'LM78*'."),
		"kind":    enum("device (default) or package.", "device", "package"),
		"limit":   integer("At most this many hits (default 25, at most 200)."),
		"refresh": boolean("Read the libraries again (after one was changed on disk)."),
	}, []string{"query"},
	func(s *Server, a *searchArgs) (any, error) {
		if a.Kind != "" && a.Kind != "device" && a.Kind != "package" {
			return nil, &toolError{msg: "kind is device or package"}
		}
		ix := s.index(a.Refresh)
		words := editor.SearchWords(a.Query)
		if len(words) == 0 {
			return nil, &toolError{msg: "empty query"}
		}
		q := strings.ToLower(strings.TrimSpace(a.Query))
		rank := func(name string) int {
			n := strings.ToLower(name)
			switch {
			case n == q:
				return 0
			case strings.HasPrefix(n, q):
				return 1
			}
			return 2
		}
		// Every candidate with the number of words it matches: all of them
		// make a hit; when nothing matches all, those matching the most are
		// given as partial hits.
		var all []hit
		for _, li := range ix.libs {
			if a.Kind == "package" {
				for _, p := range li.Packages {
					if n := matchCount(words, p.Name, p.Description); n > 0 {
						all = append(all, hit{Add: p.Name + "@" + li.Name, Package: p.Name, Library: li.Name,
							Description: editor.FirstLine(p.Description), SMD: p.Smds && !p.Pads, rank: rank(p.Name), name: p.Name, matched: n})
					}
				}
				continue
			}
			for _, dv := range li.Devices {
				if n := matchCount(words, dv.Name, dv.Description); n > 0 {
					all = append(all, hit{Add: dv.Name + "@" + li.Name, Device: dv.Name, Package: dv.Package, Library: li.Name,
						Description: editor.FirstLine(dv.Description), SMD: dv.Smds && !dv.Pads, rank: rank(dv.Name),
						pop: dv.Popularity, name: dv.Name, matched: n})
				}
			}
		}
		best := 0
		for _, h := range all {
			best = max(best, h.matched)
		}
		partial := best < len(words)
		var hits []hit
		for _, h := range all {
			if h.matched == best && (!partial || len(words) > 1) {
				hits = append(hits, h)
			}
		}
		sort.SliceStable(hits, func(i, j int) bool {
			a, b := hits[i], hits[j]
			if a.rank != b.rank {
				return a.rank < b.rank
			}
			if a.pop != b.pop {
				return a.pop > b.pop
			}
			return strings.ToLower(a.name) < strings.ToLower(b.name)
		})
		limit := a.Limit
		if limit <= 0 {
			limit = 25
		}
		limit = min(limit, 200)
		total := len(hits)
		if len(hits) > limit {
			hits = hits[:limit]
		}
		if hits == nil {
			hits = []hit{}
		}
		r := map[string]any{"total": total, "hits": hits, "libraries": len(ix.libs), "skipped": ix.skipped}
		// A part number not found: its nearest relatives, names starting
		// like it (1N4007 -> 1N400*, finding 1N4004).
		if total == 0 && len(words) == 1 && !strings.ContainsAny(words[0], "*?") && len(words[0]) >= 4 {
			w := words[0]
			for cut := 1; cut <= 3 && len(w)-cut >= 3; cut++ {
				pre := w[:len(w)-cut]
				var near []hit
				var seen = map[string]bool{}
				for _, li := range ix.libs {
					if a.Kind == "package" {
						for _, p := range li.Packages {
							if strings.HasPrefix(strings.ToLower(p.Name), pre) && !seen[p.Name+"@"+li.Name] {
								seen[p.Name+"@"+li.Name] = true
								near = append(near, hit{Add: p.Name + "@" + li.Name, Package: p.Name, Library: li.Name,
									Description: editor.FirstLine(p.Description), SMD: p.Smds && !p.Pads, name: p.Name})
							}
						}
						continue
					}
					for _, dv := range li.Devices {
						if strings.HasPrefix(strings.ToLower(dv.Name), pre) {
							near = append(near, hit{Add: dv.Name + "@" + li.Name, Device: dv.Name, Package: dv.Package, Library: li.Name,
								Description: editor.FirstLine(dv.Description), SMD: dv.Smds && !dv.Pads, pop: dv.Popularity, name: dv.Name})
						}
					}
				}
				if len(near) == 0 {
					continue
				}
				sort.SliceStable(near, func(i, j int) bool { return strings.ToLower(near[i].name) < strings.ToLower(near[j].name) })
				r["total"] = len(near)
				if len(near) > limit {
					near = near[:limit]
				}
				r["hits"] = near
				r["partial"] = true
				r["hint"] = fmt.Sprintf("no %s; these are the nearest names (starting %s): check describe_device that one fits. ", a.Query, strings.ToUpper(pre)) + searchHint
				return r, nil
			}
		}
		if partial {
			r["partial"] = true
			r["hint"] = "nothing matches every word: " + map[bool]string{true: "these match " + fmt.Sprint(best) + " of them. ",
				false: ""}[total > 0] + searchHint
		}
		return r, nil
	})

const searchHint = "Library descriptions are short (\"RESISTOR\", \"CAPACITOR, American symbol\"), so search for " +
	"one or two words: a part number (7805, NE555, 74HC14) or Eagle's naming: R-US_/R-EU_ resistors, C-US/C-EU " +
	"capacitors, CPOL electrolytics, LED, PINHD-1X2 pin headers, DCJ jacks, W237 or screw terminals; add a package " +
	"(0805, 0207/10, TO220) to narrow it."

// synonyms are other words for common parts, as the libraries name them.
var synonyms = map[string][]string{
	"barrel":    {"jack", "dcj"},
	"header":    {"pinhd", "pinhead"},
	"headers":   {"pinhd", "pinhead"},
	"pinheader": {"pinhd"},
	"ceramic":   {"capacitor"},
	"cap":       {"capacitor"},
	"resistor":  {"r-us", "r-eu"},
	"terminal":  {"screw", "w237", "klemme"},
	"crystal":   {"quartz", "xtal"},
	"regulator": {"regulator", "7805", "78xx"},
	"pot":       {"potentiometer", "trimm"},
	"switch":    {"switch", "taster"},
	"button":    {"taster", "switch"},
	"usb":       {"usb"},
}

// matchCount is how many of the words match the name or the description
// (a word, or one of its synonyms).
func matchCount(words []string, name, desc string) int {
	n := 0
	for _, w := range words {
		if matchWords([]string{w}, name, desc) {
			n++
			continue
		}
		for _, s := range synonyms[w] {
			if matchWords([]string{s}, name, desc) {
				n++
				break
			}
		}
	}
	return n
}

// matchWords: every word matches the name or a whole word of the
// description (editor.MatchWordsGlob, Eagle's ADD search); a word without
// wildcards also matches anywhere in the name, which Eagle's does not.
func matchWords(words []string, name, desc string) bool {
	for _, w := range words {
		if !strings.ContainsAny(w, "*?") && strings.Contains(strings.ToLower(name), w) {
			continue
		}
		if !editor.MatchWordsGlob([]string{w}, name, desc, true) {
			return false
		}
	}
	return true
}

// --- describe_device ------------------------------------------------------------

type deviceArgs struct {
	Device string `json:"device"`
}

var deviceTool = def("describe_device", "Describe a library device",
	"A device's package, prefix, gates, and each pin with its direction and the pads it is connected to, "+
		"from the add name search_library gives (NAME@library).",
	true,
	map[string]any{"device": str("The device as search_library gives it in add, e.g. NE555N@linear.")}, []string{"device"},
	func(s *Server, a *deviceArgs) (any, error) {
		name, lib := a.Device, ""
		if i := strings.LastIndex(name, "@"); i >= 0 {
			name, lib = name[:i], name[i+1:]
		}
		var names []string
		for _, li := range s.index(false).libs {
			if lib != "" && !strings.EqualFold(li.Name, lib) {
				continue
			}
			found := false
			for _, dv := range li.Devices {
				names = append(names, dv.Name+"@"+li.Name)
				if strings.EqualFold(dv.Name, name) {
					found = true
				}
			}
			if !found {
				continue
			}
			l, err := editor.LoadLibrary(li.Path)
			if err != nil {
				return nil, err
			}
			if dd, ok := editor.DescribeDevice(l, name); ok {
				dd.Library = li.Name
				return dd, nil
			}
		}
		return nil, &toolError{msg: "device not found: " + a.Device, hint: nearest(a.Device, names)}
	})
