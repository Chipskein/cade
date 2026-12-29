package syncdata

import (
	"encoding/binary"
	"math"
	"time"

	"github.com/chipskein/cade/internal/face"
	"github.com/chipskein/cade/internal/storage"
)

// Photo is an image searched for faces, as it crosses.
type Photo struct {
	Image string `json:"image"`
	Model string `json:"model"`
	Faces []Face `json:"faces"`
}

// Face is where a face is, its vector and what the user said of it.
type Face struct {
	Box        Box       `json:"box"`
	Confidence float64   `json:"confidence"`
	Vector     []byte    `json:"vector"`
	Verdicts   []Verdict `json:"verdicts,omitempty"`
}

// Box is in fractions of the image's sides.
type Box struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// Verdict says whether the face is Person's.
type Verdict struct {
	Person   string              `json:"person"`
	Verdict  storage.FaceVerdict `json:"verdict"`
	JudgedAt time.Time           `json:"judged_at"`
}

// GoneFace is a face the user forgot.
type GoneFace struct {
	Image string `json:"image"`
	Box   Box    `json:"box"`
}

const float32Size = 4

// isWhole checks the vectors, which would otherwise break every comparison.
func (p Photo) isWhole() bool {
	for _, found := range p.Faces {
		if len(found.Vector) != face.VectorSize*float32Size {
			return false
		}
		for _, said := range found.Verdicts {
			if said.Person == "" || (said.Verdict != storage.FaceConfirmed && said.Verdict != storage.FaceRejected) {
				return false
			}
		}
	}
	return p.Image != "" && p.Model != ""
}

func photoOf(synced storage.SyncedFaces) Photo {
	photo := Photo{Image: synced.ImageSHA256, Model: synced.Model}
	for _, found := range synced.Faces {
		crossing := Face{Box: Box(found.Box), Confidence: found.Confidence, Vector: encodeVector(found.Vector)}
		for _, said := range found.Verdicts {
			crossing.Verdicts = append(crossing.Verdicts, Verdict(said))
		}
		photo.Faces = append(photo.Faces, crossing)
	}
	return photo
}

func (p Photo) synced() storage.SyncedFaces {
	synced := storage.SyncedFaces{ImageSHA256: p.Image, Model: p.Model}
	for _, found := range p.Faces {
		received := storage.SyncedFace{Face: face.Face{Box: face.Box(found.Box), Confidence: found.Confidence, Vector: decodeVector(found.Vector)}}
		for _, said := range found.Verdicts {
			received.Verdicts = append(received.Verdicts, storage.SyncedVerdict(said))
		}
		synced.Faces = append(synced.Faces, received)
	}
	return synced
}

func encodeVector(vector []float32) []byte {
	encoded := make([]byte, 0, len(vector)*float32Size)
	for _, number := range vector {
		encoded = binary.LittleEndian.AppendUint32(encoded, math.Float32bits(number))
	}
	return encoded
}

func decodeVector(encoded []byte) []float32 {
	vector := make([]float32, len(encoded)/float32Size)
	for i := range vector {
		vector[i] = math.Float32frombits(binary.LittleEndian.Uint32(encoded[i*float32Size:]))
	}
	return vector
}
