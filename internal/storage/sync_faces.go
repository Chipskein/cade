package storage

import (
	"time"

	"github.com/chipskein/cade/internal/face"
)

// SyncedFaces is a photo searched for faces on another computer: the image,
// which model searched it, and what was found.
type SyncedFaces struct {
	ImageSHA256 string
	Model       string
	Faces       []SyncedFace
}

// SyncedFace is a face and everything the user said of it.
type SyncedFace struct {
	face.Face
	Verdicts []SyncedVerdict
}

// SyncedVerdict is what the user said of a face and a person. Of two
// computers, the one that spoke last is right.
type SyncedVerdict struct {
	Person   string
	Verdict  FaceVerdict
	JudgedAt time.Time
}

// ForgottenFace is where a face the user forgot is in its photo: enough to
// erase it, and to not keep it when the photo is searched again.
type ForgottenFace struct {
	ImageSHA256 string
	Box         face.Box
}
