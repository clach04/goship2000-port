package menus

import "gunship2000-assets/game/sounds"

// Use logical camera endpoints so smooth-display interpolation cannot
// modulate the radio or rotor at the host's redraw rate.
func flightRotorListener(p *RenderingPreview, viewer *ReplayViewer) sounds.RotorListener {
	if p.Flight == nil || p.Flight.State == nil {
		return sounds.RotorListener{}
	}
	camera := p.Scene.Camera
	if viewer != nil && !viewer.Practice && !viewer.Demo && viewer.Actor >= 0 && viewer.cameraKnown && !viewer.Map {
		camera = viewer.camera
	} else if p.ViewControls == nil || p.ViewControls.Mode <= 2 {
		// V3.32 cockpit eye heights (18 or 30) are inside the centered near field.
		return sounds.RotorListener{}
	}
	own := p.Flight.State.Pose
	return sounds.RotorListener{Offset: [3]int32{int32(own.H0 - camera.H0), int32(own.Height) - int32(int16(camera.Height)), int32(own.H1 - camera.H1)}, Angles: camera.Angles}
}
