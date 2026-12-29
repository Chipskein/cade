package ingest

import "github.com/chipskein/cade/internal/event"

// videoAdvances reports an unchanged video with more of it read than before:
// stored by its name only, or with its pictures or its sound now dealt with,
// and neither lost (#60). Pictures and sound settle in separate runs when one
// of them is turned on later.
func videoAdvances(incoming, stored event.Event) bool {
	if stored.Video().Status == event.VideoNone {
		return true
	}
	if stored.Video().Status == event.VideoUnreadable {
		return false
	}
	hadFrames, hadSpeech := videoTracksSettled(stored)
	if incoming.Video().Status == event.VideoUnreadable {
		return !hadFrames && !hadSpeech
	}
	hasFrames, hasSpeech := videoTracksSettled(incoming)
	keepsBoth := (hasFrames || !hadFrames) && (hasSpeech || !hadSpeech)
	return keepsBoth && (hasFrames != hadFrames || hasSpeech != hadSpeech)
}

func videoTracksSettled(ev event.Event) (frames, speech bool) {
	pictures, sound := ev.Video().FramesStatus, ev.Audio().Status
	return pictures == event.CaptionDescribed || pictures == event.CaptionUnreadable, sound == event.AudioTranscribed || sound == event.AudioUnreadable
}
