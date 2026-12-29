package storage

import (
	"context"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/face"
)

// ImageFile is an image and one of the files that hold it.
type ImageFile struct {
	SHA256 string
	Path   string
}

// StoredFace is a face kept from an image (#23). Number counts the faces of
// its image from the left, from 1; Person is the full name the user gave it,
// empty until then.
type StoredFace struct {
	ID     int64
	Image  ImageFile
	Number int
	face.Face
	Person string
}

// SimilarFace is a face and how close it is to the one compared with it.
type SimilarFace struct {
	StoredFace
	Similarity float64
}

// FaceSuggestion is a face that may be Person's, for the user to judge;
// PersonKey is the person's name key.
type FaceSuggestion struct {
	SimilarFace
	PersonKey  string
	PersonName string
}

// FaceVerdict is what the user said of a face and a person.
type FaceVerdict string

const (
	FaceConfirmed FaceVerdict = "confirmed"
	// FaceRejected keeps the same suggestion from coming back.
	FaceRejected FaceVerdict = "rejected"
)

// FaceCounts sums up what is kept.
type FaceCounts struct {
	Images int
	Faces  int
	Named  int
	People int
}

// FaceIndex keeps the faces found in image files and who the user says they
// are (#23). They are biometric data: nothing outside it reads a vector, and
// each goes with its image (PRIVACY, rules 3 and 4).
type FaceIndex interface {
	// ImagesWithoutFaceScan lists the image files still in their folder that
	// were not searched for faces, one file per image.
	ImagesWithoutFaceScan(ctx context.Context) ([]ImageFile, error)
	// SaveFaces keeps the faces model found in the image, from the left, and
	// marks it searched, even without any. An image forgotten meanwhile is
	// left alone.
	SaveFaces(ctx context.Context, sha256, model string, faces []face.Face) error
	// FacesOfImage lists the faces of an image from the left; searched is
	// false when nobody looked for them.
	FacesOfImage(ctx context.Context, sha256 string) (faces []StoredFace, searched bool, err error)
	// SimilarFaces lists the faces closest to the stored face, without it.
	SimilarFaces(ctx context.Context, faceID int64, limit int) ([]SimilarFace, error)
	// SuggestFaces lists the unnamed faces at least minSimilarity close to a
	// confirmed face of a person, closest first and without the rejected
	// ones; an empty personKey means everyone.
	SuggestFaces(ctx context.Context, personKey string, minSimilarity float64) ([]FaceSuggestion, error)
	// JudgeFace records whether the face is of the person called name,
	// created if new. A face has one confirmed person: the last one said.
	JudgeFace(ctx context.Context, faceID int64, name string, verdict FaceVerdict) error
	// PeopleWithFaces lists the full name keys, among people with a
	// confirmed face, that a typed name matches as whole words.
	PeopleWithFaces(ctx context.Context, name string) ([]string, error)
	// EventsShowingPerson lists the events showing an image with a face
	// confirmed as the person's, oldest first.
	EventsShowingPerson(ctx context.Context, personKey string) ([]event.Event, error)
	// ForgetFacesOf deletes the faces confirmed as the person's, returning
	// how many. Their images stay searched, so the faces do not come back.
	ForgetFacesOf(ctx context.Context, personKey string) (int, error)
	// ForgetAllFaces deletes every face, name given to one and search mark.
	ForgetAllFaces(ctx context.Context) (int, error)
	FaceCounts(ctx context.Context) (FaceCounts, error)
}
