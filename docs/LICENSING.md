# Licensing

**English** · [Português](LICENSING.pt-BR.md)

Review of cade's license and of what goes into the `cade` binary, done for [#10](https://github.com/Chipskein/cade/issues/10) on 2026-09-28. This is an engineering review, not legal advice.

## Decision

cade moves from the **GPLv2** to the **GPLv3 or later** (SPDX `GPL-3.0-or-later`), starting with v0.1.0. v0.0.0 stays under the GPLv2 for whoever received it.

- **Nothing forces the move:** every component in the binary is under a permissive license and works with either version.
- **The GPLv2 is closing doors the roadmap needs:** it is incompatible with Apache-2.0 and with (A)GPLv3 code. The PDF search in the roadmap had to pick an extraction library, and good candidates were Apache-2.0 (pdfium) or AGPL-3.0 (MuPDF); #108 ended up writing its own, [spfdtextextractor](https://github.com/chipskein/spfdtextextractor), under the GPLv3 or later. Many Go libraries are Apache-2.0 as well.
- **The move is possible now:** every commit comes from the project's owner (including the Copilot agent's commits in the owner's own PRs). There are no outside contributors to ask; with them, the change would need each one's consent.
- **"or later"** follows the FSF's recommended notice. The old `LICENSE` held the GPLv2 text with no version notice, which left open whether it was "only" or "or later"; the SPDX identifier now removes that doubt.

## Current state before the change

- `LICENSE` had the GPLv2 text (June 1991), no notice in the sources, and `THIRD_PARTY_NOTICES.md` and the CHANGELOG said "GPLv2".
- The release archive (`go tool mage dist`) ships `LICENSE` and `THIRD_PARTY_NOTICES.md` next to the binary.

## What is in the binary

Taken from `go version -m bin/cade`, from `go.mod` and from the cgo `LDFLAGS` of `internal/llm/llamacpp`.

