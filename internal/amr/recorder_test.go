package amr

import (
	"testing"
)

func TestRecorder(t *testing.T) {
	r := NewRecorder(AMRWB)
	low, high := frame(t, AMRWB, 2, 1), frame(t, AMRWB, 8, 2)
	sid := frame(t, AMRWB, 9, 3)
	base := uint32(0xffffff00) // the timestamp wraps during the call
	step := AMRWB.SamplesPerFrame()

	r.Add(base, Payload{Frames: []Frame{low}})
	r.Add(base+2*step, Payload{Frames: []Frame{sid}})            // frame 1 never arrives
	r.Add(base, Payload{Frames: []Frame{high}})                  // a redundant copy at a higher mode
	r.Add(base+2*step, Payload{Frames: []Frame{{Type: NoData}}}) // nothing new
	r.Add(base+3*step, Payload{Frames: []Frame{low, high}})      // two frames in one packet
	r.Add(base-step, Payload{Frames: []Frame{high}})             // before the start: dropped

	got := r.Frames()
	want := []FrameType{8, NoData, 9, 2, 8}
	if len(got) != len(want) {
		t.Fatalf("%d frames, want %d", len(got), len(want))
	}
	for i, ft := range want {
		if got[i].Type != ft {
			t.Errorf("frame %d is type %d, want %d", i, got[i].Type, ft)
		}
	}
}

// The timestamps of another source start anywhere, and its frames go on
// from the place that Restart gives, or from the end of what is filed.
func TestRecorderRestart(t *testing.T) {
	r := NewRecorder(AMR)
	f, step := frame(t, AMR, 7, 1), AMR.SamplesPerFrame()
	r.Add(5000, Payload{Frames: []Frame{f, f}})
	r.Restart(0xffffffff, 4)
	if place := r.Add(0xffffffff, Payload{Frames: []Frame{f}}); place != 4 {
		t.Errorf("the first frame of the second source is at place %d, want 4", place)
	}
	r.Add(0xffffffff-step, Payload{Frames: []Frame{f}}) // before its start: dropped
	r.Restart(0, 1)                                     // the places up to 4 are taken
	if place := r.Add(step, Payload{Frames: []Frame{f}}); place != 6 {
		t.Errorf("the second frame of the third source is at place %d, want 6", place)
	}
	if types := frameTypes(r.Frames()); !equalTypes(types, []FrameType{7, 7, NoData, NoData, 7, NoData, 7}) {
		t.Errorf("the recording holds the frame types %v", types)
	}
}
