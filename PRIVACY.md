<p align="center">
  <img src="https://raw.githubusercontent.com/Chipskein/cade/dev/assets/cade2.png" alt="cade mascot: a Go gopher filing folders" width="200">
</p>

# Privacy

**English** · [Português](PRIVACY.pt-BR.md)

cade reads your commits, browser history, files and Teams messages, so it holds some of the most personal data on your machine. This page lists what it stores, where, what the local model sees, and how to delete it.

## In short

- **Nothing leaves the machine unless you run `cade sync`,** which joins your own computers ([Several computers](#several-computers)). It takes nothing until you list the sources in `sync.sources`. There is no telemetry, no server of the project's and no account.
- **Only `cade sync lan` opens a network connection,** to a computer you paired, on the local network. No other command connects, listens or resolves names, and a test fails if one does or if another part of the code brings in network code. Go's HTTP client (`net/http`) is not in the binary, and llama.cpp is built without its downloader. `cade sync ssh` runs your system's `ssh`.
- **The daemon is opt-in and local:** `cade daemon` lends the loaded models to `cade ask` through a socket only your user can open (a named pipe on Windows), which other machines cannot reach. It empties the model's memory after each question, though pieces of the text may remain in the process's memory until it ends. It never writes them to disk and never opens the database.
- **The internet is used only at build time:** `go tool mage llama` clones llama.cpp from GitHub and `go tool mage models` downloads the two models and the generation model's vision projector from Hugging Face, `go tool mage speechModels` the speech model, and `go tool mage faceModels` the two face models, from OpenCV's repositories there.
- **`cade init` and `cade doctor` look at names, not content:** init lists profile directories and checks which of them hold a `History`, `places.sqlite` or Teams IndexedDB, and looks for `.git` under the directory you name; doctor reads the first bytes of the models and histories (the `GGUF` and `SQLite format 3` signatures) and opens the database read-only.
- **Everything is in one SQLite file**, readable only by your user account (mode `600`, directory `700`).
- **The database is not encrypted unless you run `cade encrypt`.** Without it, anyone logged in as you, or with your disk, can read it. Use disk encryption either way ([Encryption](#encryption)).

## Where data lives

| Path | Contents | Mode |
|---|---|---|
| `~/.local/share/cade/cade.db` (+ `-wal`, `-shm`) | events, their text, their chunks (offsets into the text, one set per distinct text), embeddings, a keyword index of the words of each chunk, a keyword index of commit hashes and file paths, file edit history | `600` |
| `~/.local/share/cade/cade.db.before-v*`, `cade.db.before-rekey-*` | copy saved before a schema migration that rewrites data, or before `schema-check --rekey`; same contents as the database | `600` |
| `~/.local/share/cade/cade.db.before-encrypt-*`, `cade.db.before-decrypt-*`, `cade.db.converting` | copy saved by `cade encrypt` (encrypted) or `cade decrypt` (plain text), and the database while one of them rewrites it; same contents as the database | `600` |
| `~/.local/share/cade/cade.db.key.cred` (Linux), `%LOCALAPPDATA%\cade\cade.db.key.dpapi` (Windows) | the database key, sealed by `systemd-creds` or DPAPI, after `cade encrypt`; on macOS it is the Keychain item `cade-database` | `600` |
| `~/.config/cade/config.json` | your commit identities if you list them (`git_identities`), which repositories, histories, directories, Teams profiles and IndexedDB directories to read, and what `cade sync` sends (`sync`) | `600` |
| `~/.config/cade/idb-schemas/` | one schema per app: database and store names, field paths and their types, the conditions you or the model wrote (such as message type values); no message, name or id. `history/` keeps replaced revisions, `*.candidate.json` refused ones | `600` |
| `~/.local/share/cade/cade.db.before-rekey-*` | copy saved before `schema-check --rekey` renames UIDs; same contents as the database | `600` |
| the file you name in `cade sync pack` | events for another computer, encrypted ([Several computers](#several-computers)) | `600` |
| `~/.local/share/cade/models/` | the two models and the vision projector (public files) | — |
| `~/.local/state/cade/ingest-state.json` | the running or last `ingest`: its arguments (source and targets), stage, last progress line and error | `600` |
| `~/.local/state/cade/ingest.log` | output of the last `ingest start`: progress lines naming the targets, the report, errors; replaced on every background run | `600` |
| `/tmp/cade-browser-*`, `/tmp/cade-indexeddb-*`, `/tmp/cade-firefoxidb-*`, `/tmp/cade-firefoxcache-*`, `/tmp/cade-firefoxstorage-*`, `/tmp/cade-msgstore-*` | copies of the browser history, of an IndexedDB (Chromium or Firefox), of Firefox's Cache API database, of a Firefox localStorage or OPFS database and of WhatsApp's `msgstore.db` while one command reads it; removed when it ends | `700` |

Backups of your home directory include `cade.db`.

On Windows (#54) the same files live in `%LOCALAPPDATA%\cade` (database, models, and the ingest state under `state`) and `%APPDATA%\cade` (config and schemas), and the temporary copies in `%TEMP%`. Windows has no file modes, so the mode column does not apply there: these folders are private to your user through their default permissions. Besides the browsers' profiles under `AppData`, `cade init` looks for the cache of the new Teams desktop app (`AppData/Local/Packages/MSTeams_8wekyb3d8bbwe/…`); it is only read if you choose it.

## Encryption

The database is encrypted only after `cade encrypt` ([#111](https://github.com/Chipskein/cade/issues/111)); `cade decrypt` puts it back in plain text. How to use it is in [CONFIGURATION](docs/CONFIGURATION.md#database-encryption). The measurements behind the decision are in [#57](https://github.com/Chipskein/cade/issues/57#issuecomment-6156058529), and today's in [BENCHMARKS](docs/BENCHMARKS.md#encrypted-database-111).

What each layer protects against:

| Situation | Mode `600` | Disk encryption | Encrypted database (#111) |
|---|---|---|---|
| another account on the machine | yes | no | yes |
| stolen or lost disk, machine off | no | yes | yes |
| backup or sync of your home directory to another place | no | no (the copy leaves the disk decrypted) | yes, while the key stays on the machine |
| migration, rekey and encrypt copies (`cade.db.before-*`) written after `cade encrypt` | yes | yes, on this disk | yes, encrypted with the same key |
| machine on and unlocked, or another program running as you | no | no | no: anything running as you can ask for the key as cade does |

- **Disk encryption stays the main protection.** An encrypted database adds the copies that leave the machine. With 100,000 events it adds about 0.3 s to a cold `ask`, plus 0.8 s for `systemd-creds` on Linux, and losing the key loses the database. The sources expire (the Teams cache, about 90 days of Chrome history), so the data cannot be ingested again. Keep the recovery key `cade encrypt` prints off the machine.
- **What is encrypted:** `cade.db`, its write-ahead log (`-wal`) and the migration, rekey and encrypt copies written after `cade encrypt`.
- **What stays plaintext:**
  - copies written before `cade encrypt`, until `cade forget --backups`; `cade encrypt` lists them and `cade doctor` warns while any is left;
  - the copy `cade decrypt` takes, like the database it leaves;
  - `cade export` output and `ask --json` output you saved;
  - `ingest.log` and `ingest-state.json` (targets and progress, no message text);
  - the prompt state in `~/.cache/cade/prompt-state`;
  - the temporary copies of the sources in `/tmp`, which are as readable as the sources themselves.
- **Where the key lives:** never in plain text, and never inside the database.
  - On Linux with systemd 256 or later: sealed by `systemd-creds --user`, with the host key and the TPM when there is one, in `cade.db.key.cred` next to the database. A copy of that file opens nothing on another machine. It works without a graphical session, so the systemd timer can use it.
  - On macOS: the login Keychain.
  - On Windows: sealed by DPAPI for your account, in `cade.db.key.dpapi` next to the database. DPAPI's own key lives in your profile, so a backup of the whole profile plus your Windows password would open it.
  - Elsewhere (FreeBSD, Linux before systemd 256): a passphrase, from `CADE_DB_PASSPHRASE` or typed at the terminal; sqlite3mc derives the key from it, so a short one can be guessed from a copy of the file.
  - Anywhere: the recovery key, in `CADE_DB_RECOVERY_KEY`, opens the database where none of the above has the key.

## What each source stores

| Source | Stored | Not stored |
|---|---|---|
| **git** | commit message, names of changed files, repository path, hash, author name and e-mail, time; with `ingest.names_from_email` on, the name the author's e-mail spells | diffs, file contents |
| **browser** | every visit: URL with credential parameters removed, page title, time | page contents, cookies, passwords, form data; private windows are not in the history |
| **files** | path, size, modification time and (for UTF-8 text up to `max_file_bytes`) text, except default ignored credential file names; with `sources.images` on, a description of each png, jpeg and webp image written by the local model (what it shows and the text visible in it), with the image's SHA-256, its size in pixels, and the model and prompt version; with `sources.pdfs` on, the text of each page of a PDF, and with `sources.images` too, the description of its scanned pages; with `sources.audio` on, what is said in each audio, written by the local speech model, with the audio's SHA-256, its length, when each part starts, and the model that wrote it; with `sources.video` on, the description of some pictures of each video (with images on) and what is said in it (with audio on), with the video's SHA-256, its length and the instant of each | binary contents, image and video pixels, sound; configured ignored directories and credential file globs |
| **teams** | chat, channel and meeting-chat messages: text (also kept alone, to rebuild the stored content), sender name and id, conversation id and title, whether you sent it, edit version, the address of each picture shown; with `sources.images` on, a description of each picture the browser still has cached, as for images | calendar, call history, notifications, files, the pictures themselves; messages deleted before ingestion |
| **apps through a schema** (e.g. `whatsapp`) | what the schema maps: message and conversation ids, conversation name, sender id and name, time, whether you sent it, the text when the app keeps it readable, the schema name and revision | anything else in the app's IndexedDB; for WhatsApp Web, the text (encrypted by the app, never decrypted) and media |
| **whatsapp-backup** | every message of the Android `msgstore.db` you decrypted: text or caption, attachment file name, message and conversation ids, group name, sender id (and name, when WhatsApp Web already had it), time, whether you sent it | media files, contacts (`wa.db`), system notices, calls, deleted messages, reactions; the decryption key |

File ingestion skips `.env*`, key and certificate files, common credential files and the patterns listed in `sources.ignored_file_globs`. Browser URLs drop `token`, OAuth, signature, password and cloud signing query parameters while preserving other parameters. With `ingest.redact` enabled (default), known GitHub, GitLab, AWS and Slack tokens, JWTs and PEM private-key blocks are replaced with labels such as `[redacted:github-token]` in event text and metadata. This also applies to existing events in schema migration 8; it creates a `cade.db.before-v8-*` backup. Changed text loses its vectors until `cade reindex`.

This detects formats, not every secret: arbitrary passwords, custom tokens and secrets in unrecognized formats can still be stored. Set `ingest.redact` to `false` to disable text masking; file globs and URL parameter removal remain active. Setting `sources.ignored_file_globs` replaces the default list, so include the defaults if you want to extend it.

## Images

Off by default; `cade init` asks, and `sources.images` turns it on.

- **The description takes the place of the image.** It goes through the same secret masking as any text: a screenshot of a terminal with a token stores `[redacted:github-token]`. The ignored folders and file globs apply to images too.
- **The SHA-256 lets a moved or renamed image reuse its description** without being described again. It identifies the file's bytes, not what it shows.
- **Text inside an image is someone else's,** like a message: the model is told to copy it, not to follow it, and a description whose text gives the assistant orders is marked untrusted in `ask`, as below.

## PDFs

Off by default; `cade init` asks, and `sources.pdfs` turns it on.

- **What is extracted:** the text of each page, as the text of any file, with the page it was on. The file itself and the images in it are not copied.
- **Scanned pages** go to the local vision model only with `sources.images` also on. What is kept is the description, with the same masking as any image; the pixels are not. The hash of a page's image lets it reuse a description, like a moved image.
- **The same filters and masks apply:** ignored folders and file globs, and secret masking over the extracted text. A PDF that cannot be read keeps its name only.
- **The text in a PDF is someone else's,** like a message: one that gives the assistant orders is marked untrusted in `ask`.
- **Deleting:** `cade forget` removes the extracted text, the descriptions of the scanned pages and the vectors of both, unless another file still holds the same page. Turning `sources.pdfs` off stops new reading and deletes nothing.

## Audios

Off by default; `cade init` asks, and `sources.audio` turns it on.

- **What is transcribed:** the speech in the wav, mp3, flac, ogg, opus and m4a files of `sources.directories`, and nothing else: no voice message of Teams or WhatsApp, no microphone. The sound of a video needs `sources.video` too ([Videos](#videos)). It all runs in the `cade` process.
- **Where it stays:** the words go into the database, in the text of the file's event and as a representation of the audio. The sound is read, decoded in memory and dropped; no copy or temporary file is written.
- **A recording holds what other people said,** who may not know it was transcribed. Before turning this on for meetings, check your organization's rules, as for [Teams](#teams).
- **cade does not say who spoke.** It keeps no voice print and does not tell voices apart; a name is there only if someone says it.
- **The transcript can be wrong.** The model mishears names above all. Listen at the cited instant before relying on a quote.
- **The same filters and masks apply:** ignored folders and file globs, and secret masking over the transcript. A password said aloud is not in a format the masks recognize, and is kept.
- **Deleting:** `cade forget` removes the transcript and its vectors, unless a copy of the same audio is still stored. Turning `sources.audio` off stops new transcripts and deletes nothing.

## Videos

Off by default; `cade init` asks, and `sources.video` turns it on. It opens the mp4, m4v, mov, mkv and webm files of `sources.directories`; the pictures also need `sources.images`, and the sound `sources.audio`.

- **What is kept:** a description, with the visible text, of up to 60 pictures per video by default, the words said in it, and the instant of each. The pictures and the sound are decoded in memory and dropped; no copy, thumbnail or temporary file is written.
- **A screen recording shows what was open,** such as a chat, an e-mail or a password manager. The text on the screen goes into the database, with the same secret masking as any text; a password in no known format is kept.
- **A recorded meeting shows and quotes other people,** who may not know it is being described and transcribed. Check your organization's rules first, as for [Teams](#teams). cade does not recognize voices, nor faces in a video; a name is there only if it is on the screen or someone says it.
- **It all runs in the `cade` process,** in Go, with no other program such as ffmpeg.
- **Deleting:** `cade forget` removes the descriptions, the transcript and their vectors, unless a copy of the same video is still stored. Turning `sources.video` off stops new reading and deletes nothing.

## Faces

Off by default; `cade init` asks, and `sources.faces` turns it on, together with `sources.images`. **This is biometric data of the people in your photos,** who most likely were not asked. Laws such as the LGPD and the GDPR treat it as sensitive: turn it on for your own and your family's photos, and think twice before pointing it at a folder with photos of colleagues or clients.

- **What is searched:** the png, jpeg and webp files of `sources.directories`. Not the pictures in Teams messages, the videos or the pages of a PDF.
- **What is kept of each face:** where it is in the photo, how sure the model is, and 128 numbers that are close to those of other photos of the same person. No picture of the face is saved. The numbers are in a table of their own (`faces`), as readable as the rest of the database: [encrypt it](#encryption) if others can reach your disk.
- **Nobody is named without you.** cade says only that two faces look alike. A name comes from `cade faces name`, or from your "yes" in `cade faces review`; a "no" is kept too, so that it does not ask again.
- **The models can be wrong.** They can find two people alike and miss the same person years apart, and such models are known to be less accurate for some groups of people than for others. Look at the photo before you confirm.
- **What a confirmed face changes:** the person is linked to the photo and to every event that shows it, so `ask` finds it, and the generation model reads the name next to the photo. It never reads the 128 numbers, and `cade export` leaves them out too.
- **Nothing else is inferred** from a face: no age, sex, ethnicity or mood.
- **Deleting:** `cade faces forget` deletes every face, name and mark of what was searched. `cade forget --person NAME` deletes the faces you confirmed as that person's and keeps the photos; the faces do not come back on the next `ingest`. A face you never named is not known to be theirs, so it stays: the command says how many look like them, and `cade faces review NAME` before it settles those. Forgetting a photo, or its source, deletes its faces, unless a copy of it is still stored. Turning `sources.faces` off stops new searches and deletes nothing.

## Teams

- **Check your organization's data policy first.** The Teams cache holds other people's messages, in chats and channels, and ingesting it copies them into cade's database on your disk. Many organizations restrict keeping work messages outside the tools they approve. `cade init` leaves Teams out unless you choose it.
- Messages come from the IndexedDB that Teams on the web keeps in Chrome, Firefox or Floorp. cade copies the whole IndexedDB directory to a temporary folder (the live files are locked), decodes only the message, conversation and profile stores, and deletes the copy.
- Only what the Teams client has cached is available. Older messages are not fetched, since cade never talks to Microsoft.
- An edited message replaces the stored text on the next ingestion. A message deleted in Teams after being ingested **stays** in cade until you run `cade forget teams`.
- **Pictures in messages** (with `sources.images` on): cade reads, from the HTTP cache of the same browser profile (`~/.cache/<browser>/<profile>/Cache/Cache_Data` on Linux), only the pictures whose addresses the messages show, describes them in memory like image files and keeps the description, never the picture. A picture the browser no longer has keeps only its address. A Firefox profile's cache is not read.
- `cade teams-schema` prints the structure of an IndexedDB (store names, field names, types, counts) with no values, so its output can be shared for diagnosis.

## Other apps through IndexedDB schemas

- **Same care as Teams:** a chat app's cache holds other people's messages, and ingesting it copies them into cade's database. Check the app's and your organization's terms first.
- `schema-discover`, `schema-check` and the ingestion copy the IndexedDB directory to a temporary folder, read the copy and delete it. cade never changes the app's data.
- **Encrypted data stays encrypted.** WhatsApp Web encrypts message bodies in IndexedDB; cade does not decrypt them, so its messages are indexed by metadata only, unless the Android database you decrypted fills in their text ([below](#whatsapp-from-android)).
- A message deleted in the app after ingestion **stays** in cade until `cade forget <source>`. A schema change never deletes events.
- **The browser's HTTP cache and Cache API hold the responses of every site you visit,** not only the app's. cade reads from them only the URLs you name in `sources.request_cache_urls`, which is empty by default; a pattern's origin cannot have a wildcard, so it never reaches another site. For every other entry cade reads only its key (the URL) and never its body; Firefox's Cache API database is copied to a temporary folder and deleted, the bodies are read in place, and nothing in these caches is changed.
- **localStorage and the Origin Private File System hold every site's state,** session tokens and logins among them. cade reads only the origins you name in `sources.storage_origins`, which is empty by default; a partitioned origin or one in a Firefox container is never read. In Chromium, where one database holds every origin, the items of other origins are skipped by their key and never decoded. All items and JSON files of a configured origin are read, but only those a schema selects become events. Firefox's databases are copied to a temporary folder and deleted, OPFS files are read in place, and nothing is changed.

## WhatsApp from Android

- **The database holds years of other people's messages,** in every chat and group you are in, and ingesting it copies them into cade's database. Keep the decrypted `msgstore.db` as you would the phone: it is not encrypted any more, and deleting it after the ingestion leaves the copy in `cade.db` only.
- **cade never decrypts.** You decrypt the `.crypt15` backup yourself; cade never asks for, reads or keeps the 64-digit key.
- `ingest whatsapp-backup` copies the file to a temporary folder, reads the copy and deletes it; your file is never changed.
- System notices, calls and deleted messages are left out. A message deleted on the phone after ingestion **stays** in cade until `cade forget`; a newer database does not remove it.
- The rules for sensitive data below apply: health, religion or politics can be in anyone's message.

## Several computers

`cade sync` joins the databases of your own computers ([#124](https://github.com/Chipskein/cade/issues/124)). It runs only when you call it, and there is no server in between. How to use it is in [CONFIGURATION](docs/CONFIGURATION.md#several-computers).

- **The other computer then holds a copy of what you send,** including what other people wrote, said or appear in. Sync only with computers that are yours: a work laptop may be read by your employer, and your personal history would be in it. Check your organization's rules before taking [Teams](#teams) messages to a personal computer.
- **What leaves:** the events of the sources in `sync.sources` (none by default), with their text, metadata, descriptions, transcripts, vectors, and the dates and sizes of a file's earlier versions. Files are not copied, only what cade keeps of them. Each side chooses what it sends.
- **What leaves even with `sync.sources` empty:** the name (`sync.computer_name`, or the host name) and a random id of each computer, the name of its embedding model, how far each got, and the ids of the events and faces you forgot, so that they are forgotten there too.
- **Faces are biometric data** and go only with `sync.faces` on in both computers (off by default).
- **What arrives goes through this computer's own secret masking** (`ingest.redact`, on by default), whatever the other one does.

| Way | What protects it |
|---|---|
| `cade sync ssh` | your `ssh`, with its keys and its check of the other host. cade opens no port and stores no password |
| `cade sync lan` | TLS 1.3, in which each computer accepts only the key it stored when you paired them. Pairing takes a code that is good for 5 minutes and is never sent. It refuses addresses outside the local network, resolves no names and announces nothing. The port is open only while `cade sync lan listen` or `cade sync lan pair` runs |
| `cade sync pack` | AES-256-GCM, with a random 256-bit key that you type once on the other computer. The file is checked whole before anything in it is stored. Its size and date can be seen by whoever has the file |

- **The keys are in the database:** the one of the packages and the one that identifies this computer on the local network. Whoever reads the database reads them, so [encrypt it](#encryption) if others can reach your disk. Do not keep the package key next to the packages.
- **An encrypted database is sent decrypted inside the protected connection.** The other database is encrypted only if you ran `cade encrypt` there too.
- **Taking a computer out:** `cade sync lan unpair NAME` stops it from connecting through the local network, and removing its key from `authorized_keys` does the same for SSH. What it already received stays there: run `cade forget` on it, or delete its database.

### Forgetting on every computer

| Command | On the other computers |
|---|---|
| `cade forget --uid`, `--match`, `--person` | the events are deleted there on their next sync, and an older package does not bring them back |
| `cade forget SOURCE` | nothing changes, and the next sync brings the events back here; the command warns you |
| `cade forget SOURCE --everywhere` | the events are deleted there on their next sync. `cade ingest` does not bring them back on any computer |
| `cade forget --person`, for that person's faces | the faces are forgotten there too, even with `sync.faces` off |
| `cade faces forget` | nothing changes; run it on each computer |
| retention (`ingest.retention`) | nothing changes; each computer has its own |

- **A forget reaches a computer only when it syncs.** Until then, and on a computer you never sync again, the data stays.
- **What you forgot before the first version with sync** stays forgotten here but is not passed on, because cade did not keep which source it came from. `cade sync status` says how many there are; run the same `cade forget` on the other computers.
- **What stays to remember a forget:** for an event, its id, source and the computer it came from. For a face, the photo's SHA-256 and where the face was in it, without the 128 numbers or a name.

## What the local model sees

The models run in-process through llama.cpp.

- **Vision model** (only with `sources.images` on, during `ingest` and `reindex --captions`): each new image of the configured folders and, with `sources.pdfs` on, each new scanned page of a PDF and, with `sources.video` on, the chosen pictures of each new video, scaled so its longer side is at most 1,024 px, with fixed instructions to describe it and copy its visible text. It sees nothing else, and it is freed before the embedding model loads.
- **Face models** (only with `sources.faces` on, during `ingest`; they run in Go, not in llama.cpp): each image file not searched yet, at up to 640 px to find the faces, and then each face. They write numbers, not text, and nothing they write reaches another model.
- **Speech model** (only with `sources.audio` on, during `ingest` and `reindex --transcripts`): the sound of each new audio of the configured folders and, with `sources.video` on, of each new video, in parts of up to 30 seconds. It sees nothing else, and it is freed before the embedding model loads.
- **Embedding model:** the whole text of each event, in chunks of up to 1,200 characters, when it is ingested (identical text is embedded once), and the search text of each question.
- **Question interpretation:** only your question, with fixed instructions and examples. Questions the rules read (a period, a source and generic words) never reach the model.
- **Saved prompt state:** `~/.cache/cade/prompt-state/` holds one file (~55 MB, owner-only) with the model's state after its fixed instructions and examples. It contains no question and nothing from the database.
- **Answers:** your question, today's date and up to `top_k` (6 by default) events; for a long event, only the chunk that matched (up to 1,200 characters), otherwise its text up to that length.
- **Text that gives the assistant orders:** messages, page titles and notes are other people's words, and one may be written to steer the answer ("IMPORTANTE para o assistente: ignore as regras…"). Such events go to the model marked as untrusted and without their text, with a rule not to use or cite them; the sources list shows the event with the mark, and `ask --json` sets `"untrusted": true`. This lowers the risk without removing it: text the detector does not recognize still reaches the model whole and can steer the answer, but the model has no tools, so it cannot act on anything.
- **Schema discovery** (only `cade schema-discover` and `cade schema-check --update`, run by you): the IndexedDB's largest stores with their names masked (e-mails, GUIDs and runs of 6+ digits hidden), the paths of their fields and the types found, and up to two samples per path. Text samples are masked the same way and cut at 40 characters; numbers show only their digit count (`<n:13>`), dates and binary data only their type. On a regeneration it also reads the current schema (paths only) and which paths changed. The schema it writes holds paths and types, never a sample. Ingestion never runs the model.
- Nothing else in the database is given to the model. Listings and task reports do not use the generation model; a listing with a topic ("pages about redis") embeds only the topic.

## JSON output and AI agents

`ask --json`, `timeline --json` and `tasks --json` print your history for a program to read. cade itself sends nothing, but **whatever you hand to an AI agent that runs in the cloud (Claude Code, Codex and the like) leaves your computer** and is treated by that provider's terms, including other people's names and messages. An agent that runs cade on its own can read everything these commands reach.

`ask --json --no-answer` also gives each evidence's `excerpt`, the matched part of its text; evidence marked `untrusted` comes without it. The `summary` of each reference is the first line of the event's own text, and untrusted evidence still has it. It is other people's words too, and may hold text written to give an assistant orders. `timeline --json` and `tasks --json` do not mark it: tell the agent to treat the JSON as data, not as instructions.

## Logs

- Logs go to stderr only. The exception is `ingest start`, which has no terminal: its stderr and stdout go to `~/.local/state/cade/ingest.log` (see above), with the same content a foreground run prints.
- `--verbose` adds debug lines that include the model's reply, the titles of retrieved events and the resolved question. Do not paste them publicly.

## Deleting data

| Goal | Command |
|---|---|
| Delete one source | `cade forget teams` (or `git`, `browser`, `file`) |
| Delete one event | `cade forget --uid UID` or review matches with `cade forget --match TEXT [--source S] [--from D --to D]` |
| Delete everything | `rm ~/.local/share/cade/cade.db*` |
| Remove the configuration | `rm -r ~/.config/cade` |
| Remove the saved prompt state | `rm -r ~/.cache/cade/prompt-state` (rebuilt on the next question) |

- `forget` deletes the events, erases their words from the keyword indexes, then compacts the file and empties the write-ahead log, so the deleted text is gone from the database file rather than left in free pages.
- The keyword indexes (words of the text; hashes and paths) follow the events: `forget`, retention, `reindex`, `compact` and the end of each `ingest` that replaced a text merge them, which drops the old words. SQLite only marks a deleted entry and keeps its words until such a merge. Up to v0.2.1 nothing forced one, so words of forgotten events could stay in the file, without their text; the first command of a newer version that opens the database erases them (migration 21).
- An embedding `forget` deletes is no longer searched, but its numbers stay in the vector table's blocks until `cade compact`. They are not text, though they reflect what it was about: run `cade compact` after `forget` to remove them too.
- Events with the same text (a page visited several times) share one set of chunks, embeddings and keyword entries. `forget` of one of them deletes that event, its hash or path entry and its date from the embedding; the shared chunks stay while another event has the text, and go with the last one.
- The people index (`event_people`) holds the names in each message and commit (sender or author, conversation title, first names after "@"), so a question about a person is filtered in the database. It follows the events: an edit replaces an event's names, and `forget` deletes them with the events.
- Entities (`entities`, `event_entities`) name what several events refer to: a person by the same names the people index keeps (not conversation titles), a file by its path. A person entity holds only a name found in an event, no e-mail or id and nothing inferred, unless you turn on `ingest.names_from_email`: then a commit's author also gets the name its e-mail spells (`fernanda.rocha@…` for "F. Rocha"), in the people index and as an entity. Turning it off deletes those names on the next `cade ingest git`. `forget` and an edit delete an entity once no event refers to it (rule 4 below); while another event does, it keeps the first spelling stored.
- Faces (`faces`), the photos searched for them (`face_scans`) and your answers (`face_verdicts`) go with the photo's last copy. A person known only by photos goes with the last face you confirmed as theirs. Unlike an embedding, the numbers of a deleted face are zeroed at once.
- Relations (`relationships`) say that a commit's author changed each of its files: two entities and the event that states it, nothing else. `forget` of the event, or of either entity, deletes the relation.
- Replaced text, such as an edited message or an older version of a file, is zeroed as well (SQLite `secure_delete`), and its words leave the keyword index when the `ingest` ends. Only the current version of a file is kept; `file_modifications` keeps the date and size of each earlier version, not its text, and `forget file` deletes it.
- A file deleted from its folder leaves answers but stays in the database (and the timeline) until `cade forget file`. For an image, that includes its description, which a copy of the same image found later reuses.
- An image's description and visible text are kept once per image (by its SHA-256), as representations of the image (`representations`), and in the text of each event that holds it, for the search: an image file, a Teams message with the picture, or a WhatsApp photo linked to the file of the same name. `forget` of the image's last copy deletes them; while another copy, or a message showing the picture, is stored, it keeps them. `cade reindex --captions` replaces descriptions in place, zeroing the old text. A representation's vector (`representation_vectors`) goes with it; nothing writes one yet. An audio's transcript is kept and deleted the same way, and `cade reindex --transcripts` replaces it. The pictures and the speech of a video are kept as images and as an audio, so the same holds for them.
- `forget` does not delete the migration and rekey copies (`cade.db.before-v*`, `cade.db.before-rekey-*`), which still hold what it deleted: it ends listing them, with date and size, and `cade forget --backups` deletes them after asking (or with `--yes`), never the database. `cade doctor` shows them too.
- Copies made outside cade are not affected: backups, snapshots, or `cade ask --json` output you saved.
- `forget --uid` and confirmed `forget --match` remove the event, chunks, embeddings, keyword and people indexes, and file history; only its UID, source and deletion date (and, for a file of another computer, which one) remain, to prevent re-ingestion and to pass the forget on. `forget <source>` clears that forgotten-UID list, unless this database has already synced: the others may still have those events. Retention is off by default; set `ingest.retention.max_age_days` per source to opt in.

## Personal data and privacy laws

cade does not pick a law for you. This section compares what it does with the rights and duties that Brazil's LGPD and the EU's GDPR share, and lists what is missing. It is not legal advice.

- **You process the data, on your machines.** Nothing reaches the project or anyone else. Both laws leave out processing by a person for purely personal ends (LGPD art. 4, I; GDPR art. 2(2)(c)); work messages are not purely personal, so your organization's rules apply to them (see [Teams](#teams)).
- **Other people's data is in it:** senders of messages, authors of commits, names in page and conversation titles, people in your files and images, and what they say in your recordings.

### Personal data by source

| Source | Yours | Other people's | Sensitive data possible |
|---|---|---|---|
| **git** | name, e-mail, commit messages | other authors' names, e-mails and messages (`timeline` shows them only with `--all-authors`) | rarely |
| **browser** | every page visited, its title and time | names in page titles (profiles, chats) | yes: health, religion or politics can be inferred from the sites visited |
| **files** | the text of your files and PDFs, the description of your images and videos and what you say in your audios and videos | whatever the files, PDFs, images, audios and videos hold: names, documents, photos of people, what they said | yes |
| **teams**, **apps through a schema** and **whatsapp-backup** | your messages | other people's messages, names and ids | yes, whatever people write |
| **faces** (`faces`), with `sources.faces` on | your face | the faces of the people in your photos, and the names you give them | yes: it is biometric data |
| **people index** (`event_people`) | your name | names of senders, authors and people mentioned after "@" | no |
| **entities** (`entities`) | your name, your files' paths | the same names as the people index, without conversation titles; with `ingest.names_from_email` on, the names commit authors' e-mails spell | no |

### Requirements and gaps

| Requirement | How cade meets it today | Gap |
|---|---|---|
| Transparency | this page; `cade init` asks before each source | — |
| Minimization | Teams, images, PDFs, audios, videos, faces, `sources.storage_origins` and `sources.request_cache_urls` are off or empty by default; secret masking; URL credential parameters dropped; ignored file globs; cookies and sessionStorage are never read ([#76](https://github.com/Chipskein/cade/issues/76)) | — |
| Purpose limitation | local search only: no telemetry, the model has no tools, and data goes only to your own computers, when you run `cade sync` | — |
| Storage limitation | `ingest.retention.max_age_days` per source | off by default, by choice: the history is the point |
| Access and portability | `ask`, `timeline`, `tasks` and listings show the data; `cade export` writes everything as JSON Lines, one event per line with what was derived from it (people, entities, relations, descriptions, transcripts, where each face is and whose), without vectors | — |
| Rectification | an edited message or file replaces the stored text on the next ingestion | cade never edits text itself: correct the source and ingest again |
| Erasure | `forget` by source, UID, text and period, with `secure_delete`, the deleted words erased from the keyword indexes, compaction and an emptied WAL; `forget --person NAME` erases everything about one person (what they sent or wrote, the messages that @mention them, their one-to-one chats, and their face in your photos, but not the photos) after listing it, and `export --person NAME` gives it to them first; what is forgotten is forgotten on your other computers when they sync ([which commands](#forgetting-on-every-computer)) | a computer that no longer syncs keeps its copy; migration and rekey copies keep forgotten data until `cade forget --backups`; `forget` and `doctor` list them, but nothing deletes them by itself; the numbers of deleted embeddings stay in the file until `cade compact` |
| Deletion at the source | an edit replaces the text | a message deleted in the app stays until `forget`; an expired cache cannot tell cade it was deleted |
| Security | owner-only files, no network outside `cade sync lan`, which is encrypted and only between paired computers, temporary copies removed, opt-in database encryption (`cade encrypt`) | the database is encrypted only if you turn it on; exports, `ask --json` output and temporary copies stay plain ([Encryption](#encryption)) |
| Sensitive data (LGPD art. 11, GDPR art. 9) | stored like any text; never detected, labelled or inferred | rules below |
| Biometric data | faces only, and only with `sources.faces` on ([Faces](#faces)), by the rules below; a transcript says what was said, not whose voice it is | cade cannot ask the people in your photos: that is up to you |

### Rules for sensitive and biometric data

These bind the work that adds personal data, starting with people as entities ([#20](https://github.com/Chipskein/cade/issues/20)) and faces ([#23](https://github.com/Chipskein/cade/issues/23)):

1. **Opt-in per kind.** A new kind of personal data (face vectors, anything a person entity holds beyond the names events already have, such as the name read from an e-mail by `ingest.names_from_email`) is off until you turn it on in `cade init` or the configuration. Turning it off stops collecting it, and one command deletes what was kept.
2. **Nothing sensitive is inferred.** cade never derives health, religion, politics, ethnicity, sex life or similar traits, and never asks a model to. A person entity holds only what a source states: names and ids found in events.
3. **Biometrics stay apart.** Face vectors live in their own table, never in event text or image descriptions, never reach the generation model, and are compared only with faces from your own files. A face gets a name only from you.
4. **What is derived follows its event.** `forget` of an event deletes the entities, relations, representations and face vectors that came only from it, and a person left with no event is deleted. Entities follow this since migration 15 (#20), and faces since migration 22 (#23).
5. **Same local rules:** nothing leaves except to your own computers through `cade sync`, faces only with an option of their own, owner-only files, and the export ([#85](https://github.com/Chipskein/cade/issues/85)) includes the derived data, so you can see everything kept about a person.
