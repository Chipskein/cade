<p align="center">
  <img src="../assets/cade2.png" alt="cade mascot: a Go gopher filing folders" width="200">
</p>

# Configuration reference

`cade init` writes `~/.config/cade/config.json` (on macOS, `~/Library/Application Support/cade/config.json`; on Windows, `%APPDATA%\cade\config.json`; `cade --config FILE` picks another). You can use
[`config.example.json`](../config.example.json) as a full reference.

| Field | Purpose |
|---|---|
| `database_path` | Path to the SQLite database. |
| `ingest.redact` | Mask recognized secrets in event text (default `true`). File globs and URL parameter removal always apply. |
| `ingest.names_from_email` | Keep on each commit the name its author's e-mail spells (`fernanda.rocha@…` for `F. Rocha`), so `ask` finds the person in git and in messages (default `false`). A new kind of personal data, so off until you turn it on; the next `cade ingest git` fills the stored commits, and turning it off deletes the names on the next one. See [PRIVACY](../PRIVACY.md). |
| `ingest.max_image_bytes` | Images larger than this are not described (default 20 MiB); they keep their name only, like other binaries. |
| `ingest.max_images_per_run` | New images described per `ingest` (default 50, ~20 min on a 6-core CPU); the rest wait for the next runs. |
| `ingest.max_pdf_bytes` | PDFs larger than this are not read (default 64 MiB); they keep their name only and are marked unreadable. |
| `ingest.max_pdf_pages` | PDFs with more pages than this are not read (default 500), like the ones above. |
| `ingest.max_audio_bytes` | Audios larger than this are not transcribed (default 256 MiB); they keep their name only and are marked unreadable. |
| `ingest.max_audio_minutes` | Audios longer than this are not transcribed (default 180), like the ones above. The length is what decodes, not what the file declares. |
| `ingest.max_audios_per_run` | New audios transcribed per `ingest` (default 20); the rest wait for the next runs. |
| `ingest.max_video_bytes` | Videos larger than this are not read (default 8 GiB); they keep their name only and are marked unreadable. |
| `ingest.max_video_minutes` | Videos longer than this are not read (default 180), like the ones above. |
| `ingest.video_frames_per_minute` | At most this many pictures described per minute of video (default 2). A screen that does not change gives fewer. |
| `ingest.max_frames_per_video` | At most this many pictures described per video (default 60), so a long one gives fewer per minute. |
| `ingest.max_videos_per_run` | New videos read per `ingest` (default 5); the rest wait for the next runs. |
| `ingest.max_face_images_per_run` | Photos searched for faces per `ingest` (default 500); the rest wait for the next runs. |
| `ingest.background.threads` | CPU threads for every model in `ingest start` and `ingest --gentle` runs (default `2`; `0` = physical cores). |
| `ingest.background.gpu_layers` | GPU layers for every model in those runs (default `-1` = all); `0` keeps the GPU free. |
| `ingest.background.busy_percent` | Share of the time the models may work in those runs (default `50`, from `1` to `100`); they rest after each call, which is what limits the GPU. |
| `ingest.background.max_images_per_run` | Replaces `ingest.max_images_per_run` in those runs (default `500`). |
| `ingest.background.max_audios_per_run` | Replaces `ingest.max_audios_per_run` in those runs (default `200`). |
| `ingest.background.max_videos_per_run` | Replaces `ingest.max_videos_per_run` in those runs (default `50`). |
| `ingest.background.max_face_images_per_run` | Replaces `ingest.max_face_images_per_run` in those runs (default `5000`). |
| `ingest.retention.max_age_days` | Optional per-source age limit in days; empty by default. Example: `{ "teams": 365 }`. Applied after each source ingestion. |
| `ingest.retention.max_age_days.git` | Set a positive age in days for git; `0` disables retention. |
| `ingest.retention.max_age_days.browser` | Set a positive age in days for browser; `0` disables retention. |
| `ingest.retention.max_age_days.file` | Set a positive age in days for file; `0` disables retention. |
| `ingest.retention.max_age_days.teams` | Set a positive age in days for Teams; `0` disables retention. |
| `embedding.model_path` | GGUF model path for embeddings. |
| `embedding.context_tokens` | Embedding context/token limit. |
| `embedding.threads` | CPU threads for embeddings (`0` = physical cores). |
| `embedding.gpu_layers` | GPU layers for embeddings (`-1` = all; default `-1`, `0` on macOS, where Metal is untested). |
| `embedding.query_prefix` | Prefix used for query embeddings. |
| `embedding.document_prefix` | Prefix used for document embeddings. |
| `generation.model_path` | GGUF model path for generation. |
| `generation.context_tokens` | Generation context/token limit. |
| `generation.threads` | CPU threads for generation (`0` = physical cores). |
| `generation.gpu_layers` | GPU layers for generation (`-1` = all; default `-1`, `0` on macOS, where Metal is untested). |
| `vision.projector_path` | Vision projector (mmproj GGUF) of the generation model; loaded only by `ingest` to describe images. |
| `vision.context_tokens` | Generation context while describing an image (default 2048: a 1024 px image, the prompt and the description). |
| `audio.model_path` | GGUF path of the speech model; loaded only by `ingest` and `reindex --transcripts`. |
| `audio.projector_path` | Audio projector (mmproj GGUF) released with the speech model. |
| `audio.context_tokens` | Context of the speech model (default 1024: up to 30 s of audio and what was said). |
| `audio.threads` | CPU threads for the speech model (`0` = physical cores). |
| `audio.gpu_layers` | GPU layers for the speech model (`-1` = all; default `-1`, `0` on macOS, where Metal is untested). |
| `faces.detector_path` | YuNet ONNX file, which finds the faces; only `ingest` loads it, on the CPU. |
| `faces.recognizer_path` | SFace ONNX file, which turns each face into the numbers that are compared; likewise. |
| `daemon.idle_minutes` | Minutes without an `ask` after which `cade daemon` ends and frees its memory (default `10`; `0` = only on `cade daemon stop`). |
| `sync.sources` | Sources whose events `cade sync` sends to your other computers, such as `["git", "file"]` (default none: nothing is sent until you choose). |
| `sync.faces` | Also syncs the faces found in your photos and the names you gave them (default `false`). Both computers need it on, and `"file"` in `sync.sources`. |
| `sync.computer_name` | How your other computers show this one (default: the system's host name). |
| `retrieval.top_k` | Number of events considered as evidence. |
| `retrieval.max_distance` | Relevance cutoff for unfiltered questions. |
| `retrieval.max_best_distance` | Required best hit quality for answers. |
| `retrieval.max_answer_tokens` | Maximum answer size in tokens. |
| `retrieval.mode` | Retrieval mode (`hybrid`, `vector`, or `lexical`). |
| `retrieval.max_filtered_events` | Limit for per-event ranking in filtered queries. |
| `sources.git_repositories` | Repositories used by `ingest git`. |
| `sources.git_authors` | Restrict ingestion to selected authors. |
| `sources.git_identities` | Identities treated as "you". |
| `sources.browser_histories` | Browser history files used by `ingest browser`. |
| `sources.teams_indexeddb_dirs` | Teams IndexedDB directories used by `ingest teams`. |
| `sources.whatsapp_backups` | `msgstore.db` files of WhatsApp for Android, already decrypted, used by `ingest whatsapp-backup` (see [WhatsApp from Android](#whatsapp-from-android-experimental)). |
| `sources.indexeddb_schema_dir` | Folder of the IndexedDB schemas, one `<name>.json` each, generated by `cade schema-discover` and editable by hand (default `~/.config/cade/idb-schemas`). |
| `sources.indexeddb_dirs` | IndexedDB directories each schema reads, by schema name, e.g. `{"whatsapp": ["~/.floorp/<profile>/storage/default/https+++web.whatsapp.com/idb"]}`; `ingest <name>` uses them. |
| `sources.request_cache_urls` | The only URLs read from the browsers' HTTP cache and Cache API, as named patterns, e.g. `{"discord-messages": ["https://discord.com/api/v*/channels/*/messages*"]}`; `*` matches any run of characters, and the origin is literal. Empty (the default) reads nothing from those caches. |
| `sources.storage_origins` | The only origins read from localStorage and the Origin Private File System (OPFS), e.g. `["https://chatgpt.com"]`, as `scheme://host[:port]`. Empty (the default) reads nothing from those storages. |
| `sources.directories` | Folders used by `ingest file`. |
| `sources.ignored_dir_names` | Folder names ignored by file ingestion. |
| `sources.ignored_file_globs` | File name patterns skipped by file ingestion; overrides the full default list when set. |
| `sources.max_file_bytes` | Max file size to ingest text from. |
| `sources.images` | Describe png, jpeg and webp files of `sources.directories` with the local vision model (default `false`; `cade init` asks). |
| `sources.pdfs` | Read the text of PDF files of `sources.directories` (default `false`; `cade init` asks). Scanned pages are described only with `sources.images` also on, and wait until then. |
| `sources.audio` | Transcribe the audio files (wav, mp3, flac, ogg, opus, m4a) of `sources.directories` with the local speech model (default `false`; `cade init` asks). |
| `sources.video` | Read the videos (mp4, m4v, mov, mkv, webm) of `sources.directories` (default `false`; `cade init` asks). Their pictures also need `sources.images`, and their speech `sources.audio`; with both off, the config is rejected. |
| `sources.faces` | Find the faces in the image files of `sources.directories`, so you can say who they are (default `false`; needs `sources.images`). This keeps biometric data of the people in your photos: see [PRIVACY.md](../PRIVACY.md). |
| `ui.language` | Interface language (`auto`, `pt`, `en`). |
| `ui.date_order` | Date parsing order for numeric dates. |
| `tasks.task_url_patterns` | Regexes used to detect task links. |

## Task links

`cade tasks` reports **PR opened** when local history shows a visit to the PR creation page; offline, it cannot tell whether the PR was approved or merged. To recognize a project-specific tracker such as Proj4me, add a pattern:

```json
"task_url_patterns": ["proj4\\.me/projects/(\\d+)/tasks/(\\d+)"]
```

## File ingestion behavior

**What is read:** valid UTF-8 text (no NUL bytes) up to `sources.max_file_bytes` (default 256 KiB). Larger files are still recorded without content. Images (png, jpeg, webp) with `sources.images` on get a description from the local vision model in place of raw text.

**PDFs:** with `sources.pdfs` on, the text of each page of a PDF, whatever its size up to `ingest.max_pdf_bytes` and `ingest.max_pdf_pages`. A page with almost no text and one image covering most of it counts as scanned: with `sources.images` also on, that image goes to the vision model, under the same `ingest.max_images_per_run`; with it off, the page waits, and is described once images are turned on. Encrypted or corrupt PDFs, those above the limits and scans in JBIG2 or JPEG 2000 keep what could be read, and never stop an `ingest`. A PDF stored by its name before PDFs were on is read on the next run. Turning PDFs off keeps what was read; `cade forget` removes it.

**Audios:** with `sources.audio` on, what is said in each wav, mp3, flac, ogg, opus or m4a file, transcribed by the speech model that `go tool mage speechModels` downloads (in Portuguese, English and other languages, recognized by themselves). `ask` cites the file and the instant ("meeting.m4a, 12:40"), which is where the part of up to 30 s with the answer starts. The file is decoded whole before the model loads: one that is corrupt, or above `ingest.max_audio_bytes` or `ingest.max_audio_minutes`, keeps its name only and never stops an `ingest`. Each audio is transcribed once, and a moved or copied one reuses the transcript; past `ingest.max_audios_per_run`, the others wait for the next runs. An audio stored by its name before audio was on is transcribed on the next run. After changing the model, `cade reindex --transcripts` transcribes the stored ones again. Turning audio off keeps what was transcribed; `cade forget` removes it. See [PRIVACY](../PRIVACY.md#audios) before turning it on for recordings with other people.

**Videos:** with `sources.video` on, what a video shows and what is said in it. `sources.images` turns on the pictures and `sources.audio` the speech; turning the other on later completes the stored videos on the next run. `ask` cites the file and the instant ("meeting.mp4, 3:15"). Files with H.264, H.265, VP8, VP9 or AV1 are read without installing anything. Every 10 seconds a picture is looked at, one that repeats the last is dropped, and the ones that change the most are described, up to `ingest.video_frames_per_minute` and `ingest.max_frames_per_video`. They do not count towards `ingest.max_images_per_run`. A file that is corrupt or above a limit keeps its name only and never stops an `ingest`. A moved or copied video reuses what was read. `cade reindex --captions` and `--transcripts` also redo the videos after a change of model. Turning video off keeps what was read; `cade forget` removes it.

**Faces:** with `sources.faces` on, each `ingest` searches the image files for faces after reading them, with the two models that `go tool mage faceModels` downloads (39 MB). Nobody is named automatically: `cade faces name "Ana" photo.jpg` says who a face is, and `cade faces review` shows faces that look like people you named, for you to confirm or reject. Then `ask` finds the photos where a person you named appears. Only image files are searched, not Teams pictures, videos or PDF pages, and very small faces in a group photo may be missed. Turning it off keeps what was found; `cade faces forget` deletes it all.

**What is ignored:**
- Non-UTF-8 files and files containing NUL bytes (binaries).
- Directories whose name is in `sources.ignored_dir_names` (default: `.git`, `node_modules`, `vendor`, `__pycache__`, `.venv`, `target`) — the whole subtree is skipped.
- Files matching `sources.ignored_file_globs` (default: `.env*`, `*.pem`, `*.key`, `id_rsa*`, `id_ed25519*`, `*.p12`, `*.pfx`, `credentials*`, `.netrc`, `.npmrc`, `.pypirc`, `.git-credentials`). Setting this field replaces the entire default list.

**Chunks:** text is split into 1,200-character pieces with 120-character overlap so a sentence cut at a boundary is whole in one of them. Each chunk gets its own embedding vector.

**Change detection:** cade stores a content hash per file. An unchanged file is skipped on the next run; a changed file replaces the previous entry. A file removed from the directory is marked as deleted and no longer appears in results.

## How search works

`cade ask` runs a **hybrid search**: vector similarity (embedding against chunks) and keyword (BM25/FTS5) are run independently, then merged by **reciprocal rank fusion** — each event's score is `Σ 1/(60 + rank)` across both lists, so the top of neither drowns the other. The mode can be changed with `retrieval.mode` (`hybrid`, `vector`, or `lexical`).

Vector search scans all chunks linearly (no approximate index). On a 6-core CPU this costs ~114 ms at 100 k events (unfiltered; see [`bench/baseline-cpu.txt`](../bench/baseline-cpu.txt)). A date or source filter reduces it proportionally. Detailed measurements in [BENCHMARKS.md](BENCHMARKS.md).

## Disk space

Vectors are most of the database. sqlite-vec stores them in blocks of 1,024 positions and never reuses a deleted one, so `cade forget`, updated events and migrations leave empty positions that the search still reads. `cade doctor` warns once 20% of them are empty; `cade compact` then rewrites the blocks with only the live vectors and shrinks the file. It loads no model and keeps the same results, but needs free disk for a copy of the vectors (~3 KB per chunk) while it runs. `cade reindex` leaves the blocks full and compacts the file by itself. Measurements in [BENCHMARKS.md](BENCHMARKS.md#vector-compaction-65).

## Image description cost

With `sources.images` on, each image costs about 1.8 s on an RTX 3060 and 21 s on a 6-core CPU: a folder of 1,000 screenshots takes ~30 min on a GPU and ~6 h on a CPU, spread over runs by `ingest.max_images_per_run`. Measurements in [BENCHMARKS.md](BENCHMARKS.md).

## Teams source *(experimental)*

- Depends on the internal IndexedDB format the Teams web client writes to a Chromium profile — the format can change without notice.
- Only sees what the client has cached. A conversation you never opened has no messages here.
- Messages deleted at the source after ingestion remain in cade until `cade forget`.
- Ingests only chat messages — not calendar events or call history.

Point `sources.teams_indexeddb_dirs` at the IndexedDB directory of your Teams profile: a `*.indexeddb.leveldb` directory in Chromium (e.g. `~/.config/teams-for-linux/Partitions/teams-4-linux/IndexedDB/https_teams.cloud.microsoft_0.indexeddb.leveldb`) or the `idb` directory of the Teams origin in Firefox and Floorp (e.g. `~/.floorp/<profile>/storage/default/https+++teams.microsoft.com/idb`). On Windows, `cade init` also offers the new Teams desktop app, whose WebView2 profile keeps the same IndexedDB (`~/AppData/Local/Packages/MSTeams_8wekyb3d8bbwe/LocalCache/Microsoft/MSTeams/EBWebView/WV2Profile_tfw/IndexedDB/…`); this path is not yet checked on a real machine (#54).

## Other applications through IndexedDB schemas *(experimental)*

Apps that keep their data in the browser's IndexedDB can be ingested without code of their own. The local model writes a **schema** once per app: a JSON file saying which store holds the messages and where each field comes from. Ingestion reads with the schema and never runs the model. Chromium profiles (`*.indexeddb.leveldb`) and Firefox and Floorp profiles (`storage/default/<origin>/idb`) are both read.

A schema names the browser storage it reads (`records.kind`). cade reads IndexedDB (`indexeddb`), localStorage (`local_storage`), the Origin Private File System (`opfs`), the HTTP cache (`http_cache`) and the Cache API (`cache_api`). The commands find which storage a directory holds by its layout.

**Request caches (HTTP cache and Cache API).** Some apps keep no messages in IndexedDB, but the browser caches the API responses that carry them: Discord's last messages of each channel you opened, for instance, until the browser evicts them. A request cache holds the responses of every site, so cade reads only the URLs you name in `sources.request_cache_urls`; with none, it reads nothing from these caches. Each name is what a schema's `records.container` selects, whatever ids the URL carries; the body must be JSON (gzip, deflate, br and zstd are decoded).

| Storage | Chromium and Electron apps | Firefox and Floorp |
|---|---|---|
| HTTP cache | `Cache/Cache_Data` (e.g. `~/.config/discord/Cache/Cache_Data`) | `cache2` in the profile's cache directory (e.g. `~/.cache/floorp/<profile>/cache2`) |
| Cache API | `Service Worker/CacheStorage/<origin hash>` | `storage/default/<origin>/cache` |

For Discord, with the reviewed schema in `testdata/idb-schemas/discord.json` copied to `sources.indexeddb_schema_dir`:

```json
"request_cache_urls": {
  "discord-messages": [
    "https://discord.com/api/v*/channels/*/messages*",
    "https://discordapp.com/api/v*/channels/*/messages*"
  ]
},
"indexeddb_dirs": {"discord": ["~/.config/discord/Cache/Cache_Data"]}
```

Then `cade ingest discord`. Only what is still in the cache is read: the channels you opened, until the browser drops them; a message in a response cached twice is one event.

**Site storages (localStorage and OPFS).** Sites keep state in localStorage and in the Origin Private File System. A profile's localStorage holds every site, session tokens among them, so cade reads only the origins you name in `sources.storage_origins` (`scheme://host[:port]`); with none, it reads nothing from these storages, and a configured directory of another origin is an error naming it. Each localStorage item is a record whose `records.container` is the item's key, its value a tree when it is JSON and a string otherwise. Each OPFS file is a record whose `namespace_prefix` is matched against its directory and whose container is its name; only JSON files under 16 MiB decode (a SQLite database in OPFS, as Notion keeps, is not read).

| Storage | Chromium and Electron apps | Firefox and Floorp |
|---|---|---|
| localStorage | `Local Storage/leveldb` (every origin of the profile) | `storage/default/<origin>/ls` |
| OPFS | `File System/<number>`, the number the `File System/Origins` database gives the origin; other storage buckets (`WebStorage/<id>/FileSystem`) are not read | `storage/default/<origin>/fs` |

A partitioned origin (a site inside another, `^partitionKey=` in Firefox) or one in a Firefox container is never read. For ChatGPT's unsent drafts, the only messages a survey of everyday apps found in these storages (2026-10), with the reviewed schema in `testdata/idb-schemas/chatgpt-drafts.json` copied to `sources.indexeddb_schema_dir`:

```json
"storage_origins": ["https://chatgpt.com"],
"indexeddb_dirs": {"chatgpt-drafts": ["~/.floorp/<profile>/storage/default/https+++chatgpt.com/ls"]}
```

1. `cade schema-discover --name whatsapp <directory>` reads the directory, asks the model (two short questions, under a grammar that only allows paths that exist) and saves `whatsapp.json` in `sources.indexeddb_schema_dir`. `--print` only shows it; `--force` replaces a saved one; `--source` names the events' source when it differs from the name.
2. Add the directory to `sources.indexeddb_dirs` (the command prints the line) and run `cade ingest whatsapp`. Each saved schema is a source of that name; one named like a built-in source (`teams`, `git`…) is ignored.
3. Review the schema: a small model's draft often reads a field from the wrong path. On the Teams sample it picked the right store, ids, sender and times but no condition for system messages; on WhatsApp Web it read the conversation from an encryption key id. Edit the file by hand; it is checked when loaded.

**Schema format** (`version` 2, `target` `message/1`):

| Key | Meaning |
|---|---|
| `records` | `kind` is the storage (`indexeddb`, `local_storage`, `opfs`, `http_cache`, `cache_api`); `namespace_prefix` and `container` select the records (in IndexedDB, the start of the database name and the object store; in localStorage, nothing and the item's key; in OPFS, the file's directory and name; in the request caches, the cache name, empty in the HTTP cache, and the `sources.request_cache_urls` name); `each`, when set, the items inside each record that are messages (`$.messageMap.<id>`), whose paths may then read the record with `^`. |
| `require` | Conditions an item must meet: `in` / `not_in` (values of the text at `path`), `kind_not` (`object`, `undefined`…; a missing value is `undefined`). |
| `fields` | `message_id`, `conversation_id`, `sent_at` (required); `sender`, `sender_id`, `conversation`, `text`, `sent_by_me`, `revision`. |
| field `paths` | Read in order; the first with a value wins. |
| field `split` | `separator` and `index`: keep one part of a composite value (`false_<chat>_<id>`). A flag also reads a part equal to `true`. |
| field `transform` | Text: `trim`, `html_text`. Time: `unix_ms`, `unix_s`, `iso8601`; a JavaScript `Date` needs none. |
| field `lookup` | Read `values` (first with a value) from the record at another `namespace_prefix` and `container`, of the same storage, whose `match` equals the item's `key_path`, or the value of another field (`key_field`, one level). |
| field `default`, `required` | The value when nothing else has one; `required` drops the item when the field stays empty. |

Schemas saved as `version` 1 (before `kind`) still work unedited: they are read as `indexeddb`, with `database_prefix` and `store` in place of `namespace_prefix` and `container`, and a replacement writes them as version 2.

Paths use the notation `cade teams-schema` prints: `$` the record or item, `.key`, `[]` list items, `{}` map values, `<>` set members, and `.<id>` / `.<text>` for keys that are data (they match every such key). A message's UID is the source, the conversation id and the message id, so the same message read twice stays one event.

With `each`, a path starting with `^` reads the record holding the item instead of the item (`^.title`), for what only the record has: ChatGPT keeps each message's id and text inside the conversation and the conversation's id, title and time only on the conversation. `^` is refused without `each`, in `each` itself and in a lookup's `match` and `values`; `schema-discover` offers the record's single values this way. For ChatGPT's conversations in Chrome, with the reviewed schema in `testdata/idb-schemas/chatgpt.json` copied to `sources.indexeddb_schema_dir`:

```json
"indexeddb_dirs": {"chatgpt": ["~/.config/google-chrome/Default/IndexedDB/https_chatgpt.com_0.indexeddb.leveldb"]}
```

ChatGPT stores no time and no author per message, so every message takes its conversation's last update as its time and has no sender.

**When the app changes.** Apps change how they store data without notice. A schema made by `schema-discover` keeps a fingerprint: the paths it reads with their types, no values.

- `cade schema-check [NAME…]` compares each schema with its directories now and lists the paths that disappeared or changed type. It exits with an error while a change is unresolved, so it can run on a timer; `ingest` only reads and points to it when nothing maps.
- `cade schema-check --update` regenerates what changed. The model also reads the current schema and the change. The new schema replaces the current one only if it maps at least as many messages and keeps the UID of at least 90% of them; the current one goes to `history/<name>.<revision>.json`. Otherwise it is saved as `<name>.candidate.json` for review, and ingest never reads it.
- `--rekey` also accepts a schema that changes the messages' identity (the app moved the id field): the indexed messages get their new UID, after a `cade.db.before-rekey-<date>` copy. A forgotten message stays forgotten.
- `cade schema-discover --rollback --name NAME` brings back the previous revision.

`idb-discover` and `idb-check`, the names from when schemas read only IndexedDB, still run the same commands.

Events already indexed are never deleted by a schema change. A newer revision that reads a message differently replaces it on the next ingest if the app still has it; a message gone from the app's cache keeps what the older revision read.

**Limits.** WhatsApp Web encrypts message bodies in IndexedDB, so its messages are indexed by metadata only (who, which chat, when, whether you sent it); the Android database fills in their text (next section). Message filters by person and direction in `ask` work only for Teams for now.

## WhatsApp from Android *(experimental)*

WhatsApp for Android keeps every message in `msgstore.db`, and backs it up encrypted as `msgstore.db.crypt15`. cade reads only the decrypted database: decrypt the backup yourself with the 64-digit key the app shows when you turn on end-to-end encrypted backups (for example with [wa-crypt-tools](https://github.com/ElDavoo/wa-crypt-tools): `wadecrypt <key> msgstore.db.crypt15 msgstore.db`). cade never decrypts, and never asks for or keeps the key.

```json
"whatsapp_backups": ["~/whatsapp/msgstore.db"]
```

`cade ingest whatsapp-backup [FILE…]` reads a copy of each file; the file itself is never opened by SQLite. Its events have the source `whatsapp`, the same as the WhatsApp Web schema's:

- **Messages WhatsApp Web already indexed** (by metadata only) are found by their message id, which both clients share, in the same chat. Each keeps its event and gets the text: no second event. A later `ingest whatsapp` does not erase the text, and importing the same file again changes nothing.
- **Other messages** become new events, with the id WhatsApp Web would give them, so the Web reading them later finds them stored (the rebuilt id matched the Web's for 95% of a real database's messages).
- **What enters:** text, photos, videos, audio, documents, stickers, contacts, locations and polls, with their caption when there is one and the attachment's file name. System notices, calls and deleted messages stay out.
- **Names:** `msgstore.db` has no contact names (they live in `wa.db`). Group names come from the database; people's names from the events WhatsApp Web already indexed; anyone else is `desconhecido`.

Run `ingest whatsapp` before the first `ingest whatsapp-backup`, so the messages the Web has are completed instead of keyed anew. A large history takes long the first time: every message text is embedded.

## Database encryption

Off by default ([#111](https://github.com/Chipskein/cade/issues/111)). Disk encryption stays the main protection; an encrypted database adds the copies of your home directory that leave the machine (backups, sync). What it covers and what it does not is in [PRIVACY](../PRIVACY.md#encryption); the cost, in [BENCHMARKS](BENCHMARKS.md#encrypted-database-111).

```sh
cade encrypt   # asks to confirm (--yes in scripts); prints the recovery key
cade doctor    # "encryption": where the key is, and copies still in plain text
cade decrypt   # back to plain text; removes the key from the vault
```

- **The key:** `cade encrypt` makes a random key and keeps it in the system's vault, then reads it back before touching the database. Where there is no vault, the key is a passphrase (12 characters or more).

| System | Where the key lives |
|---|---|
| Linux with systemd 256 or later | `systemd-creds --user`, sealed in `cade.db.key.cred` next to the database; adds ~0.8 s to every command |
| macOS | the login Keychain, item `cade-database` |
| Windows | DPAPI, sealed in `cade.db.key.dpapi` next to the database |
| FreeBSD, older Linux | a passphrase: `CADE_DB_PASSPHRASE`, or typed at the terminal |

- **Recovery key:** `cade encrypt` prints it once, in groups of five characters. Keep it off the machine (a password manager, paper). On a machine whose vault lacks the key (a reinstall, a new TPM, a copy restored elsewhere), set `CADE_DB_RECOVERY_KEY` to it; a typo fails on its checksum. Without the key and the recovery key the database does not open, and the sources it came from may have expired.
- **Where the key is looked for**, in order: `CADE_DB_RECOVERY_KEY`, `CADE_DB_PASSPHRASE`, the vault, a passphrase typed at the terminal. When none has it, the error lists every place. A plain database is opened as before, without looking.
- **Scheduled ingestion:** the systemd timer reads `systemd-creds` without a graphical session. With a passphrase, put `CADE_DB_PASSPHRASE` in the service's environment (`systemctl --user edit cade-ingest.service`), since the timer has no terminal to type it on.
- **Copies:** `cade encrypt` and `cade decrypt` take a full copy first (`cade.db.before-encrypt-*`, encrypted; `cade.db.before-decrypt-*`, plain), need free space for two copies of the database, and hold the ingestion lock while they run. Copies from before `cade encrypt` stay in plain text: it lists them, `cade doctor` warns while any is left, and `cade forget --backups` deletes them.
- **Before the first ingestion,** `cade encrypt` creates the database already encrypted, so nothing is ever written in plain text.

## Several computers

`cade sync` joins what your computers keep ([#124](https://github.com/Chipskein/cade/issues/124)). Afterwards each database answers `ask` by itself, with the others turned off. What leaves the machine, and what protects it on the way, is in [PRIVACY](../PRIVACY.md#several-computers); the cost is in [BENCHMARKS](BENCHMARKS.md#syncing-computers-124).

First choose, in the `config.json` of **each** computer, the sources it sends. With none, it only receives:

```json
{ "sync": { "sources": ["git", "file"], "computer_name": "notebook" } }
```

Then use whichever way fits:

| When | Command |
|---|---|
| the other computer answers SSH | `cade sync ssh user@desktop` |
| both are on the same local network | `cade sync lan` |
| they never meet | `cade sync pack` and `cade sync unpack`, with a file |

All three send only what changed since the last sync. If one is cut short, what arrived is kept, and running it again goes on from there. `ssh` and `lan` go both ways at once; a package goes one way. A sync and an `ingest` do not run at the same time on a computer: whichever comes second stops and says so.

### Through SSH

```sh
cade sync ssh user@desktop
cade sync ssh user@desktop --remote-command '~/.local/bin/cade'   # when cade is not in the PATH of an SSH session
```

- **It runs your `ssh`,** with your `~/.ssh/config`, keys and `known_hosts`, and calls `cade sync answer` on the other side. Only the other computer needs an SSH server.
- **To allow a key to sync and nothing else,** put this in the `~/.ssh/authorized_keys` of the computer that answers, in one line: `restrict,command="/home/you/.local/bin/cade sync answer" ssh-ed25519 AAAA…`
- **With the other database encrypted,** its vault is tried first. If the vault does not open in an SSH session, cade asks for the recovery key here and sends it inside the SSH connection.

### On the local network

```sh
# once, to pair
cade sync lan pair                    # on one: shows its addresses and a code, good for 5 minutes
cade sync lan pair 192.168.0.10       # on the other: asks for the code

# to sync
cade sync lan listen                  # on one: answers the paired computers until Ctrl-C
cade sync lan desktop                 # on the other: the name of the one that is listening
cade sync lan desktop --at 192.168.0.23   # when its address changed
cade sync lan unpair desktop
```

- **Port 47124/TCP,** or the one in `--port`. A firewall on the computer that listens has to allow it; Windows asks on the first time.
- **Addresses only, by number:** names are not resolved, and an address outside the local network is refused.

### With a file

```sh
cade sync key                   # on one: shows the key of the packages, created on first use
cade sync key --enter           # on the other, once: types that key
cade sync pack changes.cade     # writes the encrypted file
cade sync unpack changes.cade   # on the other computer
```

- **The first package holds everything** in `sync.sources`. After one comes back from the other computer, `--to NAME` packs only what that computer lacks.
- **A damaged file, or one made with another key, is refused whole.** Unpacking the same file twice changes nothing.

### After a sync

- **A file from another computer** appears with that computer's name: `notebook:/home/you/notes.md`. The same path on two computers is two events. Ingestion never marks another computer's files as deleted.
- **The same commit or message on both** is one event. A commit keeps the repository path of the computer it was first stored from.
- **Vectors come along** when both use the same embedding model. Otherwise they are computed here at the end; `cade sync embed` goes on if that is interrupted. On the computer that answers, it runs in the background and writes to `ingest.log`.
- **`cade sync status`** lists the computers, when each last synced and what this one sends. `cade doctor` shows it too.
- **`--full`** (`ssh` and `lan`) asks the other side for everything again.
- **Forgetting:** `cade forget --uid`, `--match` and `--person` reach the other computers on their next sync. `cade forget SOURCE` is for this computer only, unless you add `--everywhere` ([PRIVACY](../PRIVACY.md#forgetting-on-every-computer)).
- **Faces** go only with `sync.faces` on in both computers and `"file"` in `sync.sources`. When the two name a face differently, the latest answer stays. `cade faces forget` is for this computer only.
- **A newer cade** on the other side is refused before anything is stored: update this one.
- **A database copied from another computer** has that one's identity, and the two refuse to sync. On the computer that received the copy, run `cade sync new-identity NAME`, with the name of the original: the files in it become that computer's, the faces found in them are deleted here, and the next `cade ingest file` reads this one's.

## Keeping the models loaded for `ask`

Each `cade ask` loads both models and frees them at the end. `cade daemon` keeps them loaded between questions:

```sh
cade daemon start    # loads both models in the background and returns when ready
cade daemon status   # pid, since when, how many questions; `cade doctor` shows it too
cade daemon stop     # ends it and frees the memory
cade daemon run      # the same without leaving the terminal
```

- **When it pays off:** on a GPU, where it cuts 59–78% of the time to the first token and holds ~2.2 GB of GPU memory ([BENCHMARKS](BENCHMARKS.md#ask-with-the-models-kept-loaded-109)). On a CPU it saves almost nothing.
- **Opt-in:** nothing starts it but you. It ends after `daemon.idle_minutes` without a question (default 10).
- **The answers do not change:** `ask` opens the database, searches and prints as before, and only the model calls go to the daemon. Each question starts from an empty model memory.
- **One question at a time:** a second `ask` waits for the first.
- **After changing** the models, their settings or cade's version, `ask` warns, ignores the daemon and loads its own models, until you restart it.
- **Memory for `ingest`:** it loads its own models, daemon or not. On a small GPU, run `cade daemon stop` first.
- **Files:** the lock, the log and the socket (`daemon.lock`, `daemon.log`, `daemon.sock`) are in `~/.local/state/cade` (or under `$XDG_STATE_HOME`). Windows uses a named pipe instead of the socket.

## JSON output for AI agents

To use cade with an AI agent (Claude Code, Codex), let it run the commands with `--json`. The document goes to stdout; warnings and progress go to stderr, so read stdout alone. An empty result is `[]`. The codes in the JSON do not change with the interface language. No setup is needed.

Read [PRIVACY](../PRIVACY.md#json-output-and-ai-agents) first: what an agent in the cloud reads leaves your computer.

### `cade timeline --json`

```sh
cade timeline --json ontem
cade timeline --json --source git 2026-09-01 2026-09-07
cade timeline --json --around UID --window 4h
```

An array, oldest first, of one reference per event: `uid`, `source`, `occurred_at`, `locator` (`repository@hash`, URL, path or message link) and `summary`. `--source`, `--all-authors` and `--window` work as in the text output. With `--around`, the event asked about has `"anchor": true`.

### `cade tasks --json`

```sh
cade tasks --json hoje
cade tasks --json --all 2026-09-01 2026-09-07
```

An array of tasks: `key`, `title`, `status` (`pr_aberto`, `em_andamento`), `involvement` (`sua`, `consultada`, `citada_por_outros`), `prs` (`ref`, `title`, `opened_at`, `link`: `exata` or `provavel`) and `evidence`, the references of its events. Without `--all`, tasks only other people mentioned are left out. The counts the text output prints for those and for events without a task are not in the JSON.

### `cade ask --json --no-answer`

```sh
cade ask --json --no-answer "what did I read about sqlite?"
cade ask --json --no-answer --no-filters --from 2026-09-01 "database migration"
```

Retrieves the evidence and stops: `answer.text` is empty, `cited` is false and `found` says whether there is evidence. Each item has `excerpt`, the part of the event that matched (bytes `excerpt_start` to `excerpt_end` of its text); untrusted evidence has none. The generation model is only loaded when reading the question needs it; `--no-filters` never does. Questions that list events or report tasks answer as with `--json` alone. `--no-answer` without `--json` is an error.

## Background ingestion

A long ingestion (a first run, a folder of thousands of images) can run for hours without holding a terminal or the whole machine:

```sh
cade ingest start all   # detaches; keeps going after the terminal closes
cade ingest status      # stage, progress, ETA, log path
cade ingest pause       # freezes it: no CPU or GPU work, models kept in memory
cade ingest resume      # continues a paused run, or runs the last unfinished one again
cade ingest stop        # ends it and frees the memory; what it stored so far stays
```

- **Progress:** the running ingestion records its stage and progress line in `~/.local/state/cade/ingest-state.json` (or under `$XDG_STATE_HOME`) about once a second; `status` reads it from any terminal, and `cade doctor` shows when the last one ran and how it ended. Background runs write their output to `ingest.log` in the same folder.
- **ETA:** image descriptions and the `file` and `git` sources show an ETA, from how long the recent items took; `browser` and `teams` cannot count their events up front and show the rate instead.
- **Pause or stop:** `pause` freezes the process (SIGSTOP): it uses no CPU or GPU, but its models stay in memory (~2.5 GB of VRAM with the defaults), and `resume` continues it at once. `stop` ends it (SIGTERM, like Ctrl-C) and frees the memory; `resume` then runs it again, skipping stored events and described images without touching the models, so it picks up where it was. On Windows, which has no signals (#54), `pause` suspends the process's threads, `stop` leaves a stop request the run sees within half a second and waits up to 30 s for it to end before ending it outright, and `--gentle` uses background mode (low CPU, I/O and memory priority); the state lives in `%LOCALAPPDATA%\cade\state`.
- **One at a time:** while an ingestion is running or paused, starting another one (`cade ingest …` or `start`) is refused with its pid. An interrupted or failed one does not block new runs, so a timer never stops ingesting because of an old failure.

### How the limits work

`ingest start` and `ingest --gentle` apply `ingest.background`, in four layers:

| Layer | Setting | What it limits | What it does not |
|---|---|---|---|
| Threads | `threads` (2) | CPU cores llama.cpp uses; other programs keep the rest | GPU work |
| GPU layers | `gpu_layers` (-1) | how much of each model runs on the GPU: `0` keeps the GPU free and runs on the CPU | the GPU's load while it works |
| Rest between calls | `busy_percent` (50) | the share of time the models work: after each embedding or image, the run waits in proportion to how long the work took (at 50, 2 s of work, 2 s of rest), so the average CPU/GPU load, power and heat follow that share | the peak power during each piece of work |
| Priority | none | CPU (nice 19) and disk (idle class): any other program comes first | the GPU, which has no priority between processes |

The rest is the only lever cade has on the GPU. With images, each description is ~1.7 s of GPU work on an RTX 3060, so at 50 % the GPU alternates ~1.7 s at full power and ~1.7 s idle; the average power roughly halves and the temperature settles lower, since the cooler has the idle time to catch up. Embeddings are milliseconds each, so their bursts are too short to heat anything.

**A hard power or temperature cap** is set on the GPU itself, not by cade: it needs root and applies to every program using the GPU.

```sh
nvidia-smi -q -d POWER            # default and minimum power limit
sudo nvidia-smi -pl 110           # cap at 110 W until reboot (an RTX 3060 defaults to 170 W)
sudo nvidia-smi -lgc 300,1500     # or cap the core clock (MHz)
sudo nvidia-smi -rgc              # undo the clock cap
```

A power cap costs little speed: GPUs lose much less performance than power near the top of their range. Combined with `busy_percent`, it keeps both the peak and the average down.

## Scheduled ingestion

> **Chrome purges visits older than ~90 days and the Teams client only caches what you have opened — if you skip a run, that window closes for good.**

`~/.config/systemd/user/cade-ingest.service`:

```ini
[Unit]
Description=cade ingest

[Service]
Type=oneshot
ExecStart=%h/.local/bin/cade ingest --gentle all
```

`~/.config/systemd/user/cade-ingest.timer`:

```ini
[Unit]
Description=Run cade ingest daily

[Timer]
OnCalendar=daily
Persistent=true

[Install]
WantedBy=timers.target
```

```sh
systemctl --user enable --now cade-ingest.timer
```

Or with crontab:

```cron
0 8 * * * ~/.local/bin/cade ingest --gentle all
```

`--gentle` keeps a scheduled run from slowing down whatever you are doing when it fires; drop it to ingest at full speed. Do not use `ingest start` in a timer: it detaches at once, and systemd would take the run as finished.
