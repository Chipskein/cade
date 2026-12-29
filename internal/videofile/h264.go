package videofile

import (
	"image"
	"time"

	"github.com/gen2brain/h264/avc"
)

type h264Pictures struct{ video *avc.Video }

func openH264(run samples) (pictures, error) {
	video, err := avc.NewVideo(run)
	if err != nil {
		return nil, err
	}
	video.Decoder.Threads, video.Decoder.SizeLimit = decoderThreads, maxPicturePixels
	return h264Pictures{video}, nil
}

func (p h264Pictures) next() (picture, time.Duration, error) {
	decoded, at, err := p.video.Next()
	if err != nil {
		return nil, 0, err
	}
	return h264Picture{decoded}, at, nil
}

type h264Picture struct{ decoded *avc.Picture }

func (p h264Picture) toRGBA() *image.RGBA {
	converted := image.NewRGBA(image.Rect(0, 0, p.decoded.CropW, p.decoded.CropH))
	p.decoded.ToRGBA(converted)
	return converted
}

func (p h264Picture) release() { p.decoded.Release() }
