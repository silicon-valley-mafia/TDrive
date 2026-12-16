package remux

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestProbeFollowsANestedSeekHeadAndComesBack(t *testing.T) {
	// Some muxers write a stub SeekHead at the front whose only entry names the
	// real head after the clusters. Rebuild clip.mkv that way: the front head
	// becomes a stub padded with Void, and the original head moves to the end.
	whole := openFixture(t, "clip.mkv")
	want, err := Probe(t.Context(), whole)
	if err != nil {
		t.Fatalf("probe: %v", err)
	}

	r := newEBMLReader(t.Context(), whole, 0)
	if err := readEBMLHead(r); err != nil {
		t.Fatalf("read EBML head: %v", err)
	}
	if id, _, err := r.element(); err != nil || id != idSegment {
		t.Fatalf("segment = %#x, %v", id, err)
	}
	dataStart := r.pos
	headStart := r.pos
	id, size, err := r.element()
	if err != nil || id != idSeekHead || size < 0 {
		t.Fatalf("first segment child = %#x (size %d), %v; want a SeekHead", id, size, err)
	}
	headEnd := r.pos + size

	var position [8]byte
	binary.BigEndian.PutUint64(position[:], uint64(int64(len(whole.data))-dataStart))
	seek := []byte{0x53, 0xAB, 0x84, 0x11, 0x4D, 0x9B, 0x74, 0x53, 0xAC, 0x88}
	seek = append(seek, position[:]...)
	stub := append([]byte{0x11, 0x4D, 0x9B, 0x74, 0x80 | byte(len(seek)+3), 0x4D, 0xBB, 0x80 | byte(len(seek))}, seek...)
	pad := int(headEnd-headStart) - len(stub)
	switch {
	case pad >= 2 && pad-2 <= 126:
		stub = append(stub, 0xEC, 0x80|byte(pad-2))
		stub = append(stub, make([]byte, pad-2)...)
	case pad >= 9:
		var voidSize [8]byte
		binary.BigEndian.PutUint64(voidSize[:], uint64(pad-9))
		voidSize[0] = 0x01
		stub = append(stub, 0xEC)
		stub = append(stub, voidSize[:]...)
		stub = append(stub, make([]byte, pad-9)...)
	default:
		t.Fatalf("original SeekHead is %d bytes, too small for the stub", headEnd-headStart)
	}

	rebuilt := bytes.Clone(whole.data)
	copy(rebuilt[headStart:headEnd], stub)
	rebuilt = append(rebuilt, whole.data[headStart:headEnd]...)

	got, err := Probe(t.Context(), &fixtureSource{data: rebuilt})
	if err != nil {
		t.Fatalf("probe with a nested SeekHead: %v", err)
	}
	if len(got.Tracks()) != len(want.Tracks()) {
		t.Fatalf("tracks = %d, want %d", len(got.Tracks()), len(want.Tracks()))
	}
	if len(got.Cues()) != len(want.Cues()) {
		t.Fatalf("cues = %d, want %d", len(got.Cues()), len(want.Cues()))
	}
	for i, cue := range got.Cues() {
		if cue.ClusterOffset != want.Cues()[i].ClusterOffset {
			t.Fatalf("cue %d offset = %d, want %d", i, cue.ClusterOffset, want.Cues()[i].ClusterOffset)
		}
	}
}
