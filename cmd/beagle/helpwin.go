package main

import (
	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/editor"
)

// helpTab is Beagle's help window, which Help > Documentation and Help >
// <editor> open (Eagle opens its own help browser there): the topics and
// the commands at the left, the page at the right.
type helpTab struct {
	pages []editor.HelpTopic
	page  int
}

func (h *helpTab) title() string { return "Beagle Help" }
func (h *helpTab) dirty() bool   { return false }
func (h *helpTab) path() string  { return "" }

func (h *helpTab) draw(a *app) {
	imgui.BeginChildStrV("##helptopics", imgui.Vec2{X: px(220), Y: -1}, imgui.ChildFlagsBorders, 0)
	for i, p := range h.pages {
		if i == len(editor.HelpTopics) {
			imgui.Separator()
			imgui.TextDisabled("Commands")
		}
		if selectableV(p.Title+"##help", h.page == i, 0, imgui.Vec2{}) {
			h.page = i
		}
	}
	imgui.EndChild()
	imgui.SameLine()
	imgui.BeginChildStrV("##helppage", imgui.Vec2{X: -1, Y: -1}, imgui.ChildFlagsBorders, 0)
	if h.page < len(h.pages) {
		p := h.pages[h.page]
		imgui.TextUnformatted(p.Title)
		imgui.Separator()
		imgui.PushTextWrapPos()
		imgui.TextUnformatted(p.Text)
		imgui.PopTextWrapPos()
	}
	imgui.EndChild()
}

// showHelp opens the help window (or brings it to the front) at a topic.
func (a *app) showHelp(topic string) {
	var h *helpTab
	for _, t := range a.tabs {
		if x, ok := t.(*helpTab); ok {
			h = x
		}
	}
	if h == nil {
		h = &helpTab{pages: editor.HelpPages()}
		a.addTab(h)
	} else {
		a.selectNext = h
	}
	for i, p := range h.pages {
		if p.Title == topic {
			h.page = i
		}
	}
}
