package audiofile

import (
	"encoding/binary"
	"testing"
)

func mp4Box(name string, content []byte) []byte {
	return append(append(binary.BigEndian.AppendUint32(nil, uint32(boxHeaderBytes+len(content))), name...), content...)
}

func table(values ...uint32) []byte {
	encoded := make([]byte, versionBytes)
	for _, value := range values {
		encoded = binary.BigEndian.AppendUint32(encoded, value)
	}
	return encoded
}

func TestBoxesInStopsAtABoxThatDoesNotFit(t *testing.T) {
	raw := append(mp4Box("free", []byte("abc")), 0, 0, 1, 0, 'm', 'd', 'a', 't')
	boxes := boxesIn(raw)
	if len(boxes) != 1 || boxes[0].name != "free" || string(boxes[0].content) != "abc" {
		t.Fatalf("expected only the free box, got %+v", boxes)
	}
}

func TestAccessUnitsFollowsTheChunks(t *testing.T) {
	raw := []byte("..aabbb....cccc")
	tables := append(mp4Box("stsz", table(0, 3, 2, 3, 4)), mp4Box("stsc", table(2, 1, 2, 1, 2, 1, 1))...)
	tables = append(tables, mp4Box("stco", table(2, 2, 11))...)
	units, err := accessUnits(raw, tables)
	if err != nil || len(units) != 3 || string(units[0]) != "aa" || string(units[1]) != "bbb" || string(units[2]) != "cccc" {
		t.Fatalf("expected aa, bbb and cccc, got %q (err %v)", units, err)
	}
}

func TestAccessUnitsOutsideTheFileAreLeftOut(t *testing.T) {
	tables := append(mp4Box("stsz", table(4, 1<<31)), mp4Box("stsc", table(1, 1, 1<<31, 1))...)
	tables = append(tables, mp4Box("stco", table(1, 2))...)
	units, err := accessUnits(make([]byte, 11), tables)
	if err != nil || len(units) != 2 {
		t.Fatalf("expected the 2 units of 4 bytes that fit, got %d (err %v)", len(units), err)
	}
}
