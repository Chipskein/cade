package videofile

import "github.com/gen2brain/gav1d/av1"

func openAV1(run samples) (pictures, error) {
	decoder := &av1.Decoder{Threads: decoderThreads, FrameThreads: decoderThreads, FrameSizeLimit: maxPicturePixels, SkipFilmGrain: true}
	return &samplePictures{run: run, decode: func(content []byte) ([]picture, error) {
		decoded, err := decoder.DecodeOBUs(content)
		if err != nil {
			return nil, err
		}
		shown := make([]picture, len(decoded))
		for i, one := range decoded {
			shown[i] = av1Picture(one)
		}
		return shown, nil
	}}, nil
}

// av1Layouts are the chroma layouts by the numbers of the av1 package.
var av1Layouts = map[int]chromaLayout{
	av1.LayoutI400: chromaNone, av1.LayoutI420: chroma420, av1.LayoutI422: chroma422, av1.LayoutI444: chroma444,
}

func av1Picture(decoded *av1.Picture) picture {
	luma, lumaStride := plane8(decoded.Data[0], decoded.Stride[0], decoded.BitDepth)
	blue, chromaStride := plane8(decoded.Data[1], decoded.Stride[1], decoded.BitDepth)
	red, _ := plane8(decoded.Data[2], decoded.Stride[2], decoded.BitDepth)
	halfX, halfY := av1Layouts[decoded.Layout].halves()
	return planesPicture{giveBack: decoded.Release, planes: planes{width: decoded.Width, height: decoded.Height,
		luma: luma, blue: blue, red: red, lumaStride: lumaStride, chromaStride: chromaStride, halfX: halfX, halfY: halfY,
		fullRange: decoded.FullRange, colors: matrixOf(decoded.MatrixCoeffs, decoded.Height)}}
}
