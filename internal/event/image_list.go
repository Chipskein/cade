package event

import (
	"fmt"
	"strconv"
	"strings"
)

// imageList is how an event keeps several images, each with a number: the
// scanned pages of a PDF, the pictures of a video. One key lists
// "12=hash;13=hash". The text of each image has a key of its own, not one
// encoded value, because the masks of privacy.Event rewrite every metadata
// value as text; the store drops those (WithoutImageText).
type imageList struct {
	listKey       string
	textKeyPrefix string
}

type numberedImage struct {
	number int
	image  Image
}

const (
	listedImages     = ";"
	listedImage      = "="
	listedText       = "description"
	listedVisible    = "visible"
	listedModel      = "model"
	listedPromptText = "prompt"
)

// imageLists are all there are, for WithoutImageText.
var imageLists = []imageList{pdfPageImages, videoFrames}

func (l imageList) textKey(number int, field string) string {
	return fmt.Sprintf("%s%d_%s", l.textKeyPrefix, number, field)
}

func (l imageList) metadata(images []numberedImage) Metadata {
	metadata := Metadata{}
	pairs := make([]string, len(images))
	for index, one := range images {
		pairs[index] = strconv.Itoa(one.number) + listedImage + one.image.SHA256
		metadata[l.textKey(one.number, listedText)] = one.image.Description
		metadata[l.textKey(one.number, listedVisible)] = one.image.VisibleText
		metadata[l.textKey(one.number, listedModel)] = one.image.Model
		metadata[l.textKey(one.number, listedPromptText)] = strconv.Itoa(one.image.PromptVersion)
	}
	metadata[l.listKey] = strings.Join(pairs, listedImages)
	return metadata
}

// read is nil for an event without the list.
func (l imageList) read(metadata Metadata) []numberedImage {
	listed := metadata[l.listKey]
	if listed == "" {
		return nil
	}
	var images []numberedImage
	for pair := range strings.SplitSeq(listed, listedImages) {
		written, hash, _ := strings.Cut(pair, listedImage)
		if number, err := strconv.Atoi(written); err == nil && hash != "" {
			images = append(images, numberedImage{number: number, image: l.image(metadata, number, hash)})
		}
	}
	return images
}

func (l imageList) image(metadata Metadata, number int, hash string) Image {
	prompt, _ := strconv.Atoi(metadata[l.textKey(number, listedPromptText)])
	return Image{SHA256: hash, Status: CaptionDescribed, Description: metadata[l.textKey(number, listedText)],
		VisibleText: metadata[l.textKey(number, listedVisible)], Model: metadata[l.textKey(number, listedModel)], PromptVersion: prompt}
}

// isListedImageText reports whether key holds the text of a listed image.
func isListedImageText(key string) bool {
	for _, list := range imageLists {
		if strings.HasPrefix(key, list.textKeyPrefix) {
			return true
		}
	}
	return false
}
