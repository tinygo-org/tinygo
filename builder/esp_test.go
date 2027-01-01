package builder

import "testing"

func TestSplitESP8266Segments(t *testing.T) {
	const base = uint32(0x40200000)
	ramData := &espImageSegment{addr: 0x3ffe8000, data: []byte{1, 2, 3, 4}}
	ramText := &espImageSegment{addr: 0x40100000, data: []byte{5, 6, 7, 8}}
	flashText := &espImageSegment{addr: base + 0x10000, data: []byte{9, 10, 11, 12}}
	flashRodata := &espImageSegment{addr: base + 0x10004, data: []byte{13, 14, 15, 16}}

	ram, mapped, err := splitESP8266Segments([]*espImageSegment{ramData, ramText, flashRodata, flashText})
	if err != nil {
		t.Fatal(err)
	}
	if len(ram) != 2 || ram[0].addr != ramText.addr || ram[1].addr != ramData.addr {
		t.Fatalf("unexpected RAM segments: %v", ram)
	}
	if len(ram[0].data) != len(ramText.data) || ram[0].data[0] != ramText.data[0] {
		t.Fatalf("unexpected RAM text payload: %v", ram[0].data)
	}
	if len(mapped) != 2 || mapped[0] != flashText || mapped[1] != flashRodata {
		t.Fatalf("unexpected mapped segments: %v", mapped)
	}
	if mapped[0].addr-base != 0x10000 || mapped[1].addr-base != 0x10004 {
		t.Fatalf("unexpected mapped offsets: %#x %#x", mapped[0].addr-base, mapped[1].addr-base)
	}
	if len(mapped[0].data) != 4 || mapped[0].data[0] != 9 || mapped[1].data[0] != 13 {
		t.Fatalf("mapped payload changed")
	}
}

func TestSplitESP8266SegmentsOverlap(t *testing.T) {
	const base = uint32(0x40200000)
	segments := []*espImageSegment{
		{addr: base + 0x10000, data: make([]byte, 8)},
		{addr: base + 0x10004, data: make([]byte, 8)},
	}
	if _, _, err := splitESP8266Segments(segments); err == nil {
		t.Fatal("expected overlap error")
	}
}
