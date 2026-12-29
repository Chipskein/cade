package event

import (
	"slices"
	"strings"
	"time"
)

// VideoStatus is whether a file event's video could be read (#60).
type VideoStatus string

const (
	// VideoNone: not a video, or video is off.
	VideoNone VideoStatus = ""
	// VideoRead: the event's text holds what was described and transcribed so
	// far; FramesStatus and the event's Audio say what is left.
	VideoRead VideoStatus = "read"
	// VideoUnreadable: did not open or is above a limit; tried again only when
	// the file changes.
	VideoUnreadable VideoStatus = "unreadable"
)

// VideoFrame is a picture of a video, as an image with its description. The
// store keeps its text as representations of the Image, as for an image file;
// the event keeps the instant and the hash.
type VideoFrame struct {
	At    time.Duration
	Image Image
}

// Video is the video part of a file event's metadata. What is said in it is
// the event's Audio, keyed by the hash of the whole file.
type Video struct {
	SHA256   string
	Status   VideoStatus
	Duration time.Duration
	// FramesStatus is CaptionNone while images are off.
	FramesStatus CaptionStatus
	Frames       []VideoFrame
	// PartStarts is when each part of the event's text starts (VideoText).
	PartStarts []time.Duration
}

// Video metadata keys, as stored. VideoSHA256Key and VideoStatusKey are
// exported for the store to find a copy of a video.
const (
	VideoSHA256Key       = "video_sha256"
	VideoStatusKey       = "video_status"
	keyVideoDuration     = "video_duration_ms"
	keyVideoFramesStatus = "video_frames_status"
	keyVideoPartStarts   = "video_part_starts_ms"
)

// videoFrames numbers each picture by its instant in milliseconds.
var videoFrames = imageList{listKey: "video_frames", textKeyPrefix: "video_frame_text_"}

// Metadata is the stored form of v, merged into a file's metadata.
func (v Video) Metadata() Metadata {
	images := make([]numberedImage, len(v.Frames))
	for index, frame := range v.Frames {
		images[index] = numberedImage{number: int(frame.At.Milliseconds()), image: frame.Image}
	}
	metadata := videoFrames.metadata(images)
	metadata[VideoSHA256Key], metadata[VideoStatusKey] = v.SHA256, string(v.Status)
	metadata[keyVideoDuration], metadata[keyVideoFramesStatus] = milliseconds(v.Duration), string(v.FramesStatus)
	metadata[keyVideoPartStarts] = encodePartStarts(v.PartStarts)
	return metadata
}

// Video reads e's metadata as a video; Status is VideoNone for a file that is
// not one. A stored event's frames have no text.
func (e Event) Video() Video {
	m := e.Metadata
	video := Video{SHA256: m[VideoSHA256Key], Status: VideoStatus(m[VideoStatusKey]), Duration: parseMilliseconds(m[keyVideoDuration]),
		FramesStatus: CaptionStatus(m[keyVideoFramesStatus]), PartStarts: parsePartStarts(m[keyVideoPartStarts])}
	for _, one := range videoFrames.read(m) {
		video.Frames = append(video.Frames, VideoFrame{At: time.Duration(one.number) * time.Millisecond, Image: one.image})
	}
	return video
}

// videoPart is a stretch of a video's text.
type videoPart struct {
	start time.Duration
	text  string
}

// VideoText is what a video adds to its event's text: what each picture shows
// and what is said, in the order of the video, divided by TranscriptSeparator.
// starts is when each part starts, for Video.PartStarts.
//
//	text, starts := event.VideoText(video.Frames, speech)
func VideoText(frames []VideoFrame, speech Audio) (text string, starts []time.Duration) {
	parts := append(frameParts(frames), speechParts(speech)...)
	slices.SortStableFunc(parts, func(a, b videoPart) int { return int(a.start - b.start) })
	texts := make([]string, len(parts))
	for index, part := range parts {
		texts[index] = part.text
		starts = append(starts, part.start)
	}
	return strings.Join(texts, TranscriptSeparator), starts
}

func frameParts(frames []VideoFrame) []videoPart {
	var parts []videoPart
	for _, frame := range frames {
		// A separator the model wrote would shift every later instant.
		if text := strings.ReplaceAll(frame.Image.SearchableText(), TranscriptSeparator, " "); text != "" {
			parts = append(parts, videoPart{start: frame.At, text: text})
		}
	}
	return parts
}

func speechParts(speech Audio) []videoPart {
	if speech.Status != AudioTranscribed {
		return nil
	}
	var parts []videoPart
	for index, text := range strings.Split(speech.Transcript, TranscriptSeparator) {
		if text != "" && index < len(speech.PartStarts) {
			parts = append(parts, videoPart{start: speech.PartStarts[index], text: audioTextLabel + text})
		}
	}
	return parts
}
