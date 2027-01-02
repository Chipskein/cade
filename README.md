<p align="center">
  <img src="https://raw.githubusercontent.com/Chipskein/cade/dev/assets/cade2.png" alt="cade mascot: a Go gopher filing folders" width="200">
</p>

# cade

[![CI](https://github.com/Chipskein/cade/actions/workflows/ci.yml/badge.svg?branch=dev)](https://github.com/Chipskein/cade/actions/workflows/ci.yml)
[![coverage](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/Chipskein/cade/badges/coverage.json)](https://github.com/Chipskein/cade/actions/workflows/ci.yml)

**English** · [Português](README.pt-BR.md)

`cade` is a local-first CLI for your personal activity history: git commits, browser history, files, PDFs, images, audio and video recordings and Microsoft Teams messages, queried by period or in natural language. Everything runs on your machine (SQLite + sqlite-vec + llama.cpp), and `cade sync` joins your own computers when you ask it to — see [PRIVACY.md](PRIVACY.md).

## Install

From source (Linux or FreeBSD; Go 1.27+, a C/C++ compiler, `cmake`, `ninja`, `git`; FreeBSD steps in [DEVELOPMENT](docs/DEVELOPMENT.md#building-from-source-freebsd)):

```sh
go tool mage build     # NVIDIA (CUDA Toolkit); `go tool mage cpu` without a GPU
go tool mage models    # downloads the models to ~/.local/share/cade/models
go tool mage speechModels   # optional, 2.5 GB: to transcribe audios (sources.audio)
go tool mage faceModels     # optional, 39 MB: to find people in photos by their faces (sources.faces)
go tool mage install   # installs to ~/.local/bin
```

Prebuilt Linux x86-64 binaries, and experimental macOS Apple Silicon and Windows x86-64 ones, are on the [releases page](https://github.com/Chipskein/cade/releases); macOS and Windows build steps are in [DEVELOPMENT](docs/DEVELOPMENT.md).

Optional: install [`chafa`](https://github.com/hpjansson/chafa) to see a preview of cited images in `cade ask`.

## Platform support

| Source | Linux | FreeBSD | macOS | Windows |
|--------|-------|---------|-------|---------|
| git | ✓ tested | ✓ tested (from source) | experimental (CI only) | experimental (CI only) |
| browser | ✓ tested | ✓ tested (from source) | experimental (CI only) | experimental (CI only) |
| files | ✓ tested | ✓ tested (from source) | experimental (CI only) | experimental (CI only) |
| teams | ✓ tested | ✓ tested (from source) | experimental (CI only) | experimental (CI only) |
| images | ✓ tested | ✓ tested (from source) | experimental (CI only) | experimental (CI only) |
| PDFs | ✓ tested | should work, untested | experimental (CI only) | experimental (CI only) |
| audios | ✓ tested | should work, untested | experimental (CI only) | experimental (CI only) |
| videos | ✓ tested | should work, untested | experimental (CI only) | experimental (CI only) |
| faces in photos | ✓ tested | should work, untested | experimental (CI only) | experimental (CI only) |
| image preview (`chafa`) | ✓ tested | should work (`pkg install chafa`) | should work (Homebrew) | should work (scoop) |
| encrypted database (`cade encrypt`) | ✓ tested (`systemd-creds`, systemd 256+; else a passphrase) | passphrase, untested | Keychain, untested | DPAPI, tested under wine |
| several computers (`cade sync`) | ✓ tested (two databases on one machine) | should work, untested | experimental (CI only) | experimental (CI only) |

Linux x86-64 is the main CI and release target. macOS on Apple Silicon (Metal) has an experimental release archive, built and tested only on GitHub's Macs ([#53](https://github.com/Chipskein/cade/issues/53)). FreeBSD amd64 builds from source, CPU or Vulkan GPU ([#101](https://github.com/Chipskein/cade/issues/101)), with no CI; it was tested on FreeBSD 15.1. Windows x86-64 (CPU, MinGW) has an experimental zip, built and tested only on GitHub's Windows runners and under wine ([#54](https://github.com/Chipskein/cade/issues/54)).

## Examples

```sh
cade init
cade ingest all
cade ingest start all   # long runs: detached, with CPU/GPU limits
cade ingest status      # also: pause, resume, stop
cade timeline yesterday
cade timeline --around UID   # 2h before and after an event (UID from `ask --json`)
cade timeline --json yesterday   # the same events for a script or an AI agent
cade tasks today
cade tasks --json today
cade ask --json --no-answer "database migration"   # the evidence only, for an AI agent to read
cade ask "what did I work on yesterday?"
cade daemon start       # optional: keeps the models loaded, so ask answers sooner on a GPU
cade ask "the report about the database migration"   # with sources.pdfs: cites the file and the page
cade ask "in which recording did we talk about Friday's deploy?"   # with sources.audio: cites the file and the instant
cade ask "which video shows the sales chart?"   # with sources.video: cites the file and the instant
cade faces name "Ana" photo.jpg   # with sources.faces: says whose face it is; `cade faces review` suggests others
cade ask "in which photos does Ana appear?"
cade compact            # after a large forget: returns the deleted vectors' space
cade export > cade.jsonl     # everything cade keeps, one event per line
cade encrypt            # opt-in: encrypts the database, prints the recovery key
cade sync ssh user@desktop   # joins what your two computers keep; also over the local network, or in an encrypted file
```

Any other app that keeps its data in the browser's IndexedDB (Chrome, Firefox, Floorp), without code of its own: the local model writes a schema once, and ingestion reads with it.

```sh
cade schema-discover --name whatsapp ~/.floorp/<profile>/storage/default/https+++web.whatsapp.com/idb
cade ingest whatsapp
cade schema-check --update  # when the app changes how it stores data
```

WhatsApp Web keeps message text encrypted, so it is indexed by metadata only. The database of WhatsApp for Android, once you decrypt its backup, fills in the text and adds the older messages:

```sh
cade ingest whatsapp-backup ~/whatsapp/msgstore.db
```

Finding an image by its text:

```console
$ cade ask "images where the characters say 'help me pay for divorce papers'"
A imagem em que o personagem diz "help me pay for divorce papers" é a [1].

Cited sources:
  [1] [file]    2026-09-08 18:56  /home/chipskein/Downloads/HRrl-KYbIAAINeq.jpg
```

<p align="center">
  <img src="https://raw.githubusercontent.com/Chipskein/cade/dev/assets/ask-images-example.jpg" alt="HRrl-KYbIAAINeq.jpg: a game screenshot with the caption 'help me pay for divorce papers'" width="320">
</p>

Finding an image by what it shows:

```console
$ cade ask "album cover with a blonde woman"
A imagem de capa de álbum com uma mulher loira foi encontrada em um arquivo acessado em 15 de setembro de 2026 [1].

Cited sources:
  [1] [file]    2026-09-15 10:49  /home/chipskein/Downloads/maxresdefault.jpg
```

<p align="center">
  <img src="https://raw.githubusercontent.com/Chipskein/cade/dev/assets/ask-images-album-example.jpg" alt="maxresdefault.jpg: a parody album cover showing a blonde woman" width="320">
</p>

## More information

| | |
|---|---|
| [Configuration](docs/CONFIGURATION.md) | All config fields, file ingestion behavior, how search works, Teams setup, other apps through IndexedDB schemas, database encryption, syncing several computers, background and scheduled ingestion. |
| [Use cases](docs/USECASES.md) | Practical query patterns and workflows. |
| [Architecture](docs/ARCHITECTURE.md) | How the code is organized and how components interact. |
| [Benchmarks](docs/BENCHMARKS.md) | Search latency, retrieval quality, and the cost of describing images, transcribing audios, reading videos, finding faces and syncing computers. |
| [Development](docs/DEVELOPMENT.md) | Build targets, environment variables, CI. |
| [Roadmap](docs/ROADMAP.md) · [Changelog](CHANGELOG.md) | What's planned and what changed. |

Licensed GPL-3.0-or-later ([LICENSE](LICENSE), [third-party notices](THIRD_PARTY_NOTICES.md), [details](docs/LICENSING.md)).