| Component | License | GPLv2 | GPLv3 |
|---|---|---|---|
| Go standard library and runtime | BSD-3-Clause | yes | yes |
| llama.cpp and ggml (`b11195`) | MIT | yes | yes |
| Libraries vendored by llama.cpp in `mtmd` and `vendor-hash` (stb_image, miniaudio, xxHash, rotate-bits, sha1, sha256, sheredom/subprocess) | MIT, MIT-0, BSD-2-Clause, public domain, Unlicense | yes | yes |
| mattn/go-sqlite3 v1.14.52 | MIT | yes | yes |
| SQLite 3.53.4, inside the sqlite3mc amalgamation | public domain | yes | yes |
| SQLite3 Multiple Ciphers 2.5.1, in place of the SQLite bundled with go-sqlite3 (#111) | MIT | yes | yes |
| Code compiled into sqlite3mc (AEGIS, SHA-2, Argon2, BLAKE2, fastpbkdf2, AES, ChaCha20-Poly1305, SHA-1, MD5) | MIT, BSD-3-Clause, CC0-1.0 or Apache-2.0 (used under CC0), public domain | yes | yes |
| sqlite-vec via sqlite-vec-go-bindings v0.1.6 | MIT or Apache-2.0, used under MIT | yes, under MIT only | yes, under either |
| klauspost/compress v1.20.2 (`snappy`, `s2`, `gzip`, `flate`, `zstd`) | BSD-3-Clause | yes | yes |
| andybalholm/brotli v1.2.6 | MIT | yes | yes |
| chipskein/spfdtextextractor v0.1.0, the PDF reader (#108) | GPL-3.0-or-later | no | yes |
| pion/opus v0.2.0, the Opus decoder (#59) | MIT, parts BSD-2-Clause and BSD-3-Clause | yes | yes |
| jfreymuth/oggvorbis v1.0.6 and jfreymuth/vorbis (#59) | MIT | yes | yes |
| gen2brain/aac v0.2.1, the AAC decoder of m4a (#59) | MIT | yes | yes |
| gen2brain/demux v0.1.2, the MP4 and Matroska reader of videos (#60) | MIT | yes | yes |
| gen2brain/h264 v0.1.3 and gen2brain/h265 v0.3.4, video decoders (#60) | MIT | yes | yes |
| gen2brain/vpx v0.4.1, the VP8 and VP9 decoder (#60) | BSD-3-Clause | yes | yes |
| gen2brain/gav1d v0.4.1, the AV1 decoder (#60) | BSD-2-Clause | yes | yes |
| miniaudio, vendored by llama.cpp, for wav, mp3 and flac (#59) | public domain or MIT-0 | yes | yes |
| golang.org/x/image v0.46.0 (`webp`, `draw`, `ccitt`) | BSD-3-Clause | yes | yes |
| golang.org/x/term v0.46.0 | BSD-3-Clause | yes | yes |

The vendored llama.cpp libraries were not listed in `THIRD_PARTY_NOTICES.md` before this review; they are now, with the texts that require a notice.

SQLite3 Multiple Ciphers came in on 2026-10-13 for the encrypted database (#111), after #57 compared it with SQLCipher. Both are compatible; sqlite3mc was chosen partly because SQLCipher needs OpenSSL (Apache-2.0) on Linux and Windows, which a GPLv2 binary could not link and which adds another library to every build. `go tool mage` builds it from the release amalgamation, checked against its SHA-256 (`internal/devtasks/sqlite3mc.go`).

### Decoding videos (#60)

Three ways were compared before writing any code. All of them are compatible with the GPLv3, so the license did not decide:

| | Pure Go (chosen) | The system's ffmpeg | libav* through cgo |
|---|---|---|---|
| License | MIT and BSD, linked | none on cade: another process | LGPL-2.1-or-later or GPL, by how it is built, linked |
| Formats | mp4, mov, mkv, webm; H.264, H.265, VP8, VP9, AV1 | nearly all | the ones built in |
| Linux, macOS, Windows | the same, nothing to install | the user installs it; versions vary | one FFmpeg build per system |
| Network code | none | has it, to be kept off | can be left out |

- **The check that decided:** about 6,100 pictures of 23 videos in the five codecs, eight of them public samples, came out equal byte for byte to ffmpeg's; about 2,400 damaged files caused no panic and no hang.
- **Patents:** H.264 and H.265 are covered by patents in some countries, and a copyright license does not grant them; the authors of the decoders say so. The same holds for FFmpeg. VP8, VP9 and AV1 come with a patent grant from their authors.

## Outside the binary

| Item | License | Why it does not affect cade's license |
|---|---|---|
| Mage v1.17.2 | Apache-2.0 | a `tool` dependency: it builds cade and is never linked into it (`internal/buildinfo` already skips it) |
| Models (nomic-embed-text-v2-moe, Qwen3.5-2B and its `mmproj`) | Apache-2.0 | data downloaded apart by `go tool mage models`, never shipped with cade |
| Speech model (Qwen3-ASR-1.7B and its `mmproj`, #59) | Apache-2.0 | data downloaded apart by `go tool mage speechModels`, never shipped with cade |
| Face models (YuNet, MIT; SFace, Apache-2.0; both from the OpenCV Zoo, #23) | MIT, Apache-2.0 | data downloaded apart by `go tool mage faceModels`, never shipped with cade |
| NASA photos in `testdata/faces` (#23) | public domain | test data, with each source in `testdata/faces/cases.json`; not in the binary; NASA does not endorse cade |
| FLEURS clips in `testdata/audio` (#59) | CC BY 4.0 | test data, attributed in `testdata/README.md`; not in the binary |
| Qwen2.5-3B-Instruct (old default) | Qwen Research License, non-commercial | no longer downloaded; a config pointing at it runs under that license |
| NVIDIA CUDA runtime and cuBLAS | proprietary | only the local CUDA build links them; see the exceptions |

## Restrictions and exceptions

- **CUDA builds are not distributed.** Releases are CPU only. Neither the GPLv2 nor the GPLv3 clearly treats the CUDA libraries as system libraries, so shipping a CUDA binary would need an explicit linking exception from the copyright holder first. Building it locally is fine: the GPL only sets conditions on distribution.
- **GPL-2.0-only code can no longer come in.** It cannot be combined with the GPLv3. "GPL-2.0-or-later" code still can.
- **sqlite-vec** stays under MIT; its Apache-2.0 option is now also available, but changes nothing.
- **Models are separate works** and keep their own licenses; a new default model must be checked on its card and in the GGUF's `general.license`, as in phase 18.
- **SFace's page does not say which photos it was trained on.** The paper names CASIA-WebFace, VGGFace2 and MS-Celeb-1M, sets of photos of public people gathered from the web, some of them withdrawn since by their authors. The Apache-2.0 license of the file does not speak of them. cade ships neither the file nor the photos; whoever downloads it should know.

## Checking a new dependency

A module or library linked into cade must be compatible with `GPL-3.0-or-later`:

- **Yes:** MIT, MIT-0, BSD, ISC, zlib, Apache-2.0, MPL-2.0, public domain / Unlicense / CC0, LGPL (2.1 or later, 3), GPL-2.0-or-later, GPL-3.0. AGPL-3.0 is allowed too (GPLv3 §13), but that part keeps its network clause.
- **No:** GPL-2.0-only, EPL-1.0, CDDL, SSPL, proprietary, non-commercial or "Commons Clause" terms.

Then add it to `THIRD_PARTY_NOTICES.md` with its license text; `internal/buildinfo` fails when `go.mod` gains a module the file does not name.
