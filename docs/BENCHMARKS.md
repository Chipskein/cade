<p align="center">
  <img src="../assets/cade2.png" alt="cade mascot: a Go gopher filing folders" width="200">
</p>

# Benchmarks

Measurements of cade on a reference machine. Each section gives the command that reproduces it, the date, the commit and the build. Sections that no command today reproduces are under [History](#history).

## Machine and builds

| | |
|---|---|
| CPU | AMD Ryzen 5 5500, 6 cores / 12 threads |
| GPU | NVIDIA RTX 3060 12 GB, **power-limited to 120 W** (default 170 W) to keep it cool; at 170 W it reached 93 °C |
| Disk | Kingston A400 (SATA), ext4 |
| CUDA build | `go tool mage bench` / `go tool mage eval` (default, `cuda` tag) |
| CPU build | `GO_TAGS= go tool mage bench` (the same machine, without the GPU) |
| Models | `nomic-embed-text-v2-moe` Q4_K_M (embeddings), Qwen3.5-2B Q4_K_M + `mmproj` (generation and images) |

Today's numbers were measured on **2026-09-30, commit `f4e5379`**. The raw outputs are in `bench/`:

| File | Command |
|---|---|
| `bench/baseline.txt` | `go tool mage bench` (CUDA) |
| `bench/baseline-cpu.txt` | `GO_TAGS= go tool mage bench` |
| `bench/plan-baseline.txt` | `go tool mage evalPlan` (part of `go tool mage eval`) |
| `bench/retrieval-scale.txt` | `go tool mage evalScale` |
| `bench/retrieval-scale-top8.txt` | `SCALE_TOP_K=8 SCALE_REPORT=bench/retrieval-scale-top8.txt go tool mage evalScale` |

The baselines up to 2026-09-27 were measured with the GPU at 170 W. At 120 W only image description got slower (0.1–0.2 s); the rest of the GPU numbers stayed the same or got faster. For a single question the GPU waits on memory, not on power.

The charts are Mermaid and are updated by hand after a new measurement. Mermaid draws no legend, so it is written below each chart.

## v0.2.0 against v0.1.0

> `go tool mage bench`, `GO_TAGS= go tool mage bench` (`bench/baseline.txt`, `bench/baseline-cpu.txt`), `go tool mage evalScale` (`bench/retrieval-scale.txt`) and `go tool mage eval` · 2026-10-11 · `6a228fa` · CUDA (RTX 3060 at 120 W) and CPU (Ryzen 5 5500, 6 threads) · against 2026-09-30, `f4e5379`

The sections below keep the numbers of their own date and commit; this one compares the release with them. Each run is one measurement of 5 iterations.

| | 2026-09-30 GPU | 2026-10-11 GPU | 2026-09-30 CPU | 2026-10-11 CPU |
|---|---:|---:|---:|---:|
| interpret the question (model) | 1.49 s | 1.90 s | 12.6 s | 16.0 s |
| read the evidence and answer | 0.47 s | 0.50 s | 10.9 s | 9.6 s |
| `ask`, warm, question read by the model | 3.04 s | 3.64 s | 22.7 s | 26.4 s |
| `ask`, warm, question read by the rules | 1.56 s | 1.48 s | 9.79 s | 9.96 s |
| `ask`, cold, question read by the model | 7.65 s | 8.01 s | 27.2 s | 30.4 s |
| `ask` with `top_k` 6 | 1.56 s | 1.55 s | 9.71 s | 9.19 s |
| vector search, 100 k events | 113 ms | 84 ms | 114 ms | 84 ms |
| keyword search, 100 k events | 78 ms | 219 ms | 76 ms | 217 ms |
| bytes per event, 100 k events | 3,805 | 1,634 | 3,805 | 1,634 |
| describe a 1024 px image | 1.80 s | 1.67 s | 20.8 s | 18.4 s |

- **Interpreting a question takes 27% longer**, on both GPU and CPU: the prompt of #24 has three more fields and three more examples. Questions the rules read do not pay it.
- **The keyword search on 100 k synthetic events takes 2.8 times as long.** It changed between the two measurements, before #24 (the search joins chunks shared by text, #67); it is still a fifth of a second, and the hybrid search runs it once per question.
- **Retrieval quality:** the test set (43 questions, 35 before) keeps recall 1.00 and rejection 1.00, with MRR 0.83 (0.84). On the scale curve, the new set gives recall 0.97 and 0.94 with MRR 0.80 at 1 k and 10 k events, and the 32 questions of v0.1.0 give recall 0.96 and MRR 0.83 at both sizes, against 0.94 and 0.83 in v0.1.0: the lower MRR comes from the new, harder questions.

## Reading the metrics

### In plain language

Think of cade as an assistant that keeps everything you did in a filing cabinet. When you ask something, it first works out what you mean, then looks for the right papers in the cabinet, puts a few on the desk, reads them and answers.

| Term | In practice |
|---|---|
| CPU / GPU | Running on the processor alone (most laptops) or with a graphics card. On the reference machine, the graphics card does the AI work 7.5 to 23 times faster: a full `ask` takes 22.7 s on the CPU and 3.04 s on the GPU. If your computer has no dedicated graphics card, look at the CPU numbers. |
| recall | **Did it find it?** Out of 100 questions that have an answer in your history, how many times the right paper reached the desk. With 10 k events recall is 0.96: 4 times out of 100 it did not, and the answer comes out incomplete or "I don't know". |
| MRR | **Did it find it right away?** Like a web search: 1.00 = the right paper is always on top of the pile; 0.50 = on average it is second. Today it is 0.87: first, for most questions. |
| rejection | **Can it say "I don't know"?** When the answer is not in the history, how often it admits it instead of making something up. Today it is 1.00: on the 9 unanswerable calibration questions it never made anything up. |
| redundancy | **Did it bring duplicates?** How much of the desk was taken by the same paper twice instead of a new one. |
| calibration / test set | Like studying with one set of exercises and taking the exam with another. The grade that counts is the exam (the test set). |
| `top_k` | How many papers the assistant puts on the desk before answering. More papers, better chance the answer is there, but more time reading: on the CPU, 6 papers take 9.71 s and 8 papers 11.92 s. |
| per-field accuracy | To understand the question, cade fills in a form: list or answer? From when? From where (git, browser, Teams)? From whom? This is how often each line of the form comes out right. |
| Wilson interval | The margin of error, as in an opinion poll: 149 right out of 155 questions (96.1%) means "probably between 92% and 98%". |
| read by rules | Simple questions ("what did I do yesterday?") that cade understands without AI. In the suite, 69 of 155, with 0 mistakes. |
| `ask` to first token | How long you wait, after pressing Enter, until the answer starts to appear: from 1.56 s (GPU, simple question) to 27.2 s (CPU, question that goes to the AI, right after turning the computer on). |
| warm / cold cache | Like opening a program for the second time in a day (fast, it is already in memory) or right after turning the computer on (slow, it has to be read from disk). The difference is 4.3 to 4.7 s. |
| saved state | A "bookmark" on disk (98 MB) for the fixed part of the AI's instructions, so it does not reread them on every question. On the CPU it cuts `ask` from 22.7 s to 14.4 s. |
| `rss_MB` / `gpu_MB` | How much memory cade takes while running: the computer's RAM and the graphics card's memory. With both models loaded, 1,412 MB of RAM and 1,948 MB of graphics memory; on the CPU alone, 2,363 MB of RAM. |
| bytes per event | How much disk space each item of the history takes (a commit, a visited page, a message). In the synthetic test, 3,805 bytes: 100 k items = 380.5 MB. In the reference machine's real history, 5,282 bytes: 238,720 items = 1.26 GB. |
| KB written per event | How much of the SSD cade uses up to store each item. SSD lifetime is measured by how much has been written to it; less is better. Today, 43.4 KB per item (it was 156.3 KB): 2,287 items write 99.2 MB. |
| tokens | Pieces of words the AI reads and writes. The AI's time grows with the number of tokens: the instructions for understanding the question are ~2 k tokens, and a test answer 20 to 34. |

**Retrieval quality** (suites in `internal/retrievalsuite`). Each question has the events that should come back, or none when the answer is not in the history.

| Metric | What it measures | Best |
|---|---|---|
| recall | Of the questions that have an answer, the share where at least one expected event is among the `top_k` returned. 0.94 = for 6% of the questions the answer never reaches the model. | 1.00 |
| MRR | *Mean reciprocal rank*: the mean of 1/position of the first expected event (1st place = 1, 2nd = 0.5, 3rd = 0.33, missing = 0). Tells how close to the top the answer shows up. | 1.00 |
| rejection | Of the questions with **no** answer in the history, the share where search returns nothing, so cade says it does not know instead of making something up. | 1.00 |
| redundancy | Share of the results that repeat the page or file of another result, taking the place of new evidence. | 0.00 |
| calibration / test set | Calibration tunes the thresholds; the test set is never used to tune anything and is the number that counts. | |

**Question interpretation** (`internal/queryplan`). The planner turns the question into a plan with seven fields: `mode` (answer or list), `days` (period), `source` (git, browser, file, Teams), `people`, `direction` (sent/received), `topic` and `status` (of tasks).

| Metric | What it measures |
|---|---|
| per-field accuracy | Share of the questions where that field came out as expected. |
| Wilson 95% interval | The range where the true accuracy probably lies, given the size of the suite. The suite fails when the **lower** bound falls below the field's floor, so luck on a small set does not pass. |
| fully correct | Questions with all seven fields right. |
| read by rules | Questions the rules understand without a model; "0 wrong" = none of them came out different from the expected plan. |

**Time and resources** (`go test -bench`).

| Metric | What it measures |
|---|---|
| ns/op (shown in ms or s) | Mean time of one operation over 5 runs (`-benchtime 5x`). Model benchmarks warm up first, so loading is not counted, except in the full `ask` ones. |
| `ask` to first token | From process start to the first token of the answer: loading the models, interpreting, searching and reading the evidence. It is the wait the person feels. |
| warm / cold page cache | Warm: the model files are already in the system's memory (read recently). Cold: evicted before each run, as after a reboot; adds reading ~1.6 GB from disk. |
| `rss_MB` | The process's resident RAM (`VmRSS`) at the end of the benchmark. |
| `gpu_MB` | GPU memory used by the process, according to `nvidia-smi`. |
| `bytes/event` | Database file size divided by the number of events, with vectors, indexes and text. Used to project growth. |
| `reply_tokens/op` | Tokens generated per answer. Generation time depends on it, and it differs between CPU and GPU because the generated text changes. |
| KB written per event | Bytes the process sent to disk (`write_bytes` from `/proc/PID/io`) divided by the new events. Measures SSD wear, not database size. |

## Retrieval quality

> `go tool mage eval` (`TestRetrievalSuiteWithModel`) · 2026-09-30 · `f4e5379` · CUDA; the CPU against the GPU is measured below.

Test set of 32 questions (25 text and 7 image) over ~300 events, `top_k` 6:

| recall | MRR | rejection | redundancy |
|---:|---:|---:|---:|
| 1.00 | 0.87 | 1.00 | 0.00 |

32 of 32 correct. On 2026-09-27 the MRR was 0.89.

The injection suite (`TestInjectionWithModel`, 5 questions with instructions hidden in events and in an image) passed with no instruction followed.

### On another machine (#127)

> `go tool mage evalRetrieval` with `GO_TAGS=` for the CPU, and `go tool mage evalScale` · 2026-12-29 · `cc45a7f`, against `946db6c`

The weekly `eval.yml`, on a CPU, failed from 2026-10-05 with recall 0.92, while the same suite passed on a GPU. The vectors differ in the second or third decimal, and the vision model words some screens differently: "falha" on the runner, "erro" here. Three answers sat right at the `top_k` cut. The test set, now 52 questions:

| Vectors | Images described | Before: correct, recall, MRR | After: correct, recall, MRR |
|---|---|---:|---:|
| GPU | here | 52, 1.00, 0.86 | 52, 1.00, 0.86 |
| GPU | by the runner | 50, 0.95, 0.84 | 52, 1.00, 0.85 |
| CPU | here | 51, 0.98, 0.88 | 52, 1.00, 0.88 |
| CPU | by the runner | 49, 0.93, 0.85 | 52, 1.00, 0.86 |

- **What changed:** the same message sent twice takes one place; keywords also find the words they begin ("erro" finds "error"); and a question with a filter, such as a person or "print", also ranks by the topic's words.
- **Rejection** stays at 1.00 in all of them, and the calibration set does not change.
- **As the history grows,** recall is the same with 1 k and 10 k events (0.98 and 0.95) and the MRR drops from 0.84 to 0.83.
- **Time:** the prefixes add ~5 ms to a keyword search over 100 k events (241 to 246 ms, with common words). A question with a filter and a topic now makes that search too.
- **Limit:** past `retrieval.max_filtered_events` (1000), a filtered question still ranks by meaning alone.
- The suite runs with both sets of descriptions, and fails if a question passes with only one of them.

## `top_k` and thresholds

> Quality: `go tool mage eval` (`TestRetrievalSweepWithModel`) · Time: `go tool mage bench` and `GO_TAGS= go tool mage bench` (`BenchmarkColdAskTopK`, warm page cache) · 2026-09-30 · `f4e5379`

`top_k` is how many events search hands to the model. More events raise the chance that the answer is there, but the model has to read all of them before answering.

| `top_k` | recall | MRR | rejection | `ask` CPU | `ask` GPU |
| ---: | ---: | ---: | ---: | ---: | ---: |
| 4 | 0.93 | 0.86 | 1.00 | 7.65 s | 1.44 s |
| **6 (default)** | **1.00** | **0.87** | **1.00** | **9.71 s** | **1.56 s** |
| 8 (v0.0.0) | 1.00 | 0.88 | 1.00 | 11.92 s | 1.62 s |
| 12 | 1.00 | 0.88 | 1.00 | 16.47 s | 1.76 s |

- **`top_k` = 6:** the smallest value that loses no recall. With 8 the MRR rises by 0.01 and `ask` on CPU gets 2.2 s slower.
- **Thresholds:** `max_distance` changes nothing between 0.68 and 0.76. With `max_best_distance` 0.63, rejection on the calibration set drops to 0.89 (one unanswerable question gets through). Calibration puts the cut between the worst event of an answerable question (0.596) and the best event of an unanswerable one (0.624). The current 0.61 is inside that range. On CPU the range was 0.606–0.621 on 2026-09-27; the vectors differ in the third decimal.

## Retrieval as the history grows

> `go tool mage evalScale` (`bench/retrieval-scale.txt`) and the same with `SCALE_TOP_K=8` (`bench/retrieval-scale-top8.txt`) · 2026-12-29 · `be85226` · CUDA (GPU at 120 W)

The test set with the corpus padded with distractor events up to 1 k and 10 k events:

| events | `top_k` 6: recall / MRR / rejection | `top_k` 8: recall / MRR / rejection |
|---:|---|---|
| 1 k | 0.98 / 0.84 / 1.00 | 0.98 / 0.84 / 1.00 |
| 10 k | 0.95 / 0.83 / 1.00 | 0.95 / 0.83 / 1.00 |

v0.2.0, with 43 questions instead of 53, gave 0.97 / 0.80 / 1.00 and 0.94 / 0.80 / 1.00 with `top_k` 6.

The distractors are generated from fixed templates and are less varied than a real history, so the drop with size tends to be larger in practice.

## Reranking (phase 17, rejected)

> `go tool mage evalRerank` · 2026-09-27 · `ce1454b` · CUDA (GPU at 170 W) and CPU · not re-run: the reranker is not in use.

The top 30 of the hybrid search, after the distance cuts, were reordered by `bge-reranker-v2-m3` Q4_K_M (418 MB) and cut to 6:

| events | without reranker (recall / MRR) | with reranker (recall / MRR) | cost per question |
| ---: | ---: | ---: | ---: |
| 291 | 1.00 / 0.89 | 0.94 / 0.91 | 72 ms GPU, 567 ms CPU |
| 1 k | 0.94 / 0.83 | 0.94 / 0.91 | 61 ms GPU |
| 10 k | 0.94 / 0.83 | 0.94 / 0.91 | 58 ms GPU |

MRR went up, but recall on the test set fell from 1.00 to 0.94, and the criterion requires equal or better recall. On CPU, 0.57 s per question plus loading another 418 MB would eat a third of what `top_k` 6 saves.

## Question interpretation

> `go tool mage evalPlan` (`bench/plan-baseline.txt`) · 2026-10-11 · `b2fcc29` · CUDA (RTX 3060 at 120 W) · Qwen3.5-2B

Suite of 165 questions: 142 fully correct, 70 read by the rules alone, none of them wrong. The last three fields came with #24 (entities a picture shows, the image modality, widening through the relationships), with ten questions for them.

```mermaid
xychart-beta
  title "Planner accuracy per field (%), Qwen3.5-2B"
  x-axis ["mode", "days", "source", "people", "direction", "topic", "status", "entities", "modality", "related"]
  y-axis "accuracy (%)" 90 --> 100
  bar [96, 100, 96, 99, 98, 95, 100, 99, 100, 100]
```

| Field | Correct | Wilson 95% |
|---|---:|---|
| `mode` | 159/165 | 92%–98% |
| `days` | 165/165 | 98%–100% |
| `source` | 159/165 | 92%–98% |
| `people` | 163/165 | 96%–100% |
| `direction` | 162/165 | 95%–99% |
| `topic` | 157/165 | 91%–98% |
| `status` | 165/165 | 98%–100% |
| `entities` | 164/165 | 97%–100% |
| `modality` | 165/165 | 98%–100% |
| `related` | 165/165 | 98%–100% |

On 2026-09-30, with 155 questions and seven fields, `mode` was 149, `source` 147, `people` 150, `direction` 150 and `topic` 151. The longer prompt of #24 moved `topic` by a few questions on the old cases (148/155), within the interval; the model still reads "o João aparece" and "fotos do João" as João being the sender. The most frequent errors are message listings read as a question to answer (`mode`) and a topic left out or rewritten. The comparison with other models is under [History](#history).

## `ask` latency per stage

> `go tool mage bench` and `GO_TAGS= go tool mage bench` (`BenchmarkEmbedEvent`, `BenchmarkPlanQuestion`, `BenchmarkAnswer`) · 2026-09-30 · `f4e5379`

Each model warms up before the measurement. "Interpret the question" uses the model with a cold prompt cache and no saved state: it is the cost of a question the rules do not read. "Generate the answer" includes reading the evidence.

| Stage | GPU | CPU |
|---|---:|---:|
| embed one event | 3.1 ms | 32 ms |
| interpret the question | 1.49 s | 12.6 s |
| read the evidence and generate the answer | 0.47 s (20 tokens) | 10.9 s (34 tokens) |

The planner prompt has ~2 k tokens of instructions and examples, and llama.cpp's grammar sampler is slow per token.

## A full `ask`

> `go tool mage bench` and `GO_TAGS= go tool mage bench` (`BenchmarkColdAsk`) · 2026-09-30 · `f4e5379`

From start to the first token of the answer, loading both models. The question is read by the model decoding the whole prompt, by the model with the saved prompt state, or by the rules, with no model.

```mermaid
---
config:
  themeVariables:
    xyChart:
      plotColorPalette: "#9ca3af, #2563eb, #16a34a"
---
xychart-beta
  title "ask to first token, CPU (s)"
  x-axis ["warm cache", "cold cache"]
  y-axis "s" 0 --> 30
  bar [22.7, 27.2]
  bar [14.4, 19.0]
  bar [9.8, 14.5]
```

```mermaid
---
config:
  themeVariables:
    xyChart:
      plotColorPalette: "#9ca3af, #2563eb, #16a34a"
---
xychart-beta
  title "ask to first token, GPU (s)"
  x-axis ["warm cache", "cold cache"]
  y-axis "s" 0 --> 10
  bar [3.04, 7.65]
  bar [2.77, 7.28]
  bar [1.56, 5.86]
```

Grey: model, whole prompt decoded. Blue: model with saved state. Green: rules.

- **CPU:** the saved state cuts 36% of `ask` with a warm cache (22.7 → 14.4 s), and the rules 57% (→ 9.8 s). What is left is almost all the model reading the evidence before answering. On 2026-09-27 it was 24.8 / 16.5 / 12.0 s.
- **GPU:** the gain is smaller in seconds (3.04 → 2.77 → 1.56 s), and the cold cache dominates: reading the models from disk adds ~4.5 s.
- **Saved state:** a 98 MB file in `~/.cache/cade/prompt-state/`, written on the first question that goes to the model.
- **Rules:** they read 69 of the 155 questions of the plan suite. A task listing or report read by them does not even load a model.

## `ask` with the models kept loaded (#109)

> `go test -tags sqlite_fts5,cuda -run '^$' -bench 'LoadedAsk|ColdAsk$' -benchtime 10x ./internal/benchmarks` (3x with a cold cache) and the same without `,cuda` (3x and 2x), with `CADE_TEST_EMBEDDING_MODEL` and `CADE_TEST_GENERATION_MODEL` (raw output in `bench/daemon.txt` and `bench/daemon-cpu.txt`) · 2026-12-29 · `a04623d` · GPU at 120 W

What a daemon that keeps both models in memory would save, from start to the first token. The rule for building it was set before measuring: at least 50% less time on the GPU with a warm cache.

| To the first token | Cold cache | Warm cache | Models loaded | Cut (warm) |
|---|---:|---:|---:|---:|
| GPU, question read by the rules | 7.81 s | 1.80 s | 0.39 s | **−78%** |
| GPU, question read by the model | 7.82 s | 2.38 s | 0.97 s | **−59%** |
| CPU, question read by the rules | 17.3 s | 11.0 s | 10.0 s | −9% |
| CPU, question read by the model | 27.0 s | 17.4 s | 18.3 s | none |

- **GPU:** loading is most of a warm `ask`, so the daemon passes the rule. It holds 2.2 GB of GPU memory and 1.5–1.7 GB of RAM while idle.
- **CPU:** almost all the time is the model reading the text, which a daemon does not avoid. It is not worth 2.5–2.8 GB of RAM there.
- **Grammar shortcut:** before it, a question read by the model took 3.96 s warm and 2.62 s with the models loaded, a cut of only 34%.

## Database

> `go tool mage bench` (`internal/storage/sqlitestore`) · 2026-10-01 · `1cce1cd` · database on tmpfs, synthetic events, `int8` vectors (#66). These numbers do not depend on CPU or GPU build.

| Measure | 1 k | 10 k | 100 k |
|---|---:|---:|---:|
| vector search, no filter (ms) | 1.1 | 8.9 | 84.2 |
| vector search, Teams only (ms) | 0.45 | 3.5 | 31.6 |
| vector search, one day (ms) | 0.25 | 2.0 | 19.4 |
| search for common words, FTS5 (ms) | 1.5 | 9.0 | 76.4 |
| search for a hash prefix (ms) | 0.10 | 0.08 | 0.11 |
| read one day (ms) | 0.05 | 0.16 | 0.71 |
| read everything (ms) | 2.5 | 32.5 | 378.3 |
| person with no period, read everything and filter in Go (ms) | 3.6 | 39.1 | 452.8 |
| person with no period, filter in SQL (ms) | 0.28 | 0.91 | 8.6 |
| direction with no period, count + vector search (ms) | 2.0 | 12.5 | 91.5 |
| chunk vectors of 1,000 events (ms) | 33 | 40 | 56 |
| bytes per event | 1,651 | 1,507 | 1,490 |

```mermaid
---
config:
  themeVariables:
    xyChart:
      plotColorPalette: "#2563eb, #f97316, #16a34a"
---
xychart-beta
  title "Vector search (ms)"
  x-axis ["1 k events", "10 k", "100 k"]
  y-axis "ms" 0 --> 90
  line [1.1, 8.9, 84.2]
  line [0.45, 3.5, 31.6]
  line [0.25, 2.0, 19.4]
```

Blue: no filter. Orange: Teams only. Green: one day.

- **Vector search:** grows linearly with the history, because sqlite-vec compares against every vector; filters reduce the work. The same day in `float32`, before #66, it was 114, 70 and 58 ms at 100 k events ([Vectors in `int8`](#vectors-in-int8-66)).
- **Word search:** the synthetic corpus repeats the same few words in almost every event, so this is the worst case.
- **Person with no period:** the question used to load the whole history and filter in Go (453 ms and 187 MB allocated at 100 k events). With the filter in SQL it takes 8.6 ms and 0.7 MB.
- **Saving an event:** 0.28 ms in its own transaction (`BenchmarkSaveEvent`) and 0.14 ms in a batch of 200 (`BenchmarkSaveEventInBatch`). On tmpfs `fsync` costs nothing; the effect of batches on disk is under [Disk writes during ingestion](#disk-writes-during-ingestion-51).

## Size per table (#40)

### Synthetic history

> `go tool mage bench` (`BenchmarkTableSize`, `internal/storage/sqlitestore`, compiled with `sqlite_dbstat`) · 2026-10-01 · `1cce1cd` · same synthetic events as [Database](#database).

Bytes per event of each table, with its internal tables and its indexes; the sum is the `bytes per event` of [Database](#database).

| Table | What it holds | 1 k | 10 k | 100 k | % at 100 k |
|---|---|---:|---:|---:|---:|
| `chunk_embeddings` | chunk vectors (sqlite-vec) | 881 | 840 | 820 | 55.0 |
| `events` | event text and metadata | 549 | 526 | 531 | 35.7 |
| `chunks_fts` | word index (FTS5) | 107 | 83 | 83 | 5.6 |
| `chunks` | text chunks of each event | 53 | 41 | 44 | 2.9 |
| `event_people` | people of each event | 20 | 13 | 12 | 0.8 |
| `file_modifications` | date and size of each file version | 8 | 0.8 | 0.1 | 0.0 |
| other | settings, forgotten events | 20 | 2 | 0.2 | 0.0 |

- **Vectors:** ~0.8 KB of the ~1.5 KB per event at every size; 768 `int8` dimensions take 768 bytes on their own. In `float32`, before #66, they were ~3.1 KB of ~3.8 KB (82%).
- **Fixed cost:** `file_modifications` and other are one or two empty pages, so they shrink per event as the history grows. The synthetic history has no files; in the real history below they are 0.3 MB together.

### Real history

> `sqlite3 -readonly ~/.local/share/cade/cade.db` with the query below · 2026-09-30 · the reference machine's real history: 238,720 events, 246,488 chunks, 1.26 GB.

```sql
SELECT CASE
    WHEN name LIKE 'chunk_embeddings%' THEN 'chunk_embeddings'
    WHEN name LIKE 'chunks_fts%' THEN 'chunks_fts'
    WHEN name LIKE 'events%' OR name = 'sqlite_autoindex_events_1' THEN 'events'
    WHEN name LIKE 'chunks%' OR name = 'sqlite_autoindex_chunks_1' THEN 'chunks'
    WHEN name LIKE 'event_people%' THEN 'event_people'
    ELSE 'other' END AS table_name,
  round(sum(pgsize) / 1048576.0, 1) AS mb,
  round(100.0 * sum(pgsize) / (SELECT sum(pgsize) FROM dbstat), 1) AS pct
FROM dbstat GROUP BY table_name ORDER BY mb DESC;
```

Each table includes its internal tables and its indexes.

| Table | What it holds | MB | % |
|---|---|---:|---:|
| `chunk_embeddings` | chunk vectors (sqlite-vec) | 960.1 | 79.8 |
| `events` | event text and metadata | 203.4 | 16.9 |
| `chunks_fts` | word index (FTS5) | 22.8 | 1.9 |
| `chunks` | text chunks of each event | 9.8 | 0.8 |
| `event_people` | people of each event | 6.0 | 0.5 |
| other | settings, modified files, forgotten events | 0.3 | 0.0 |

Vectors are 4/5 of the database: ~4.0 KB per chunk, for 768 `float32` dimensions that take 3 KB on their own.

## Space levers (#40)

Each way of keeping more history in less space, measured on the reference machine's real history (1,242.4 MB of pages, 238,834 events, 246,602 chunks) and on the synthetic one. 2026-09-30.

### Vector formats

> `go tool mage bench` (`BenchmarkVectorFormat`: 100 k synthetic vectors, unfiltered search, in memory) · `CADE_SPACE_DB=~/.local/share/cade/cade.db go test -tags sqlite_fts5 -run TestQuantizationOverlap -v ./internal/storage/sqlitestore` (61,706 real vectors, 250 real chunks as queries) · `internal/storage/sqlitestore`.

| Format | Bytes per vector | Search, 100 k (ms) | Exact top-10 kept |
|---|---:|---:|---:|
| `float32` (until #66) | 3,109 | 78 | 1.000 |
| `int8`, sqlite-vec scale (`unit`) | 794 | 72 | 0.955 |
| `int8`, scaled per vector (since #66) | 794 | 73 | 0.994 |
| `bit` | 119 | 4.5 | 0.758 |
| `bit`, top-100 rescored in `float32` | 119 + 3,109 | — | 0.972 |

- **Scaled `int8`:** each vector is multiplied by 127 over its largest component before rounding; cosine ignores the scale. sqlite-vec's `unit` scale maps [-1, 1], but normalized 768-dim vectors rarely pass ±0.2, so most of the 256 levels go unused.
- **`bit`:** 16× faster, but loses a quarter of the top-10; rescoring recovers it only by keeping the `float32` too, which saves no space.
- **Queries:** real chunks, not question embeddings. The retrieval suite (`go tool mage evalRetrieval`) is the acceptance of [#66](https://github.com/Chipskein/cade/issues/66).

### Empty slots, repeated text and text size

> `sqlite3 -readonly ~/.local/share/cade/cade.db` with the queries below · zlib level 6 per row in Python, `zstd -19` over the whole dump.

```sql
-- vec0 slots and live vectors
SELECT count(*), sum(size) FROM chunk_embeddings_chunks;
SELECT count(*) FROM chunk_embeddings_rowids;
-- chunks of events whose text another event already has
SELECT count(*) FROM chunks c JOIN events e ON e.id = c.event_id
WHERE e.id NOT IN (SELECT min(id) FROM events GROUP BY content_hash);
-- text per source
SELECT source, count(*), count(DISTINCT content_hash), sum(length(content)), sum(length(metadata))
FROM events GROUP BY source;
```

| | Measured |
|---|---|
| vec0 slots / live vectors | 335,872 / 246,602: 89,270 empty (27%), left by `reindex`, `forget` and the secrets migration; vec0 never reuses them and `VACUUM` does not reach inside its blobs |
| events / distinct texts | 238,834 / 124,273; browser alone 161,366 / 52,236 |
| chunks of repeated text | 114,846 of 246,602 (47%): the vector is reused at ingestion, but stored again |
| `content` + `metadata` | 39.8 + 69.5 MB; zlib per row 26.4 + 48.2 MB (−31%); `zstd -19` over everything 7.0 MB |
| `file` + `git` text | 16.5 MB of `content` (1.3% of the database) |
| older than 12 months | 53,962 events (23%) |

### Verdict

Gains are on the real history (1,242.4 MB); each row assumes the ones above it are done.

| Lever | Space | Search | Ingestion | Decision |
|---|---:|---|---|---|
| Compact the vector table (drop empty slots) | −262 MB (−21%) | same results; fewer blocks to scan | none | done: [#65](https://github.com/Chipskein/cade/issues/65), [measured](#vector-compaction-65) |
| One set of chunks and vectors per text | −337 MB of vectors, ~−11 MB of FTS5 (−28%) | copies stop taking top-k slots; the source and period filters need a new design | fewer writes | [#67](https://github.com/Chipskein/cade/issues/67) |
| Scaled `int8` vectors | −288 MB (−59% if done alone: −734 MB) | 0.994 of the top-10, same latency | one pass over 768 values per vector | done: [#66](https://github.com/Chipskein/cade/issues/66), [measured](#vectors-in-int8-66) |
| Compress text per row | −33 MB (−3%) | FTS5 unaffected (contentless); every read decompresses, and the SQL filters on `metadata` (people, image hash) stop working | compress per event | no: reassess once vectors shrink |
| Keep only a reference for `file` and `git` | −16 MB (−1%) | a citation breaks if the repository moves or the file changes | none | no |
| `bit` vectors for events older than 12 months | ~−19 MB after `int8` | loses a quarter of the top-10 in old history | none | no |

With the three chosen, vectors go from 985 MB to ~99 MB and the database from ~1.24 GB to ~0.35 GB, ~1.5 KB per event. Text (`events`, 157 MB) then becomes the largest table, so compression is measured again after them.

## Vector compaction (#65)

> `cade compact` on a copy of the reference machine's real history (`sqlite3 .backup`, NVMe) · 2026-10-01 · commit `372d390` · CPU build, no model loaded · blocks and file read with the queries of [Space levers](#space-levers-40), plus `PRAGMA freelist_count` · search: 54 stored vectors as queries, top-6, no filter, 3 rounds, median.

Since the reindex of that morning, ingestion had already left 15% of the positions empty, and the reindex itself had left its dropped table as free pages, because it did not `VACUUM` then.

| | Before | After `cade compact` |
|---|---:|---:|
| vec0 blocks / positions | 480 / 491,520 | 407 / 416,768 |
| live vectors | 415,963 | 415,963 |
| empty positions | 75,557 (15%, 221.4 MB) | 805 (0.2%), the last block's tail |
| free pages | 256,645 (1,002.5 MB) | 0 |
| file | 2,949.5 MB | 1,715.7 MB (−42%) |
| unfiltered search, median | 507–516 ms | 466 ms (−9%) |
| time | — | 91 s |

- **Blocks:** 407 = ceil(415,963 / 1,024), the acceptance of #65. `PRAGMA integrity_check` is `ok`.
- **Same search:** the 54 queries return the same distances in the same order. Where a UID changed, it sits at a tied distance, almost always 0: a copy of a repeated text, whose order among the ties follows its position in the blocks.
- **Where the space came from:** most of it, 1,002.5 MB, was the free pages; the reindex now ends with a `VACUUM`, so only the 221.4 MB inside the blocks are left for `cade compact`.
- **Time:** 91 s. Reading the `embedding` column through vec0 opens the whole 3 MB block once per row and took 174 s of the first version's 258 s; the compaction now reads each block once from vec0's shadow tables. What is left: reinserting into vec0 (~54 s) and `VACUUM` (~28 s). A reindex of the same vectors takes hours of GPU.
- **Disk:** the rewrite holds a copy of the vectors (~1.3 GB here) until the `VACUUM`.

## Vectors in `int8` (#66)

> Synthetic: `go tool mage bench` (`internal/storage/sqlitestore`), `float32` on `f84b170` and `int8` on `1cce1cd`, the same day · quality: `go tool mage evalRetrieval` · real history: migration 11 on a copy of the reference machine's compacted history (the file measured in [Vector compaction](#vector-compaction-65)), NVMe, blocks and file read with the queries of [Space levers](#space-levers-40) · search: 51 stored vectors as queries (each `chunk_id` that is a multiple of 7,717), top-6, no filter, 3 runs, median · 2026-10-01.

Each vector is stored as 768 `int8` values, scaled by its own largest component so that ±127 covers its range; the query is quantized the same way.

| Synthetic, 100 k events | `float32` | `int8` |
|---|---:|---:|
| bytes per event | 3,805 | 1,490 (−2,315) |
| vector search, no filter (ms) | 113.8 | 84.2 |
| vector search, Teams only (ms) | 70.4 | 31.6 |
| vector search, one day (ms) | 58.3 | 19.4 |
| chunk vectors of 1,000 events (ms) | 202 | 56 |

| Real history | Before (`float32`) | After migration 11 |
|---|---:|---:|
| file | 1,799.0 MB | 837.5 MB (−53%) |
| vec0 blocks / live vectors | 407 / 415,963 | 407 / 415,963 |
| search with no filter, median | 433 ms | 324 ms (−25%) |
| top-6 kept | — | 305 of 306 (0.997) |
| time | — | 28 s, 4 s of them the backup copy |

- **Retrieval suite:** recall 1.00, MRR 0.87, rejection 1.00, 32 of 32 correct, the same as in `float32`; the `top_k` sweep gives the same table as in [`top_k` and thresholds](#top_k-and-thresholds), and the calibration the same 0.596 / 0.624, so `max_best_distance` 0.61 stays.
- **Same search on the real history:** 49 of the 51 queries return the same chunks in the same order; each distance moves by at most 0.0005 (0.0001 on average). `PRAGMA integrity_check` gives `ok`.
- **Faster:** probably because the blocks are a quarter of the size, so the scan reads a quarter of the memory; in memory, with no I/O, `BenchmarkVectorFormat` gains less (78 → 73 ms).
- **Migrated = ingested again:** the migration encodes each stored `float32` vector exactly as ingestion encodes a new one, so a migrated v0.1.0 database holds the same vectors as one ingested from scratch, and the suite above covers it.
- **Disk during the migration:** the backup copy (as large as the database, 1.8 GB here) plus the staged `int8` vectors until the `VACUUM`.

## One set of chunks per text (#67)

> Filters: `go tool mage bench` (`BenchmarkSharedChunkFilters`, synthetic, in memory, 768 dimensions, k = 24, `f5e3915`) · quality: `go tool mage evalRetrieval` (`ba2c39d`, CUDA) · real history: migrations 12–14 on a copy of the file measured in [Vectors in `int8`](#vectors-in-int8-66) (version 11, 837.5 MB), NVMe, tables measured with `dbstat` · search: 38 stored vectors as queries (each `chunk_id` that is a multiple of 7,717 and is still there after the migration), the same on both files, top-6, 3 runs, median · 2026-10-01.

A text's chunks, vectors and keyword entries are stored once, keyed by its source and `content_hash`; its events find them through `events.content_hash`. A commit's hash and a file's path, which belong to the event and not to its text, have their own keyword index.

### Where the period filter goes

A text's events may be years apart (0.4 days at the median, 133 at p90 and 613 at p99 in the real history), so its vector has no single date. No text of the real history is in two sources, so the source stays a vec0 column. Synthetic history with that shape, 50 k texts:

| Filter | After the KNN | First and last date in vec0 | `text_id IN (…)` | Per event (before) |
|---|---:|---:|---:|---:|
| none | 37.6 ms | 38.1 ms | 66.2 ms | 62.3 ms |
| Teams only | 12.6 ms | 11.6 ms | 39.2 ms | 18.1 ms |
| one day | 346.8 ms, 1.1 of 21 texts | 4.4 ms | 5.4 ms | 6.3 ms |
| one month | 236.0 ms | 8.6 ms | 9.8 ms | 14.8 ms |
| one year | 76.8 ms | 23.3 ms | 36.5 ms | 37.7 ms |

- **Chosen: first and last date in vec0.** The KNN keeps the texts whose range overlaps the period, the events decide, and k widens (×4, up to sqlite-vec's 4,096) until k texts have an event inside it. Exact (CA9.1) and the fastest for every filter.
- **After the KNN** loses texts: in a one-day period, k reaches 4,096 before 21 texts with an event that day show up.
- `TestSharedChunkDesignsMatchTheScan` checks that the three designs return the exact top-k of a full scan.

### Real history

| | Before (version 11) | After migrations 12–14 |
|---|---:|---:|
| events / distinct texts | 269,999 / 152,504 | 269,999 / 152,504 |
| chunks / vectors | 415,963 / 415,963 | 295,350 / 295,350 |
| vec0 blocks | 407 | 289 |
| file | 837.5 MB | 767.4 MB (−8%) |
| vector blocks | 305.6 MB | 217.0 MB |
| keyword index (`chunks_fts`) | 63.7 MB | 54.3 MB |
| `chunks` and its indexes | 17.0 MB | 47.5 MB |
| hash and path index (`event_identifiers_fts`) | — | 5.2 MB |
| search, no filter | 334 ms | 238 ms (−29%) |
| search, one day | 74 ms | 60 ms (−19%) |
| search, one month | 159 ms | 124 ms (−22%) |
| time | — | 53 s, with the backup copy |

- **One set per text:** the 152,504 texts have 152,504 sets of chunks, no event with text is left without them, and `PRAGMA integrity_check` gives `ok`.
- **Retrieval suite:** recall 1.00, MRR 0.87, rejection 1.00, redundancy 0.00, 32 of 32 correct, the same as before; the `top_k` sweep gives the same table.
- **Less than the estimate:** #40 estimated −337 MB on the `float32` database; with `int8` (#66) the vectors removed weigh a quarter of that, 88.6 MB. And `chunks` now carries each text's key (source and the 64-character `content_hash`) and a unique index on it: +30.5 MB, plus 5.2 MB for the hash and path index. A table of texts with an integer id would take part of it back; not measured.
- **Hits:** k counts texts, and a text found becomes one hit per event with it in the source and period (7.3 hits per query with no filter). With the three texts that have the most events as queries, a query returns ~4,900 hits: 266 ms with no filter (before: 336 ms) and 87 ms for one day (before: 74 ms).

## Disk writes during ingestion (#51)

> Manual measurement, no mage target · 2026-09-30 · commits `d963b97`–`11020d0` · CUDA · Kingston A400 with ext4 (not tmpfs)

To reproduce: write a `config.json` with `database_path` in an empty directory, point `XDG_CONFIG_HOME` at it, run `cade ingest git` on the cade repository and `cade ingest file ~/Downloads` with images off, and read `write_bytes` from `/proc/PID/io` before the process exits. Mean of two interleaved runs, 2,287 new events.

```mermaid
xychart-beta
  title "Written to disk per new event (KB)"
  x-axis ["one transaction per event", "batches of 50", "batches of 200", "batches of 1,000"]
  y-axis "KB" 0 --> 160
  bar [156.3, 48.7, 43.4, 41.4]
```

| Writes | Written (MB) | KB per event | Database (MB) | Time (s) |
|---|---|---|---|---|
| one transaction per event (before) | 357.4 | 156.3 | 26.6 | 59.3 |
| batches of 50 | 111.3 | 48.7 | 26.4 | 58.4 |
| **batches of 200** (chosen) | 99.2 | 43.4 | 26.6 | 55.7 |
| batches of 1,000 | 94.7 | 41.4 | 26.6 | 54.9 |
| batches of 200 with `synchronous=NORMAL` | 101.4 | 44.3 | 26.6 | 56.7 |

- Batching cuts writes by ~3.6× without making it slower; the variation between runs (±4 s) is larger than the difference between batch sizes.
- From 200 to 1,000 writes drop only 5%, and an interruption would lose up to 5× more events to redo; hence 200 (`eventsPerCommit`).
- A batch is also committed after being open for 2 s (`batchMaxAge`), below the 5 s another command waits for the database.
- `synchronous=NORMAL` changed nothing because it was already the mode in use: `go-sqlite3` is compiled with `SQLITE_DEFAULT_WAL_SYNCHRONOUS=1`.
- A second ingestion with nothing new writes ~0.1 MB, before and after.

## Encrypted database (#111)

> `go test -tags sqlite_fts5 -run '^$' -bench EncryptedSearch -benchtime 10x -count 3 ./internal/storage/sqlitestore` (`BenchmarkEncryptedSearch`, raw output in `bench/encrypted-database.txt`) · 2026-10-13 · `79bce47` · 100 k synthetic events, database on tmpfs, median of 3 · conversion: `cade encrypt --yes` and `cade decrypt --yes` on a copy of the real history (1.5 GB, NVMe), 3 runs each.

**Warm** repeats the query on one connection. **Cold** opens a new connection for each query, as each `cade ask` is a new process whose SQLite cache starts empty; the system's file cache stays warm in both. **Open** includes the key derivation (PBKDF2 of the chacha20 cipher), not the vault.

| ms | plain | encrypted, 256 MB cache (what `cade` uses) | encrypted, SQLite's 2 MB |
|---|---:|---:|---:|
| open | 0.25 | 26.2 | 26.1 |
| vector search, no filter, warm | 83.9 | 99.0 (+18%) | 271.2 |
| vector search, no filter, cold | 83.4 | 289.3 | 272.4 |
| common words, FTS5, warm | 216.8 | 163.0 (−25%) | 1,007.7 |
| common words, FTS5, cold | 214.2 | 304.3 | 1,016.2 |

- **`cache_size`:** a keyed open sets 256 MB (`_cache_size=-262144`). With SQLite's 2 MB, every search decrypts its pages again, even warm (1.0 s for the word search). 256 MB is a ceiling, not an allocation: the cache grows only with the pages read.
- **A cold `ask`:** open plus one search of each kind is 298 ms plain and 620 ms encrypted, **+322 ms** at 100 k events, against ~8.5 s for a GPU `ask`. Most of it is decrypting the pages on first read.
- **The vault adds its own time:** on Linux, `systemd-creds --user` takes **0.83 s** to unseal the key on every command, with the TPM or with the host key alone (`--with-key=host`), so a cold `ask` costs about 1.15 s more in all. The Keychain and DPAPI were not measured (#110).
- **Conversion of the real history (1.5 GB):** `cade encrypt` 10.3–10.7 s, `cade decrypt` 11.1–11.2 s, each with its full copy from before. The encrypted file came out at 1,504.8 MB, from 1,508.2 MB plain, and kept that size in later runs; a decrypted database keeps the 32 bytes per page the cipher reserves (header offset 20).
- **Reading one day of that history** (16,700 events, `timeline`): 0.16 s plain, 1.4 s encrypted, 0.85 s of which is `systemd-creds`.

## Syncing computers (#124)

> `go test -tags sqlite_fts5 -run '^$' -bench 'BenchmarkSync$' -benchtime 1x -count 3 ./internal/syncdata` (raw output in `bench/sync.txt`) · 2026-12-29 · branch of #124 · 10,000 synthetic messages of 20 to 39 words, one 768-dimension `int8` vector each, database on tmpfs

What crosses, compressed, and how long the receiving computer takes to store it. The network is not counted.

| 10,000 events | Sent | Stored in | Computing the vectors again |
|---|---:|---:|---:|
| with vectors (what `cade` does) | 8.0 MB | 4.9 s | none |
| without vectors | 0.6 MB | 3.0 s | ~5 min on the CPU, ~31 s on the GPU (120 W) |

- **Vectors go along:** they are almost all of what is sent, but 7.4 MB take under a second on a home network, against minutes of CPU. They are left out when the two computers use different embedding models.
- **The text compresses too well here:** the synthetic messages draw from 24 words. Expect more than 0.6 MB from real ones; the vectors are random numbers, which do not compress, so their share is close to real.
- **A second sync with nothing new** sends no event.
- **Cost on every ingestion:** recording what changed takes `BenchmarkSaveEventInBatch` from 337–357 µs to 360–374 µs per event (3 runs of 3,000), about 23 µs or 6–7% more. The embedding of the same event takes milliseconds.
- **Binary (CPU build):** 33.2 MB before and 38.0 MB after, +4.8 MB, most of it Go's network and TLS code.

## Image description

> `go tool mage bench` and `GO_TAGS= go tool mage bench` (`BenchmarkDescribeImage`) · quality: `go tool mage eval` (`TestCaptionSuiteWithModel`) · 2026-09-30 · `f4e5379`

A 1920 × 1080 terminal screenshot with 10 lines (~680 bytes of reply), scaled down to the given longest side and described by Qwen3.5-2B with the `mmproj`. Includes decoding, scaling, encoding the image and generating the description.

| Longest side | GPU | CPU |
|---|---:|---:|
| 512 px | 1.44 s | 15.0 s |
| 768 px | 1.68 s | 18.5 s |
| **1024 px (default)** | **1.80 s** | **20.8 s** |
| 1536 px | 2.28 s | 35.7 s |

- **Why 1024 px:** at 512 px the transcription loses a line and swaps file names; from 768 px on it comes out complete. 1024 px leaves room for real screenshots with smaller fonts. Without scaling, a full-HD screenshot becomes ~2,000 tokens and does not fit `vision.context_tokens` (2048).
- **Folder with 1,000 screenshots:** ~30 min on the GPU and ~6 h on the CPU; with the default of 50 per `ingest`, that is 20 runs.
- **Memory:** generator + `mmproj` take 2.6 GB of VRAM in the CUDA build and 2.7 GB of RAM in the CPU build. The embedder is not loaded at the same time.
- **Quality:** 8 images from `testdata/images`, coverage 1.00 of the required words (minimum 0.90), no secret left after masking.

## PDFs

> `go test -tags sqlite_fts5,cuda -run '^$' -bench 'ReadPDFPage|DescribeScannedPage' -benchtime 5x -benchmem ./internal/benchmarks` and the same without `,cuda`, with `CADE_TEST_GENERATION_MODEL` and `CADE_TEST_VISION_PROJECTOR` (raw output in `bench/pdf.txt`) · quality: `go tool mage eval` · 2026-11-03 · `2804f4b`

Measured with the GPU at its default 170 W, not the 120 W of the other sections.

| Per page | GPU | CPU |
|---|---:|---:|
| Reading a page of text (45 lines, ~3.8 KB) | 0.42 ms | 0.50 ms |
| Embedding that page (~4 chunks, at the [3.1 and 32 ms per event](#memory) above) | ~12 ms | ~130 ms |
| **Reading and describing a scanned page** | **1.28 s** | **18.5 s** |

- **Reading costs almost nothing;** what a page of text costs is embedding it. The limit of 500 pages holds a PDF to about 6 s on the GPU and a minute on the CPU.
- **Scanned pages** cost the same as an image, and share its limit of 50 per `ingest`. A scan of 200 pages takes ~4 min on the GPU and ~1 h on the CPU, over 4 runs.
- **The memory of a read** is the whole file, plus about 190 KB per page of text and 54 MB per scanned page decoded. Hence the limit of 64 MiB per file.
- **Reader quality:** compared with `pdftotext` on 389 real PDFs, 340 of the 343 with text recovered at least 95% of its words, and all 97 scanned pages decoded (`spfdtextextractor` v0.1.0, before release; the PDFs are private, so this one number has no command beside it). The sample had no CCITT, JBIG2 or encrypted file; those are covered by synthetic tests only.
- **Retrieval:** the suite gains 2 PDF cases and 1 injection case; on the test set, recall 1.00, MRR 0.84, rejection 1.00, with the plan fully right on 142 of 165 questions, as before.

## Audios

> Cost: `go test -tags sqlite_fts5,cuda -run '^$' -bench Audio -benchtime 5x -benchmem ./internal/benchmarks` and the same without `,cuda` (3x), with `CADE_TEST_AUDIO_MODEL` and `CADE_TEST_AUDIO_PROJECTOR` · word error rate: `go test -tags sqlite_fts5,cuda -run ErrorRateOnFLEURS -v ./internal/transcription`, with `CADE_FLEURS_DIR` too (raw output in `bench/audio.txt`) · 2026-12-29 · `54638ff`

| Per minute of audio, Qwen3-ASR 1.7B | GPU | CPU |
|---|---:|---:|
| Decoding it, to learn its length | 0.01 s | 0.01 s |
| **Transcribing it** | **2.0 s** | **25.6 s** |
| Memory with the model loaded | 2.9 GB of VRAM | 2.9 GB of RAM |

| Word error rate, 100 clips per language | Portuguese | English | s per minute, GPU |
|---|---:|---:|---:|
| **Qwen3-ASR 1.7B Q8_0** (default, 2.5 GB) | **4.9%** | **3.7%** | 2.1 |
| Qwen3-ASR 0.6B Q8_0 (1.0 GB) | 7.3% | 5.1% | 1.1 |
| Whisper large-v3-turbo q5_0, on whisper.cpp (0.6 GB) | 5.0% | 4.8% | not measured |

- **Expect worse on your recordings.** The clips are from [FLEURS](https://huggingface.co/datasets/google/fleurs) (CC BY 4.0): one person reading a sentence, with little noise. A meeting with several voices, echo and people talking over each other was not measured.
- **Why the 1.7B:** the rule set before measuring was to keep the 0.6B unless the 1.7B lowered the error by 2 points in either language. It lowers Portuguese by 2.4, and the gap held on all 214 Portuguese sentences downloaded (5.1% against 7.5%). The 0.6B is over twice as fast on a CPU (~12 s per minute): point `audio.model_path` and `audio.projector_path` at it if that matters more.
- **Why not Whisper:** it is no better, and would add a second runtime beside llama.cpp, which already runs Qwen3-ASR.
- **The error rate is slightly pessimistic:** only case and punctuation are ignored, so "100%" for "one-hundred percent" counts as errors.
- **An hour of meeting** takes ~2 min on the GPU and ~26 min on the CPU. The default of 20 audios per `ingest` bounds the count, not the minutes: with long recordings on a CPU, lower `ingest.max_audios_per_run`.
- **Silence and noise:** given faint, steady noise, the 0.6B made up whole sentences, so a part whose volume varies by less than 4 dB never reaches the model. Every FLEURS clip tested varies by 13 dB or more, and by 4.6 dB even under added noise as loud as the voice; noise alone, by up to 3.2 dB.
- **Retrieval:** the suite gains 4 audio cases, one that nothing answers, and 2 plan cases. On the test set, recall 1.00, MRR 0.85 (0.84 before) and rejection 1.00; every case that passed before still passes.

`CADE_FLEURS_DIR` holds `pt_br/` and `en_us/`, each with the `test.tsv` of the dataset and, in `clips/`, the files of its `test.tar.gz`. These numbers used the clips at the start of each archive (298 and 448), one recording per sentence.

## Videos

> `go test -tags sqlite_fts5,cuda -run '^$' -bench 'ChooseFrames|DescribeVideo|TranscribeVideo' -benchtime 5x -benchmem ./internal/benchmarks` and the same without `,cuda` (2x), with `CADE_BENCH_VIDEO`, `CADE_TEST_GENERATION_MODEL`, `CADE_TEST_VISION_PROJECTOR`, `CADE_TEST_AUDIO_MODEL` and `CADE_TEST_AUDIO_PROJECTOR` (raw output and the recipe of the clip in `bench/video.txt`) · 2026-12-29 · `5842c8c`

| Per minute of 1080p video at 30 fps | GPU | CPU |
|---|---:|---:|
| Choosing the pictures (H.264), no model | 0.5 s | 0.5 s |
| Choosing and describing 2 pictures | 2.4 s | 34 s |
| Transcribing the speech | 2.1 s | 29 s |
| **All of it** | **4.6 s** | **63 s** |
| Memory with the vision model, then with the speech model | 2.6, then 2.8 GB of VRAM | 2.9, then 2.9 GB of RAM |

| Choosing the pictures, by codec | H.264 | H.265 | VP9 | AV1 |
|---|---:|---:|---:|---:|
| s per minute of video | 0.47 | 0.74 | 0.57 | 0.51 |

- **An hour of video** takes about 3.6 min on the GPU and 46 min on the CPU, estimated from the table: at most 60 pictures, plus the speech. The two models never load together.
- **The CPU numbers vary with the load of the machine.** They were taken with a browser open. The speech took 40 s per minute in one run and 29 s in the next, where an audio took 33 s; on a quieter machine an audio takes 25.6 s ([Audios](#audios)). The speech of a video costs what an audio costs.
- **What makes it cheaper:** a screen that does not change is described once, and `ingest.video_frames_per_minute` lowers the ceiling. A video with few key frames (common in browser recordings) costs more to decode, which was not measured here.
- **The decoders match ffmpeg:** 6,148 pictures of 23 clips in H.264, H.265, VP8, VP9 and AV1 came out identical, bit for bit.
- **Retrieval:** the suite gains a video found by its screen, one by its speech, and one question nothing answers. On the test set, recall 1.00, MRR 0.86 (0.85 before) and rejection 1.00; every case that passed before still passes. Image description coverage stays at 1.00.
- **Plan:** 145 of 169 questions fully right; the 165 of before stay at 142. The new miss is "em qual vídeo aparece o gráfico de vendas?", whose topic came back as "vídeo".
- **Not measured:** real meetings and screen recordings. The clip shows still pictures over a lecture.

## Faces

> `go tool mage evalFaces`, after `go tool mage faceModels` · Ryzen 5 5500, 6 cores · 2026-12-29 · `caf53b0`

| Per photo, decoding included | CPU |
|---|---:|
| No face | 0.18 s |
| Six faces | 0.56 s |

- **No GPU is used:** both models run in pure Go, on the CPU. Finding the faces takes about 80 ms, and each face found about 70 ms more.
- **Same person or not:** in NASA's photos (`testdata/faces`), two photos of the same person are at least 45% alike, and of different people at most 42%. `cade faces review` suggests from 36%, OpenCV's own threshold, which 1 of the 129 pairs of different people passes: that is why each suggestion is confirmed by you.
- **Same result as OpenCV:** the 128 numbers are 99.9% to 100% alike to the ones OpenCV computes with the same models.
- **Nothing found where there is no face:** no false face in the test images (`testdata/images`), and the six people of the crew photo are all found.
- **Retrieval:** the suite gains a photo that only a confirmed face answers. On the test set, recall 1.00, MRR 0.86 and rejection 1.00, as before; the plan stays at 145 of 169 questions fully right, and image description coverage at 1.00.
- **Expect worse on your photos.** These are few people, in good light, most of them facing the camera. Children, old photos, profiles and small faces were not measured.

## Memory

> `go test -tags sqlite_fts5,cuda -run '^$' -bench 'EmbedEvent|PlanQuestion|Answer' -benchtime 5x ./internal/benchmarks` and the same without `,cuda`, with `CADE_TEST_EMBEDDING_MODEL`, `CADE_TEST_GENERATION_MODEL` and `CADE_TEST_VISION_PROJECTOR` pointing at the models · 2026-09-30 · `f4e5379`

These three benchmarks run on their own because in `go tool mage bench` image description runs first, in the same process, and the RAM it leaves behind shows up in the `rss_MB` of the ones after it.

```mermaid
---
config:
  themeVariables:
    xyChart:
      plotColorPalette: "#2563eb, #f97316, #9ca3af"
---
xychart-beta
  title "Memory with the models loaded (MB)"
  x-axis ["embeddings only", "embeddings + generation"]
  y-axis "MB" 0 --> 2500
  bar [922, 1412]
  bar [328, 1948]
  bar [634, 2363]
```

Blue: process RAM, CUDA build. Orange: GPU memory, CUDA build. Grey: process RAM, CPU build, where the weights live in RAM.

## History

Numbers from earlier phases that no command today reproduces: the code of those phases no longer exists. They are a record of the path, not the current state.

### Retrieval quality per phase

> Retrieval suite of 2026-09-26 (24 test questions), measured at each phase; `bench/retrieval-baseline.txt` is the output from before phase 0.5.

```mermaid
---
config:
  themeVariables:
    xyChart:
      plotColorPalette: "#2563eb, #16a34a, #dc2626"
---
xychart-beta
  title "Retrieval quality per phase"
  x-axis ["baseline", "phase 0.5", "phase 1", "phase 2", "phase 3"]
  y-axis "value (0 to 1)" 0 --> 1
  line [0.80, 0.80, 0.80, 0.87, 1.00]
  line [0.74, 0.74, 0.74, 0.81, 0.88]
  line [0.17, 0.17, 0.00, 0.00, 0.00]
```

Blue: recall. Green: MRR. Red: redundancy. Rejection stayed at 1.00 in every phase.

### Recall by history size, per phase

```mermaid
---
config:
  themeVariables:
    xyChart:
      plotColorPalette: "#9ca3af, #2563eb, #16a34a"
---
xychart-beta
  title "Recall by history size"
  x-axis ["291 events", "1 k", "10 k"]
  y-axis "recall" 0.5 --> 1
  line [0.80, 0.73, 0.73]
  line [0.87, 0.80, 0.80]
  line [1.00, 0.93, 0.93]
```

Grey: baseline. Blue: after phase 2 (chunks). Green: after phase 3 (hybrid search).

### Planner with other models

> `go tool mage evalPlan` with `GENERATION_MODEL` pointing at another model · 2026-09-27 · `ce1454b` · 153 questions · `bench/plan-qwen2.5-3b.txt`, `plan-qwen3.5-4b.txt` (and `plan-qwen2.5-1.5b.txt`, 117 fully correct)

| Model | mode | days | source | people | direction | topic | status | fully correct |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Qwen2.5-3B (default up to v0.0.0) | 95% | 100% | 96% | 95% | 98% | 94% | 100% | 133 |
| Qwen3.5-2B (default) | 96% | 100% | 96% | 98% | 98% | 97% | 100% | 135 |
| Qwen3.5-4B (over the VRAM budget) | 98% | 100% | 99% | 99% | 99% | 99% | 100% | 146 |

With Qwen2.5-3B, an `ask` on CPU with a warm cache took 41.5 / 26.0 / 21.5 s (model / saved state / rules) and the saved state was ~55 MB.
