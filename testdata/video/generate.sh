#!/bin/sh
# Writes the recorded meeting of #60: three invented screens of 30 s and two
# clips of the FLEURS test set (google/fleurs, CC-BY-4.0; see
# testdata/README.md). Usage:
#
#   testdata/video/generate.sh FLEURS_DIR FONT.ttf MONO.ttf
#
# FLEURS_DIR holds pt_br/clips, extracted from test.tar.gz; the Liberation
# fonts drew the file in the repository.
set -eu
clips=$1/pt_br/clips font=$2 mono=$3
out=$(dirname "$0")
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

screen() { # output, background, filters
	ffmpeg -v error -y -f lavfi -i "color=c=$2:s=1280x720:r=5:d=30" -vf "$3" -c:v libx264 -qp 0 "$work/$1"
}

text() { # font, size, color, x, y, words
	printf "drawtext=fontfile=%s:fontsize=%s:fontcolor=%s:x=%s:y=%s:text='%s'" "$@"
}

bar() { # x, height, label
	printf 'drawbox=x=%s:y=%s:w=160:h=%s:color=0x2f6fb7:t=fill,%s' "$1" "$((600 - $2))" "$2" "$(text "$font" 32 black "$1" 620 "$3")"
}

screen sales.mp4 white "$(text "$font" 48 black 80 50 'Vendas por região, 3º trimestre'),$(bar 160 180 'Norte 120'),$(bar 480 420 'Sul 340'),$(bar 800 280 'Nordeste 210')"
screen terminal.mp4 0x101418 "$(text "$mono" 28 0xd0d0d0 40 60 '$ rsync -a relatorios/ backup\:/dados'),$(text "$mono" 28 0xd0d0d0 40 120 'sending incremental file list'),$(text "$mono" 28 0xff6060 40 180 'rsync\: write failed\: No space left on device (28)')"
screen steps.mp4 0xf4ecd8 "$(text "$font" 48 black 80 60 'Próximos passos'),$(text "$font" 36 black 100 200 '1. Contratar designer até 15 de outubro'),$(text "$font" 36 black 100 280 '2. Trocar o fornecedor de crachás'),$(text "$font" 36 black 100 360 '3. Alugar a sala de treinamento')"

for name in sales terminal steps; do echo "file '$work/$name.mp4'" >>"$work/list"; done
ffmpeg -v error -y -f concat -safe 0 -i "$work/list" -i "$clips/11092468598135920426.wav" -i "$clips/1207555791623612760.wav" \
	-filter_complex '[1:a]aresample=44100,adelay=4000[first];[2:a]aresample=44100,adelay=64000[second];[first][second]amix=inputs=2:duration=longest:normalize=0,apad=whole_dur=90[sound]' \
	-map 0:v -map '[sound]' -t 90 -c:v libx264 -crf 30 -g 50 -threads 1 -pix_fmt yuv420p -c:a aac -b:a 48k \
	-map_metadata -1 -fflags +bitexact -flags:v +bitexact -flags:a +bitexact "$out/reuniao.mp4"
