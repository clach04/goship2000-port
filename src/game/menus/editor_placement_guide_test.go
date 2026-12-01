package menus

import (
	"bytes"
	state "gunship2000-assets/game/state"
	"slices"
	"testing"
)

func TestSwitchPlacementPanelControl(t *testing.T) {
	c := gulfEditor(t)
	e := c.Editor
	revision := state.AuthoredRevision(e.Document)
	clickButton := func(id int) {
		for _, r := range c.editorAssets().Rectangles {
			if r.Group == "category_and_view" && r.Index == id {
				for y := r.Y; y <= r.Y+r.Height; y++ {
					for x := r.X; x <= r.X+r.Width; x++ {
						if c.editorPanelHit(x, y) == id && c.editorHit(x, y) < 400 {
							editorClick(t, c, x, y)
							return
						}
					}
				}
			}
		}
		t.Fatalf("no button %d", id)
	}
	editorKey(t, c, "2")
	if e.Stage != "option" {
		t.Fatal(e.Stage, e.Status)
	}
	for _, id := range []int{19, 18} {
		old := e.Formation
		clickButton(id)
		captureEditor(t, c, map[int]string{19: "editor-group", 18: "editor-unit"}[id])
		if e.Stage != "option" || e.Formation == old || e.Held || e.Category != 2 {
			t.Fatalf("button %d -> stage=%s formation=%t", id, e.Stage, e.Formation)
		}
	}
	clickButton(15)
	if e.Stage != "edit" || e.Held || e.Role != "" {
		t.Fatal("path control did not cancel placement")
	}
	editorAction(t, c, Actions{Inside: true, X: 55, Y: 45, PointerMoved: true, PointerLeftHeld: true, PointerStateValid: true})
	if state.AuthoredRevision(e.Document) != revision {
		t.Fatal("cancelled object placed")
	}
	editorKey(t, c, "2")
	editorAction(t, c, Actions{Selector2: true})
	if e.Stage != "edit" || e.Held {
		t.Fatal("selector 2 failed")
	}
}
func TestInterceptDestinationGuide(t *testing.T) {
	c := gulfEditor(t)
	d := regressionDocument(t, c, "Moving and Support", "EURO6.WRL")
	if err := c.editMissionDocument(d, ""); err != nil {
		t.Fatal(err)
	}
	e := c.Editor
	opening := state.AuthoredRevision(e.Document)
	e.Held, e.Role, e.SearchRole, e.Kind = true, "primary", "primary", 2
	e.Options = []state.AuthoredOption{{}}
	// Independent ordered PATH witnesses from the saved/compiled EURO6 formation 47.
	bent := [][2]int{{395, 404}, {515, 422}, {515, 422}, {515, 422}, {515, 422}, {563, 440}, {659, 548}, {707, 548}, {707, 566}}
	straight := [][2]int{{395, 404}, {443, 404}}
	for _, detail := range []bool{false, true} {
		e.View.Detail = detail
		if detail {
			e.View.layout(1)
			e.View.CameraX = 320
			e.View.CameraY = 500
			e.View.clamp()
		}
		for _, trial := range []struct {
			x, y int
			want [][2]int
		}{
			{714, 562, bent}, {715, 563, bent}, {1207, 943, nil}, {1206, 942, nil}, {444, 399, straight}, {714, 562, bent},
		} {
			e.Shadow = &state.AuthoredPlacement{X: trial.x, Y: trial.y}
			got, want := make([]byte, 64000), make([]byte, 64000)
			c.drawEditorDestinationGuide(got)
			for i := 1; i < len(trial.want); i++ {
				a, b := trial.want[i-1], trial.want[i]
				x0, y0 := c.editorScreen(a[0], a[1])
				x1, y1 := c.editorScreen(b[0], b[1])
				c.editorClippedControlLine(want, x0, y0, x1, y1, 3)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("detail=%v P=(%d,%d) preview differs from the accepted route raster", detail, trial.x, trial.y)
			}
			if state.AuthoredRevision(e.Document) != opening {
				t.Fatal("preview edited the prior route")
			}
		}
	}
	e.View.Detail = false
	editorAction(t, c, Actions{Cancel: true})
	if e.SearchRole != "" || state.AuthoredRevision(e.Document) != opening {
		t.Fatal("cancel lost original route")
	}
	e.Held, e.Role, e.SearchRole, e.Kind = true, "primary", "primary", 2
	editorAction(t, c, Actions{Inside: true, PointerMoved: true, X: 78, Y: 66})
	editorClick(t, c, 78, 66)
	if e.SearchRole != "" || state.AuthoredRevision(e.Document) == opening {
		t.Fatal("new destination not accepted", e.Status)
	}
	for _, group := range e.Document.Placements {
		if group.Role == "primary" {
			nodes, err := state.AuthoredRouteDisplay(c.editorData(), e.Document, group)
			if err != nil || !slices.Equal(nodes, bent) {
				t.Fatalf("confirmed nodes %v, error %v", nodes, err)
			}
			return
		}
	}
	t.Fatal("lost primary group")
}
