package videofile

import (
	"errors"
	"sort"
	"time"
)

const (
	// sparseGap: past this between two key pictures, what is on the screen
	// changes with no key picture to show it, as in what browsers record; the
	// pictures between are then decoded too, which costs ~30 times more.
	sparseGap = 30 * time.Second
	// sequenceShare bounds that cost to a fraction of the video's length.
	sequenceShare = 2
)

// frameWalk gives the pictures of a track in order. A key picture is decoded
// alone; between two far apart, all of them are.
type frameWalk struct {
	samples samples
	codec   codec
	length  time.Duration
	now     func() time.Time
	keys    []keySample
	// lastKey is the last one shown, so a stretch without a new one is skipped.
	lastKey int
	// sequence decodes from key sequenceKey on.
	sequence    pictures
	sequenceKey int
	spent       time.Duration
	shown       int
	failure     error
	stuck       bool
}

type keySample struct {
	index int
	at    time.Duration
}

const noKey = -1

func newFrameWalk(track samples, known codec, length time.Duration, now func() time.Time) *frameWalk {
	walk := &frameWalk{samples: track, codec: known, length: length, now: now, lastKey: noKey, sequenceKey: noKey}
	for i := range track.Len() {
		if at, key := track.SampleTime(i); key {
			walk.keys = append(walk.keys, keySample{index: i, at: at})
		}
	}
	return walk
}

// frameAt is the picture for target, or false when it is one already given or
// cannot be decoded.
func (w *frameWalk) frameAt(target time.Duration) (Frame, bool) {
	if len(w.keys) == 0 {
		return Frame{}, false
	}
	key := max(sort.Search(len(w.keys), func(i int) bool { return w.keys[i].at > target })-1, 0)
	if w.keyEnd(key)-w.keys[key].at > sparseGap {
		return w.inSequence(key, target)
	}
	if key == w.lastKey {
		return Frame{}, false
	}
	w.lastKey = key
	alone, err := w.open(w.keys[key].index, 1)
	if err != nil {
		return w.failed(err)
	}
	return w.pictureFrom(alone, w.keys[key].at)
}

// keyEnd is when the key picture after key is shown, or the video ends.
func (w *frameWalk) keyEnd(key int) time.Duration {
	if key+1 < len(w.keys) {
		return w.keys[key+1].at
	}
	return w.length
}

func (w *frameWalk) inSequence(key int, target time.Duration) (Frame, bool) {
	if w.spent > w.length/sequenceShare {
		return Frame{}, false
	}
	started := w.now()
	defer func() { w.spent += w.now().Sub(started) }()
	if key != w.sequenceKey {
		if err := w.startSequence(key); err != nil {
			return w.failed(err)
		}
	}
	if w.sequence == nil {
		return Frame{}, false
	}
	frame, found := w.pictureFrom(w.sequence, target)
	if !found {
		w.sequence = nil
	}
	return frame, found
}

func (w *frameWalk) startSequence(key int) (err error) {
	w.sequenceKey, w.sequence = key, nil
	first, end := w.keys[key].index, w.samples.Len()
	if key+1 < len(w.keys) {
		end = w.keys[key+1].index
	}
	w.sequence, err = w.open(first, end-first)
	return err
}

func (w *frameWalk) open(first, count int) (opened pictures, err error) {
	err = guarded(decodeTimeout, func() (err error) {
		opened, err = w.codec.open(run{samples: w.samples, first: first, count: count})
		return err
	})
	if err != nil {
		return nil, err
	}
	return opened, nil
}

// pictureFrom decodes from until the picture shown at target. Each picture has
// its own time limit, so a long stretch is not taken for a stuck decoder.
func (w *frameWalk) pictureFrom(from pictures, target time.Duration) (Frame, bool) {
	for {
		frame, reached, err := decodeNext(from, target)
		if err != nil {
			return w.failed(err)
		}
		if reached {
			w.shown++
			return frame, true
		}
	}
}

func decodeNext(from pictures, target time.Duration) (frame Frame, reached bool, err error) {
	err = guarded(decodeTimeout, func() error {
		decoded, at, err := from.next()
		if err != nil {
			return err
		}
		defer decoded.release()
		if reached = at >= target; reached {
			frame = Frame{At: at, Image: decoded.toRGBA()}
		}
		return nil
	})
	if err != nil {
		return Frame{}, false, err
	}
	return frame, reached, nil
}

func (w *frameWalk) failed(err error) (Frame, bool) {
	w.failure = err
	w.stuck = w.stuck || errors.Is(err, ErrDecoderStuck)
	return Frame{}, false
}

// outcome is the last failure of a video none of whose pictures was read.
func (w *frameWalk) outcome() error {
	if w.shown > 0 {
		return nil
	}
	return w.failure
}
