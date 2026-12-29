#!/bin/sh
# Writes the spoken fixtures of #59 from clips of the FLEURS test set
# (google/fleurs, CC-BY-4.0; see testdata/README.md). Usage:
#
#   testdata/audio/generate.sh FLEURS_DIR
#
# FLEURS_DIR holds pt_br/clips and en_us/clips, extracted from test.tar.gz.
set -eu
fleurs=$1
out=$(dirname "$0")

encode() { # input, output, encoder options
	input=$1 output=$2
	shift 2
	ffmpeg -v error -y -i "$input" -map_metadata -1 -fflags +bitexact -flags:a +bitexact "$@" "$out/$output"
}

encode "$fleurs/pt_br/clips/10812260470371252788.wav" aves.wav -ar 16000 -c:a pcm_s16le
encode "$fleurs/pt_br/clips/15303650918049395662.wav" esqui.m4a -ar 44100 -c:a aac -b:a 64k
encode "$fleurs/en_us/clips/10492135991603561867.wav" water.ogg -ar 48000 -c:a libopus -b:a 32k

# Over 30 s, so what is said at its end belongs to a later part.
list=$(mktemp)
trap 'rm -f "$list"' EXIT
for clip in 13230261475791184258 1830239880893513318 1042003289011443756 17737260257548671107 \
	10197164397713068203 2786302614981736925 163369145011818208 4186976662250569146; do
	echo "file '$fleurs/en_us/clips/$clip.wav'" >>"$list"
done
ffmpeg -v error -y -f concat -safe 0 -i "$list" -map_metadata -1 -fflags +bitexact -flags:a +bitexact \
	-ar 16000 -c:a libmp3lame -b:a 32k "$out/lecture.mp3"
