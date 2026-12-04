package sounds

import "testing"

func TestRotorListenerSpatialVolumes(t *testing.T) {
	// Integer observations from the V3.32 direction tables and stereo allocator.
	for _, row := range []struct {
		offset [3]int32
		want   rotorStereoGain
	}{
		{[3]int32{}, rotorStereoGain{15, 15}},
		{[3]int32{0, 30, 0}, rotorStereoGain{15, 15}},
		{[3]int32{32, 0, 0}, rotorStereoGain{31, 0}},
		{[3]int32{1024, 0, 0}, rotorStereoGain{27, 0}},
		{[3]int32{-1024, 0, 0}, rotorStereoGain{0, 27}},
		{[3]int32{0, 0, 1024}, rotorStereoGain{14, 13}},
		{[3]int32{0, 0, -1024}, rotorStereoGain{14, 13}},
		{[3]int32{320, 45, 470}, rotorStereoGain{23, 6}},
		{[3]int32{-480, 10, 807}, rotorStereoGain{6, 21}},
		{[3]int32{8192, 0, 0}, rotorStereoGain{}},
	} {
		l := RotorListener{Offset: row.offset}
		if got := l.levels(); got != row.want {
			t.Errorf("%v volumes %v, want %v", row.offset, got, row.want)
		}
	}
	l := RotorListener{Offset: [3]int32{0, 0, 1024}, Angles: [3]uint16{0, 16384, 0}}
	if got := l.levels(); got != (rotorStereoGain{27, 0}) {
		t.Errorf("camera quarter turn %v", got)
	}
}
