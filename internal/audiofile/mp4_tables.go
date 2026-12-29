package audiofile

import (
	"encoding/binary"
	"fmt"
	"slices"
)

// An m4a file is an MP4 container: boxes inside boxes, each with its size and
// a four-letter name. The sound is one AAC track, cut in access units whose
// places are spread over a few tables (ISO/IEC 14496-12 and 14496-14).
const (
	boxHeaderBytes = 8
	// boxNameAt is where a box's name follows its size.
	boxNameAt = 4
	// A size of 1 means a 64-bit size after the name, and 0 the rest of the
	// file.
	boxSizeIs64Bit = 1
	boxSizeIsRest  = 0
	// versionBytes is the version and flags that open most tables.
	versionBytes = 4
)

// box is one MP4 box without its header.
type box struct {
	name    string
	content []byte
}

// boxesIn lists the boxes of raw, stopping at the first that does not fit: a
// file cut short keeps those before the cut.
func boxesIn(raw []byte) []box {
	var boxes []box
	for len(raw) >= boxHeaderBytes {
		header, size := boxHeaderBytes, uint64(binary.BigEndian.Uint32(raw))
		switch {
		case size == boxSizeIsRest:
			size = uint64(len(raw))
		case size == boxSizeIs64Bit && len(raw) >= 2*boxHeaderBytes:
			header, size = 2*boxHeaderBytes, binary.BigEndian.Uint64(raw[boxHeaderBytes:])
		}
		if size < uint64(header) || size > uint64(len(raw)) {
			return boxes
		}
		boxes = append(boxes, box{name: string(raw[boxNameAt:boxHeaderBytes]), content: raw[header:size]})
		raw = raw[size:]
	}
	return boxes
}

// childAt follows names down from raw to the first box at that path, or nil.
func childAt(raw []byte, names ...string) []byte {
	for _, name := range names {
		found := false
		for _, candidate := range boxesIn(raw) {
			if candidate.name == name {
				raw, found = candidate.content, true
				break
			}
		}
		if !found {
			return nil
		}
	}
	return raw
}

// The tables of a track say where its access units are: stsz how long each
// is, stsc how many each chunk holds, stco or co64 where each chunk starts.
const (
	// wordBytes and longBytes are the two sizes of number in the tables.
	wordBytes = 4
	longBytes = 8
	// chunkRunWords: first chunk, units per chunk, description.
	chunkRunWords = 3
)

// words reads the big-endian numbers of a table, past its version.
func words(table []byte) []uint32 {
	if len(table) < versionBytes {
		return nil
	}
	table = table[versionBytes:]
	values := make([]uint32, len(table)/wordBytes)
	for index := range values {
		values[index] = binary.BigEndian.Uint32(table[index*wordBytes:])
	}
	return values
}

// accessUnits lists the units of a track in order, as parts of raw. It ends
// at the first one outside the file, so one cut short keeps what it has.
func accessUnits(raw, table []byte) ([][]byte, error) {
	sizes := unitSizes(words(childAt(table, "stsz")), len(raw))
	runs := chunkRuns(words(childAt(table, "stsc")))
	offsets := chunkOffsets(table)
	if len(sizes) == 0 || len(runs) == 0 || len(offsets) == 0 {
		return nil, fmt.Errorf("MP4 track with %d units, %d chunk runs and %d chunks, expected all of them", len(sizes), len(runs), len(offsets))
	}
	var units [][]byte
	for chunk, offset := range offsets {
		count := min(unitsInChunk(runs, uint32(chunk+1)), len(sizes))
		for _, size := range sizes[:count] {
			if offset > uint64(len(raw)) || uint64(size) > uint64(len(raw))-offset {
				return units, nil
			}
			units = append(units, raw[offset:offset+uint64(size)])
			offset += uint64(size)
		}
		sizes = sizes[count:]
	}
	return units, nil
}

// unitSizes reads stsz: one size for every unit, or a list. A unit takes at
// least a byte, so a file cannot promise more of them than it has bytes.
func unitSizes(table []uint32, fileBytes int) []uint32 {
	const headerWords = 2
	if len(table) < headerWords {
		return nil
	}
	shared, count := table[0], int(table[1])
	if shared == 0 {
		return table[headerWords:min(headerWords+count, len(table))]
	}
	return slices.Repeat([]uint32{shared}, min(count, fileBytes/int(shared)))
}

// chunkRun says that chunks from first on hold units each, until the next run.
type chunkRun struct {
	first uint32
	units int
}

func chunkRuns(table []uint32) []chunkRun {
	if len(table) == 0 {
		return nil
	}
	var runs []chunkRun
	for entry := range slices.Chunk(table[1:], chunkRunWords) {
		if len(entry) == chunkRunWords {
			runs = append(runs, chunkRun{first: entry[0], units: int(entry[1])})
		}
	}
	return runs
}

// unitsInChunk is how many units the chunk numbered chunk, from 1, holds.
func unitsInChunk(runs []chunkRun, chunk uint32) int {
	after, _ := slices.BinarySearchFunc(runs, chunk, func(run chunkRun, chunk uint32) int {
		if run.first <= chunk {
			return -1
		}
		return 1
	})
	if after == 0 {
		return 0
	}
	return runs[after-1].units
}

// chunkOffsets reads stco, or co64 in a file over 4 GiB.
func chunkOffsets(table []byte) []uint64 {
	if short := words(childAt(table, "stco")); len(short) > 0 {
		offsets := make([]uint64, 0, len(short))
		for _, offset := range short[1:] {
			offsets = append(offsets, uint64(offset))
		}
		return offsets
	}
	long := childAt(table, "co64")
	if len(long) < versionBytes+wordBytes {
		return nil
	}
	var offsets []uint64
	for entry := range slices.Chunk(long[versionBytes+wordBytes:], longBytes) {
		if len(entry) == longBytes {
			offsets = append(offsets, binary.BigEndian.Uint64(entry))
		}
	}
	return offsets
}
