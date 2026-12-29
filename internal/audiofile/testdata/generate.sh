#!/bin/sh
# Writes one second of a 440 Hz tone in each compressed format the package
# reads. Needs ffmpeg; the tests only need the files.
set -eu
cd "$(dirname "$0")"

encode() {
	file=$1 rate=$2
	shift 2
	ffmpeg -v error -y -f lavfi -i "sine=frequency=440:sample_rate=$rate:duration=1" -ac 2 -map_metadata -1 -fflags +bitexact "$@" "$file"
}

encode tone.mp3 44100 -c:a libmp3lame -b:a 48k
encode tone.flac 44100 -c:a flac
encode tone.opus 48000 -c:a libopus -b:a 32k
encode tone-voice.opus 48000 -c:a libopus -b:a 12k -application voip
encode tone.ogg 44100 -c:a libvorbis -q:a 1
encode tone.m4a 44100 -c:a aac -b:a 48k
