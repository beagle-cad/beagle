package cam

import (
	"encoding/json"
	"fmt"
)

// DefaultJob returns Beagle's own CAM job for a board with the given
// copper layers: one Gerber file per copper layer, masks, paste, silkscreen
// and outline, drill files per layer span, pick and place and a bill of
// material.
func DefaultJob(copper []int) *Job {
	n := func(v int) json.Number { return json.Number(fmt.Sprint(v)) }
	adv := func() map[string]any {
		return map[string]any{"mirror": false, "offset_x": n(0), "offset_y": n(0), "rotate": false, "upside_down": false}
	}
	layer := func(name, file string, layers []int, cfg map[string]any, outline bool) map[string]any {
		ls := []any{}
		for _, l := range layers {
			ls = append(ls, n(l))
		}
		return map[string]any{
			"advanced_options": adv(), "board_outline": outline, "config": cfg,
			"filename_format": "%PREFIX/" + file, "layers": ls,
			"name": name, "polarity": "positive", "type": "gerber_layer",
		}
	}
	// Eagle's Generate CAM data profile also mills the holes (its
	// milling option, outline.go).
	profile := func(o map[string]any) map[string]any {
		o["milling"] = true
		return o
	}
	var gerbers []any
	for i, l := range copper {
		// As Eagle's Generate CAM data names them: copper_top.gbr and
		// copper_bottom.gbr on two layers, copper_top_l1.gbr,
		// copper_inner_l2.gbr ... copper_bottom_l4.gbr on more.
		kind := "inner"
		file := fmt.Sprintf("copper_inner_l%d.gbr", i+1)
		switch {
		case i == 0:
			kind, file = "top", "copper_top.gbr"
		case i == len(copper)-1:
			kind, file = "bottom", "copper_bottom.gbr"
		}
		if len(copper) > 2 && kind != "inner" {
			file = fmt.Sprintf("copper_%s_l%d.gbr", kind, i+1)
		}
		cfg := map[string]any{"file_function": "Copper", "layer": n(i + 1), "layer_details": "mixed", "layer_type": layerType(kind)}
		// The outputs are named as Eagle's CAM processor names them (Top
		// Copper, Copper Layer 2, ..., Bottom Copper).
		name := fmt.Sprintf("Copper Layer %d", l)
		switch kind {
		case "top":
			name = "Top Copper"
		case "bottom":
			name = "Bottom Copper"
		}
		gerbers = append(gerbers, layer(name, file, []int{l, 17, 18}, cfg, false))
	}
	side := func(f, s string) map[string]any {
		return map[string]any{"file_function": f, "index": n(1), "layer_type": s}
	}
	gerbers = append(gerbers,
		profile(layer("Profile", "profile.gbr", nil, map[string]any{"file_function": "Profile", "plating": "non-plated"}, true)),
		layer("Soldermask Top", "soldermask_top.gbr", []int{29}, side("Soldermask", "top"), false),
		layer("Soldermask Bottom", "soldermask_bottom.gbr", []int{30}, side("Soldermask", "bottom"), false),
		layer("Solderpaste Top", "solderpaste_top.gbr", []int{31}, map[string]any{"file_function": "Paste", "layer_type": "top"}, false),
		layer("Solderpaste Bottom", "solderpaste_bottom.gbr", []int{32}, map[string]any{"file_function": "Paste", "layer_type": "bottom"}, false),
		layer("Silkscreen Top", "silkscreen_top.gbr", []int{21, 25}, side("Legend", "top"), false),
		layer("Silkscreen Bottom", "silkscreen_bottom.gbr", []int{22, 26}, side("Legend", "bottom"), false),
	)
	raw := map[string]any{
		"author":      map[string]any{"name": "Beagle"},
		"description": map[string]any{"EN": fmt.Sprintf("Beagle default %d layer CAM job.", len(copper))},
		"output_type": "directory",
		"outputs": []any{
			map[string]any{
				"filename_prefix": "CAMOutputs/GerberFiles", "format_specifier": map[string]any{"decimal": n(4), "integer": n(3)},
				"generate_job_file": true, "output_type": "gerber", "outputs": gerbers, "version": "RS274X",
			},
			map[string]any{
				"filename_prefix": "CAMOutputs/DrillFiles", "format_specifier": map[string]any{"decimal": n(3), "integer": n(3)},
				"output_type": "drill",
				"outputs":     []any{map[string]any{"advanced_options": adv(), "filename_format": "%DRILLPREFIX/drill_%FROM_%TO.xln", "name": "Auto Drill", "type": "autodrills"}},
			},
			map[string]any{
				"filename_prefix": "CAMOutputs/Assembly", "output_type": "assembly",
				"outputs": []any{
					map[string]any{"filename_format": "%ASSEMBLYPREFIX/%N", "list_attribute": true, "list_type": "values", "name": "Bill of Material", "output_format": "txt", "type": "bom"},
					map[string]any{"filename_format": "%ASSEMBLYPREFIX/PnP_%N_%BOARDSIDE", "name": "Pick and Place", "output_format": "txt", "type": "pick_and_place"},
				},
			},
			map[string]any{"filename_prefix": "CAMOutputs/DrawingFiles", "output_type": "drawing", "outputs": []any{}},
		},
		"type":    "EAGLE CAM job",
		"units":   "metric",
		"version": "9.2.0",
	}
	return &Job{Raw: raw}
}

// CopperLayers returns the copper layers of a board's layer setup.
func CopperLayers(in Input) []int {
	if in.Board == nil || in.Board.Drawing.Board == nil {
		return []int{1, 16}
	}
	return usedCopper(rulesOf(in.Board.Drawing.Board))
}

// layerType is a copper output's layer_type as Eagle's templates write it
// (top, Inner, bottom).
func layerType(kind string) string {
	if kind == "inner" {
		return "Inner"
	}
	return kind
}

// EmptyJob is a job with no outputs: the four sections and their folders,
// for the Control Panel's File > New > CAM Job (Eagle's is the
// template_empty.cam it ships; Beagle's has no description).
func EmptyJob() *Job {
	n := func(v int) json.Number { return json.Number(fmt.Sprint(v)) }
	raw := map[string]any{
		"author":      map[string]any{"name": "Beagle"},
		"description": map[string]any{"EN": ""},
		"output_type": "directory",
		"outputs": []any{
			map[string]any{
				"filename_prefix": "CAMOutputs/GerberFiles", "format_specifier": map[string]any{"decimal": n(4), "integer": n(3)},
				"generate_job_file": true, "output_type": "gerber", "outputs": []any{}, "version": "RS274X",
			},
			map[string]any{
				"filename_prefix": "CAMOutputs/DrillFiles", "format_specifier": map[string]any{"decimal": n(3), "integer": n(3)},
				"output_type": "drill", "outputs": []any{},
			},
			map[string]any{"filename_prefix": "CAMOutputs/Assembly", "output_type": "assembly", "outputs": []any{}},
			map[string]any{"filename_prefix": "CAMOutputs/DrawingFiles", "output_type": "drawing", "outputs": []any{}},
		},
		"type":    "EAGLE CAM job",
		"units":   "metric",
		"version": "9.2.0",
	}
	return &Job{Raw: raw}
}
