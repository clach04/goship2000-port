package menus

import (
	"gunship2000-assets/game/state"
	"testing"
)

func TestCancelInterceptReplacementPreservesCommittedRoute(t *testing.T) {
	for _, action := range []string{"escape", "switch tools"} {
		t.Run(action, func(t *testing.T) {
			c := gulfEditor(t)
			d := regressionDocument(t, c, "Moving and Support", "EURO6.WRL")
			if err := c.editMissionDocument(d, ""); err != nil {
				t.Fatal(err)
			}
			before := state.AuthoredRevision(c.Editor.Document)
			editorKey(t, c, "p")
			choice := c.Editor.popupArea(2, 8)
			editorClick(t, c, choice[0]+2, choice[1]+2)
			editorClick(t, c, 45, 48)
			if c.Editor.SearchRole != "primary" {
				t.Fatal("did not reach destination placement")
			}
			editorAction(t, c, Actions{X: 78, Y: 66, Inside: true, PointerMoved: true})
			if action == "escape" {
				editorAction(t, c, Actions{Cancel: true})
			} else {
				editorClick(t, c, 152, 188)
			}
			if c.Editor.SearchRole != "" {
				t.Fatal("tool still active")
			}
			if actual := state.AuthoredRevision(c.Editor.Document); actual != before {
				t.Fatalf("cancelled destination changed committed mission: %s -> %s", before, actual)
			}
		})
	}
}

func TestInterceptPlacementPublishesOnlyOnConfirmation(t *testing.T) {
	for _, role := range []string{"primary", "secondary"} {
		t.Run(role, func(t *testing.T) {
			c := gulfEditor(t)
			d := regressionDocument(t, c, "Moving and Support", "EURO6.WRL")
			// The same defender cannot belong to both objectives. Put this
			// fixture's moving group under the role being edited.
			if role == "secondary" {
				for i := range d.Placements {
					switch d.Placements[i].Role {
					case "primary":
						d.Placements[i].Role = "secondary"
					case "secondary":
						d.Placements[i].Role = "primary"
					}
				}
			}
			if role == "secondary" {
				for i := range d.Placements {
					if d.Placements[i].Role == role {
						d.Placements[i].Route = nil
					}
				}
			}
			if err := c.editMissionDocument(d, ""); err != nil {
				t.Fatal(err)
			}
			e := c.Editor
			if role == "secondary" {
				e.Dirty = true
			}
			dirty := e.Dirty
			before := state.AuthoredRevision(e.Document)
			begin := func() {
				editorKey(t, c, role[:1])
				choice := e.popupArea(2, 8)
				editorClick(t, c, choice[0]+2, choice[1]+2)
				editorClick(t, c, 45, 48)
				if e.routeDraft == nil || e.SearchRole != role || e.Dirty != dirty || state.AuthoredRevision(e.Document) != before {
					t.Fatalf("first click published or failed to start draft: %s %s", e.Stage, e.Status)
				}
			}
			begin()
			editorAction(t, c, Actions{Cancel: true})
			if e.Dirty != dirty || before != state.AuthoredRevision(e.Document) {
				t.Fatal("cancel changed document")
			}
			begin()
			x, y := c.editorScreen(1207, 943)
			editorClick(t, c, x, y)
			if e.routeDraft == nil || e.Shadow == nil || e.Status == "" || before != state.AuthoredRevision(e.Document) {
				t.Fatalf("rejected destination discarded or published selection: %s", e.Status)
			}
			c.drawEditorDestinationGuide(make([]byte, 64000))
			if len(e.previewLine) != 0 {
				t.Fatal("rejected destination has preview")
			}
			editorClick(t, c, 78, 66)
			if !e.Dirty || e.routeDraft != nil || before == state.AuthoredRevision(e.Document) {
				t.Fatal("confirmation failed", e.Status)
			}
			for _, p := range e.Document.Placements {
				if p.Role == role {
					nodes, err := state.AuthoredRouteDisplay(c.editorData(), e.Document, p)
					if err != nil || len(nodes) != 9 || p.Route.X != 714 || p.Route.Y != 562 {
						t.Fatal(nodes, err)
					}
					return
				}
			}
			t.Fatal("missing confirmed group")
		})
	}
}
