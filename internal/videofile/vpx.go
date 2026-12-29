package videofile

import (
	"io"
	"time"

	"github.com/gen2brain/vpx/vp8"
	"github.com/gen2brain/vpx/vp9"
)

// sampleDecoder decodes one sample into the pictures it shows.
type sampleDecoder func(content []byte) ([]picture, error)

// samplePictures are the pictures of a codec that shows them in decoding
// order, so each takes the time of its sample.
type samplePictures struct {
	run    samples
	decode sampleDecoder
	read   int
	buffer []byte
	ready  []picture
	at     time.Duration
}

func (p *samplePictures) next() (picture, time.Duration, error) {
	for len(p.ready) == 0 {
		if p.read == p.run.Len() {
			return nil, 0, io.EOF
		}
		content, _, err := p.run.SampleData(p.read, p.buffer)
		if err != nil {
			return nil, 0, err
		}
		p.at, _ = p.run.SampleTime(p.read)
		p.buffer = content
		p.read++
		if p.ready, err = p.decode(content); err != nil {
			return nil, 0, err
		}
	}
	shown := p.ready[0]
	p.ready = p.ready[1:]
	return shown, p.at, nil
}

func openVP8(run samples) (pictures, error) {
	decoder := &vp8.Decoder{Threads: decoderThreads, FrameSizeLimit: maxPicturePixels}
	return &samplePictures{run: run, decode: func(content []byte) ([]picture, error) {
		// An empty sample repeats the picture before it.
		if len(content) == 0 {
			return nil, nil
		}
		decoded, err := decoder.DecodeFrame(content)
		if err != nil {
			return nil, err
		}
		return []picture{vp8Picture(decoded)}, nil
	}}, nil
}

func vp8Picture(decoded *vp8.Picture) picture {
	halfX, halfY := chroma420.halves()
	return planesPicture{giveBack: func() {}, planes: planes{width: decoded.Width, height: decoded.Height,
		luma: decoded.Y, blue: decoded.U, red: decoded.V, lumaStride: decoded.YStride, chromaStride: decoded.UVStride,
		halfX: halfX, halfY: halfY, colors: matrixBT601}}
}

func openVP9(run samples) (pictures, error) {
	decoder := &vp9.Decoder{Threads: decoderThreads, FrameSizeLimit: maxPicturePixels}
	return &samplePictures{run: run, decode: func(content []byte) ([]picture, error) {
		if err := decoder.Send(content); err != nil {
			return nil, err
		}
		var shown []picture
		for {
			decoded, err := decoder.Receive()
			if err != nil || decoded == nil {
				return shown, err
			}
			shown = append(shown, vp9Picture(decoded))
		}
	}}, nil
}

// Chroma layouts as the vp9 package names them.
const (
	vp9Layout420 = 420
	vp9Layout422 = 422
	vp9Layout440 = 440
)

var vp9Matrices = map[int]colorMatrix{
	vp9.ColorSpaceBT601: matrixBT601, vp9.ColorSpaceSMPTE170: matrixBT601,
	vp9.ColorSpaceBT709: matrixBT709, vp9.ColorSpaceBT2020: matrixBT2020,
}

func vp9Picture(decoded *vp9.Picture) picture {
	luma, lumaStride := plane8(decoded.Data[0], decoded.Stride[0], decoded.BitDepth)
	blue, chromaStride := plane8(decoded.Data[1], decoded.Stride[1], decoded.BitDepth)
	red, _ := plane8(decoded.Data[2], decoded.Stride[2], decoded.BitDepth)
	colors, stated := vp9Matrices[decoded.ColorSpace]
	if !stated {
		colors = unstatedMatrix(decoded.Height)
	}
	return planesPicture{giveBack: decoded.Release, planes: planes{width: decoded.Width, height: decoded.Height,
		luma: luma, blue: blue, red: red, lumaStride: lumaStride, chromaStride: chromaStride,
		halfX: decoded.Layout == vp9Layout420 || decoded.Layout == vp9Layout422,
		halfY: decoded.Layout == vp9Layout420 || decoded.Layout == vp9Layout440, fullRange: decoded.FullRange, colors: colors}}
}
