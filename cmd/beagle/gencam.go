package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/AllenDang/cimgui-go/imgui"

	"beagle/internal/cam"
)

// genCamDialog is File > Generate CAM data, Eagle's "One-Click
// Manufacturing Export": the board's
// default CAM job run into a ZIP archive, its files listed in "CAM Export
// File List"; OK asks where to save it ("Create ZIP CAM archive", the
// board's name and the date, ZIP archive), Cancel drops it.
type genCamDialog struct {
	files    []string // the archive's files, once made, as Eagle lists them
	template string   // the job's name in the dialog (template_2_layer.cam)
	tmp      string   // the archive, in a folder of its own
	err      string
	ready    bool
}

// openGenerateCAM starts making the archive and opens the dialog.
func (d *drawingTab) openGenerateCAM() {
	g := &genCamDialog{}
	d.genCam = g
	e := d.ed
	name := strings.TrimSuffix(filepath.Base(e.Path), filepath.Ext(e.Path))
	if name == "" {
		name = "board"
	}
	in := cam.Input{Board: e.File, Name: name}
	if e.Pair != nil && e.Pair.File.Drawing.Schematic != nil {
		in.Schematic = e.Pair.File
		in.SchematicPath, _ = filepath.Abs(e.Pair.Path)
	}
	copper := cam.CopperLayers(in)
	job := cam.DefaultJob(copper)
	// Eagle's names for its two jobs: two layers, else four.
	g.template = "template_4_layer.cam"
	if len(copper) <= 2 {
		g.template = "template_2_layer.cam"
	}
	go func() {
		dir, err := os.MkdirTemp("", "beagle-gencam-")
		var files []string
		tmp := ""
		if err == nil {
			tmp = filepath.Join(dir, name+".zip")
			files, err = cam.Run(job, in, tmp)
		}
		files = eagleFileList(files, name)
		d.a.post(func() {
			g.files, g.tmp, g.ready = files, tmp, true
			if err != nil {
				g.err = err.Error()
			}
		})
	}()
}

// eagleFileList orders the files written as Eagle lists them: the Gerber
// job file first, then the job's order; the bill of material is listed
// even when there is no schematic to make it from (Eagle's archive then
// leaves it out too).
func eagleFileList(written []string, name string) []string {
	var job, rest []string
	for _, f := range written {
		if strings.HasSuffix(f, "gerber_job.gbrjob") {
			job = append(job, f)
		} else {
			rest = append(rest, f)
		}
	}
	bom := "CAMOutputs/Assembly/" + name + ".txt"
	if !slices.Contains(rest, bom) {
		for i, f := range rest {
			if strings.HasPrefix(f, "CAMOutputs/Assembly/PnP_") {
				rest = slices.Insert(rest, i, bom)
				break
			}
		}
	}
	return append(job, rest...)
}

// drop removes the archive made.
func (g *genCamDialog) drop() {
	if g.tmp != "" {
		os.RemoveAll(filepath.Dir(g.tmp))
	}
}

func (g *genCamDialog) draw(d *drawingTab) {
	if !imgui.IsPopupOpenStr("CAM Export File List") {
		imgui.OpenPopupStr("CAM Export File List")
	}
	// Eagle's is 516 x 519: the heading and the text 11 and 31
	// down, the list 478 x 366 at 51, the template's line at 423, the
	// buttons 78 wide at the bottom right.
	imgui.SetNextWindowSizeV(dialogSize(516, 519), imgui.CondAppearing)
	if !beginModal("CAM Export File List", nil, 0) {
		g.drop()
		d.genCam = nil
		return
	}
	pad := imgui.CurrentStyle().WindowPadding()
	boldText("One-Click Manufacturing Export")
	imgui.SetCursorPosY(pad.Y + px(20))
	imgui.TextUnformatted("Beagle will create a ZIP archive containing the following manufacturing files:")
	imgui.SetCursorPosY(pad.Y + px(40))
	imgui.PushStyleVarVec2(imgui.StyleVarItemSpacing, imgui.Vec2{X: px(6), Y: 0}) // rows 16 apart
	if imgui.BeginListBoxV("##files", imgui.Vec2{X: -1, Y: px(366)}) {
		switch {
		case !g.ready:
			imgui.TextDisabled("Generating...")
		case g.err != "":
			imgui.TextWrapped(g.err)
		}
		for _, f := range g.files {
			selectableV(f+"##f", false, 0, imgui.Vec2{})
		}
		imgui.EndListBox()
	}
	imgui.PopStyleVar()
	imgui.SetCursorPosY(pad.Y + px(412))
	imgui.TextUnformatted("These outputs will be generated based on " + g.template + ".")
	bw := px(78)
	imgui.SetCursorPos(imgui.Vec2{X: imgui.WindowWidth() - pad.X - 2*bw - px(6), Y: imgui.WindowHeight() - pad.Y - px(26)})
	close := false
	if !g.ready || g.err != "" {
		imgui.BeginDisabled()
	}
	ok := dialogButton("OK", imgui.Vec2{X: bw, Y: px(26)})
	if !g.ready || g.err != "" {
		imgui.EndDisabled()
	}
	if ok {
		e := d.ed
		name := strings.TrimSuffix(filepath.Base(e.Path), filepath.Ext(e.Path))
		def := name + "_" + time.Now().Format("2006-01-02")
		if p, picked := saveFileDialog("Create ZIP CAM archive", filterFor(".zip", "ZIP archive"), filepath.Dir(e.Path), def, "zip"); picked {
			if err := copyArchive(g.tmp, p); err != nil {
				d.errMsg = err.Error()
			} else {
				d.status = fmt.Sprintf("%d files written to %s", len(g.files), p)
			}
			close = true
		}
	}
	imgui.SameLineV(0, px(6))
	if dialogButton("Cancel", imgui.Vec2{X: bw, Y: px(26)}) || imgui.IsKeyPressedBool(imgui.KeyEscape) {
		close = true
	}
	if close {
		g.drop()
		d.genCam = nil
		imgui.CloseCurrentPopup()
	}
	imgui.EndPopup()
}

// copyArchive copies the archive made to where it was asked for.
func copyArchive(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
