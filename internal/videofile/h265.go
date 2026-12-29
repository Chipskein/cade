package videofile

import (
	"time"

	"github.com/gen2brain/h265/hevc"
)

type h265Pictures struct{ video *hevc.Video }

func openH265(run samples) (pictures, error) {
	video, err := hevc.NewVideo(run)
	if err != nil {
		return nil, err
	}
	video.Decoder.Threads(decoderThreads)
	video.Decoder.FrameThreads(decoderThreads)
	video.Decoder.FrameSizeLimit(maxPicturePixels)
	return h265Pictures{video}, nil
}

func (p h265Pictures) next() (picture, time.Duration, error) {
	decoded, at, err := p.video.Next()
	if err != nil {
		return nil, 0, err
	}
	return h265Picture(decoded), at, nil
}

// h265Picture keeps the visible part: the coded one is padded to whole blocks.
func h265Picture(decoded *hevc.Picture) picture {
	luma, blue, red := decoded.Y, decoded.Cb, decoded.Cr
	if len(decoded.Y16) > 0 {
		luma, blue, red = narrowed(decoded.Y16, decoded.BitDepth), narrowed(decoded.Cb16, decoded.BitDepthC), narrowed(decoded.Cr16, decoded.BitDepthC)
	}
	halfX, halfY := chromaLayout(decoded.ChromaFormat).halves()
	chromaLeft, chromaTop := decoded.CropX, decoded.CropY
	if halfX {
		chromaLeft /= 2
	}
	if halfY {
		chromaTop /= 2
	}
	return planesPicture{giveBack: decoded.Release, planes: planes{width: decoded.CropW, height: decoded.CropH,
		luma:       cropped(luma, decoded.StrideY, decoded.CropX, decoded.CropY),
		blue:       cropped(blue, decoded.StrideC, chromaLeft, chromaTop),
		red:        cropped(red, decoded.StrideC, chromaLeft, chromaTop),
		lumaStride: decoded.StrideY, chromaStride: decoded.StrideC, halfX: halfX, halfY: halfY,
		fullRange: decoded.FullRange, colors: matrixOf(int(decoded.ColorMatrix), decoded.CropH)}}
}

func cropped(plane []byte, stride, left, top int) []byte {
	if len(plane) == 0 {
		return nil
	}
	return plane[top*stride+left:]
}
