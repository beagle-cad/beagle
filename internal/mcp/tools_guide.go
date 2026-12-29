package mcp

import (
	_ "embed"
	"strings"
)

// guideText is the agents' guide (guide.md), served by the guide tool.
//
//go:embed guide.md
var guideText string

// guideSections splits the guide at its "## " headings: the topic names.
func guideSections() (intro string, topics []string, text map[string]string) {
	text = map[string]string{}
	parts := strings.Split(guideText, "\n## ")
	intro = strings.TrimSpace(parts[0])
	for _, p := range parts[1:] {
		name, body, _ := strings.Cut(p, "\n")
		name = strings.TrimSpace(name)
		topics = append(topics, name)
		text[name] = "## " + name + "\n" + strings.TrimRight(body, "\n")
	}
	return intro, topics, text
}

type guideArgs struct {
	Topic string `json:"topic"`
}

var guideTool = def("guide", "How to build boards with Beagle",
	"Read this first. Beagle's guide for agents: the usual order of work, coordinates and units, schematics, "+
		"boards, routing, manufacturing files, making library parts, tested recipes for run, and what error "+
		"messages mean. Without a topic: the overview and the list of topics; topic 'all' gives everything.",
	true,
	map[string]any{"topic": str("overview, coordinates, schematic, board, routing, silkscreen, manufacturing, libraries, run, errors, or all.")}, nil,
	func(s *Server, a *guideArgs) (any, error) {
		intro, topics, text := guideSections()
		switch t := strings.ToLower(strings.TrimSpace(a.Topic)); t {
		case "":
			return map[string]any{"topics": topics, "text": intro + "\n\n" + text["overview"]}, nil
		case "all":
			return map[string]any{"topics": topics, "text": guideText}, nil
		default:
			if body, ok := text[t]; ok {
				return map[string]any{"topics": topics, "text": body}, nil
			}
			return nil, &toolError{msg: "no topic " + a.Topic, hint: "topics: " + strings.Join(topics, ", ")}
		}
	})
