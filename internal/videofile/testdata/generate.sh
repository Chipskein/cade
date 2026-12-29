#!/bin/sh
# Writes the video fixtures of this package with ffmpeg: plain colors that
# change at a known instant, so a test can tell which picture it got. Usage:
#
#   internal/videofile/testdata/generate.sh
set -eu
cd "$(dirname "$0")"

# clip OUTPUT SECONDS_PER_COLOR RATE ENCODER_OPTIONS...: red, then green, then
# blue, with a tone.
clip() {
	output=$1 each=$2 rate=$3
	shift 3
	ffmpeg -v error -y \
		-f lavfi -i "color=red:s=160x120:r=$rate:d=$each" \
		-f lavfi -i "color=lime:s=160x120:r=$rate:d=$each" \
		-f lavfi -i "color=blue:s=160x120:r=$rate:d=$each" \
		-f lavfi -i "sine=440:r=48000:d=$((each * 3))" \
		-filter_complex "[0][1][2]concat=n=3,format=yuv420p,setparams=colorspace=smpte170m:color_primaries=smpte170m:color_trc=smpte170m:range=tv[v]" \
		-map "[v]" -map 3 -map_metadata -1 -fflags +bitexact -flags:v +bitexact -flags:a +bitexact "$@" "$output"
}

clip h264.mp4 4 5 -c:v libx264 -x264-params keyint=10:scenecut=0 -c:a aac -b:a 32k
