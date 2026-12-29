package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/editor"
	"beagle/internal/starter"
)

// The Control Panel's Preview with nothing selected: how to bring an
// Eagle installation's libraries along, for as long as the directory
// settings do not name its folders. Beagle's own (Eagle's Control Panel
// shows Autodesk's web page there).

// welcomeState is what the settings lack of an Eagle installation,
// looked up every few seconds.
type welcomeState struct {
	at      time.Time
	missing map[string][]string
	found   bool
}

// welcomeRows names the subfolders as Options > Directories does.
var welcomeRows = map[string]string{starter.Libraries: "Libraries", starter.DesignBlocks: "Design Blocks",
	starter.DesignRules: "Design Rules", starter.Ulps: "User Language Programs", starter.Scripts: "Scripts",
	starter.Cam: "CAM Jobs", starter.Projects: "Projects"}

// welcomeHeading draws a line in the bold face, half again as large.
func welcomeHeading(text string) {
	if uiFaces[0] != nil {
		imgui.PushFont(uiFaces[0], imgui.FontSize()*1.5)
		defer imgui.PopFont()
	}
	imgui.TextWrapped(text)
}

const welcomeHint = "Select a file to see its description. Double-click a drawing or script to open it; " +
	"right-click a library to use it, or a script to run it in the current drawing."

func (a *app) cpWelcome() {
	w := &a.welcome
	if time.Since(w.at) > 3*time.Second {
		w.missing, w.found = starter.MissingEagleDirs(editor.SharedSettings)
		w.at = time.Now()
	}
	switch {
	case len(w.missing) > 0:
		welcomeHeading("Coming from EAGLE? Add your EAGLE libraries")
		imgui.Spacing()
		imgui.TextWrapped("Beagle found the folders of an EAGLE installation on this computer but is not using them yet. " +
			"Add them, and your EAGLE libraries, projects, CAM jobs, design rules, scripts and ULPs show in the tree " +
			"on the left and in ADD, next to Beagle's own.")
		imgui.Spacing()
		if imgui.ButtonV("Add EAGLE folders", imgui.Vec2{X: px(170), Y: px(32)}) {
			n := starter.AddEagleDirs(editor.SharedSettings)
			descCache = map[string]string{}
			a.refreshControl()
			w.at = time.Time{}
			a.status = fmt.Sprintf("%d EAGLE folders added (Options > Directories... shows and changes them)", n)
		}
		noteButton("button:Add EAGLE folders", imgui.ItemRectMin(), imgui.ItemRectMax())
		imgui.Spacing()
		imgui.TextWrapped("Beagle reads and writes EAGLE 9 files as they are and uses the folders in place: nothing is " +
			"copied or converted. The same button is in Options > Directories..., where folders can also be typed in " +
			"or taken out again.")
		imgui.Spacing()
		imgui.TextDisabled("Folders that will be added:")
		for _, sub := range starter.Subfolders {
			for _, d := range w.missing[sub] {
				imgui.BulletText(welcomeRows[sub] + ": " + d)
			}
		}
	case !w.found:
		welcomeHeading("Coming from EAGLE? Add your EAGLE libraries")
		imgui.Spacing()
		imgui.TextWrapped("Beagle reads and writes EAGLE 9 files as they are, so your libraries work without conversion. " +
			"No EAGLE installation was found on this computer. To use EAGLE libraries:")
		imgui.Spacing()
		imgui.BulletText("Copy the libraries to this computer (EAGLE keeps them in " +
			strings.Join([]string{"Documents", "EAGLE", "libraries"}, `\`) + ")")
		imgui.BulletText("Choose Options > Directories... in the menu above")
		imgui.BulletText("Add their folder to the Libraries row (folders are separated by ;) and click OK")
		imgui.Spacing()
		imgui.TextWrapped("With EAGLE installed here, Options > Directories... > Add EAGLE folders does it in one click. " +
			"Until then Beagle's own libraries (beagle-passives, beagle-ic, beagle-connectors and others) are under " +
			"Libraries on the left.")
	default:
		imgui.TextWrapped(welcomeHint)
		return
	}
	imgui.Spacing()
	imgui.Separator()
	imgui.TextWrapped(welcomeHint)
}
