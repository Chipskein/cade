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
clip vp8.webm 4 5 -c:v libvpx -g 10 -b:v 100k -c:a libvorbis -b:a 48k
clip vp9.webm 4 5 -c:v libvpx-vp9 -g 10 -b:v 60k -c:a libopus -b:a 24k
clip h265-10bit.mp4 4 5 -c:v libx265 -pix_fmt yuv420p10le -x265-params log-level=none:keyint=10:scenecut=0:info=0 -tag:v hvc1 -c:a aac -b:a 24k
clip av1.webm 4 5 -c:v libsvtav1 -preset 12 -g 10 -c:a libopus -b:a 24k 2>/dev/null
# One key picture in 42 s, as in what browsers record.
clip sparse.mp4 14 2 -c:v libx264 -x264-params keyint=9999:scenecut=0 -c:a aac -b:a 16k

# As a phone held upright records: turned only by its container.
ffmpeg -v error -y -display_rotation:v:0 270 -i h264.mp4 -c copy -map_metadata -1 -fflags +bitexact rotated.mp4
