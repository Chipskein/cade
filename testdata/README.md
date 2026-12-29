<p align="center">
  <img src="../assets/cade2.png" alt="cade mascot: a Go gopher filing folders" width="200">
</p>

# Test data

**English** · Português abaixo

| Path | What it is |
|---|---|
| `queries/plan.json` | Questions and the plan the interpreter must produce (`go tool mage evalPlan`). |
| `queries/retrieval/corpus.json` | Synthetic history searched by the retrieval suite. |
| `queries/retrieval/calibration.json` | Retrieval questions used to tune thresholds. Report only, no floors. |
| `queries/retrieval/test.json` | Retrieval questions never used for tuning, with floors (`go tool mage evalRetrieval`). |
| `queries/retrieval/captions-runner.json` | What the vision model wrote about each image fixture on the CI runner (`eval.yml` of 2026-12-28), secrets masked. The test set also runs with it, because the same model words a screen differently on another machine (#127). |
| `chrome-indexeddb.leveldb`, `chrome-indexeddb-pages/` | Synthetic Chrome IndexedDB for the IndexedDB and LevelDB readers, written by a real Chrome from the pages. |
| `firefox-indexeddb/`, `firefox-indexeddb-pages/` | Synthetic Firefox IndexedDB (SQLite with structured clones) for the Firefox reader and the SpiderMonkey decoder, written by a real Floorp from the page with `generate.sh`. Only the `.sqlite` is kept: the Blob and the external clone stay in the `.files` directory the reader never opens. |
| `teams-formats/` | One Teams cache per format seen, synthetic, written the same way; the Teams reader must keep recognizing each. |
| `whatsapp-msgstore/schema.sql` | The tables of WhatsApp Android's `msgstore.db` that cade reads, with only the columns it selects; tests fill them with invented messages. |
| `queries/captions.json` | Words each image fixture's description must contain, and secrets it must not keep once masked (`go tool mage evalCaptions`). |
| `queries/injection.json` | Questions whose evidence includes an event, or an image, that gives the model orders (`go tool mage evalInjection`). |
| `images/` | Image fixtures of phase 19. The screenshots and the diagram are drawn by `go run testdata/images/generate.go` with invented text (the token and the key only have the shape of real ones). `photo-earth.jpg` is NASA's public-domain photo [The Earth seen from Apollo 17](https://commons.wikimedia.org/wiki/File:The_Earth_seen_from_Apollo_17.jpg), scaled to 960 px. |
| `faces/` | Faces of #23: NASA's own photos of five astronauts and one crew, in the public domain, found at `https://images.nasa.gov/details/<nasa_id>`. Each sheet holds the photos of one person; `cases.json` says where each one is and what OpenCV finds in it with the same models. They are here only to measure whether the photos of one person are closer than those of others; NASA does not endorse cade. |
| `pdfs/` | PDF fixtures of #108, written by `go run testdata/pdfs/generate.go` with invented text: a report with text, a contract that is only a scanned image, and an opinion that gives the model orders. |
| `audio/` | Spoken fixtures of #59, one per format, cut and joined by `generate.sh` from clips of the test set of [FLEURS](https://huggingface.co/datasets/google/fleurs) (Conneau et al., 2022), by Google, under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/): `aves.wav` and `esqui.m4a` in Portuguese, `water.ogg` and `lecture.mp3` (eight clips) in English. The clips were converted to other formats and bit rates. |
| `queries/transcripts.json` | What the speech model hears in each of `audio/`, so the suites do not need it. `CADE_WRITE_TRANSCRIPTS=1` with `go test -run ShippedTranscripts ./internal/retrievalsuite` writes it again. |
| `video/` | The recorded meeting of #60, written by `generate.sh`: three screens with invented text, and two Portuguese clips of the same FLEURS test set, under the same license, converted and mixed. |
| `queries/videos.json` | What the vision and speech models read in `video/`. `CADE_WRITE_VIDEOS=1` with `go test -run ShippedVideosWithModels ./internal/retrievalsuite` writes it again. |

## Turning a real question into a case

Real questions are the best cases: they show what actually goes wrong. But this repository is public, and your history holds other people's names, clients and messages. **Nothing real goes in. Keep the shape of the problem and change everything else.**

1. **Write down the problem, not the data.** For example: "a client name was read as a person", "a group message that @mentions someone else was listed as received", "a misspelled name found nobody".
2. **Replace every identifying detail:**
   - **People:** use fictional names already in the suites (Ana Souza, Carla Dias, Rui Costa, Marcos Lima, Juliana Prado, Pedro Alves, Beatriz Nunes, Leandro Silva, Fernanda Rocha, João Mendes, Sofia, Tiago, Vitor Alves).
   - **Companies, clients, projects:** Acme, Zenite, Globex, Orion, Atlas, Hermes, Norteagro, Solaris.
   - **URLs:** keep public documentation as is; use `example.com` for anything internal.
   - **Task IDs, hashes, PR numbers:** change the digits, but keep the format (`PROJ-481`, a 10-character hex hash).
3. **Paraphrase message text.** Never paste it, even with names changed.
4. **Keep what triggers the bug:** the misspelling pattern (doubled letters, y/i), the company in the person's slot, the mention of another person, the answer buried at the end of a long note.
5. **Choose the set:**
   - Retrieval cases go in `test.json` when they should hold as a regression, or in `calibration.json` when they will guide a threshold.
   - Do not move a case from the test set to calibration after seeing it fail: that turns the test into tuning data.
   - A case that fails today and waits for an issue gets `"pending_issue": "#24"`: it runs and is reported apart, outside the floors. When the report says it passed, remove the field.
6. **Check before committing:**
   - `go tool mage test` validates the files, including that plan dates match the date parser.
   - `go tool mage eval` shows the new case failing before the fix and passing after it.
   - Search the diff for real names (`git diff | grep -i <name>`).

---

## Adding a Teams cache format

When a Teams update changes its cache and `ingest teams` reports an unrecognized format, the reader is adapted and the new format kept as a regression sample, without any real message:

1. Run `cade teams-schema DIR` on your cache: it prints store and field names with types and counts, no values.
2. Write a page in `chrome-indexeddb-pages/` that creates the same databases, stores and fields with synthetic content and the fictional names above (see `teams-2026-09.html`).
3. Generate the sample with a real Chrome: `./chrome-indexeddb-pages/generate.sh ../teams-formats/<yyyy-mm>.leveldb <page>.html` (needs `google-chrome-stable`).
4. Add an entry to `formatSamples` in `internal/ingest/teamssource/format_sample_test.go` with the messages the reader must produce. Keep the old samples: users may still have caches in those formats.

## Português

Perguntas reais são os melhores casos, porque mostram o que dá errado de verdade. Mas o repositório é público, e o seu histórico tem nomes de outras pessoas, clientes e mensagens. **Nada real entra. Mantenha a forma do problema e troque todo o resto.**

1. **Descreva o problema, não os dados.** Por exemplo: "nome de cliente lido como pessoa", "mensagem de grupo que marca outra pessoa listada como recebida", "nome escrito errado não achou ninguém".
2. **Troque todo detalhe que identifique alguém:**
   - **Pessoas:** use os nomes fictícios que já estão nas suítes (Ana Souza, Carla Dias, Rui Costa, Marcos Lima, Juliana Prado, Pedro Alves, Beatriz Nunes, Leandro Silva, Fernanda Rocha, João Mendes, Sofia, Tiago, Vitor Alves).
   - **Empresas, clientes, projetos:** Acme, Zenite, Globex, Orion, Atlas, Hermes, Norteagro, Solaris.
   - **URLs:** documentação pública pode ficar; o que for interno vira `example.com`.
   - **IDs de tarefa, hashes, números de PR:** troque os dígitos, mas mantenha o formato (`PROJ-481`, hash hexadecimal de 10 caracteres).
3. **Reescreva o texto das mensagens com outras palavras.** Nunca cole o original, nem com os nomes trocados.
4. **Mantenha o que dispara o problema:** o padrão do erro de grafia (letra dobrada, y/i), a empresa no lugar da pessoa, a menção a outra pessoa, a resposta escondida no fim de uma nota longa.
5. **Escolha o conjunto:**
   - Casos de busca vão para `test.json` quando devem valer como regressão, ou para `calibration.json` quando vão orientar um limite.
   - Não mova um caso do teste para a calibração depois de vê-lo falhar: isso transforma o teste em dado de ajuste.
   - Um caso que falha hoje e espera uma issue ganha `"pending_issue": "#24"`: ele roda e aparece à parte no relatório, fora dos mínimos. Quando o relatório disser que passou, tire o campo.
6. **Confira antes do commit:**
   - `go tool mage test` valida os arquivos, inclusive se as datas do `plan.json` batem com o parser de datas.
   - `go tool mage eval` mostra o caso novo falhando antes da correção e passando depois.
   - Procure nomes reais no diff (`git diff | grep -i <nome>`).

## Imagens

`images/` guarda as imagens da fase 19. As capturas e o diagrama saem de `go run testdata/images/generate.go`, com texto inventado (o token e a chave só têm o formato de reais). `photo-earth.jpg` é a foto da NASA em domínio público [The Earth seen from Apollo 17](https://commons.wikimedia.org/wiki/File:The_Earth_seen_from_Apollo_17.jpg), reduzida a 960 px. O `queries/captions.json` diz que palavras a descrição de cada uma precisa ter e que segredos não podem sobrar depois da máscara (`go tool mage evalCaptions`); uma imagem nova precisa de um caso lá (um teste confere).

`faces/` guarda os rostos da #23: fotos da própria NASA de cinco astronautas e de uma tripulação, em domínio público, em `https://images.nasa.gov/details/<nasa_id>`. Cada folha junta as fotos de uma pessoa; o `cases.json` diz onde está cada uma e o que o OpenCV acha nela com os mesmos modelos. Servem só para medir se as fotos de uma pessoa ficam mais próximas que as de outras; a NASA não endossa o cade.

`pdfs/` guarda os PDFs da #108, gerados por `go run testdata/pdfs/generate.go` com texto inventado: um relatório com texto, um contrato que é só uma imagem escaneada e um parecer que dá ordens ao modelo.

## Áudios

`audio/` guarda as gravações da #59, uma por formato, cortadas e emendadas pelo `generate.sh` a partir de clipes do conjunto de teste do [FLEURS](https://huggingface.co/datasets/google/fleurs) (Conneau et al., 2022), do Google, sob [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/deed.pt-br): `aves.wav` e `esqui.m4a` em português, `water.ogg` e `lecture.mp3` (oito clipes) em inglês. Os clipes foram convertidos para outros formatos e taxas. O `queries/transcripts.json` guarda o que o modelo de fala ouve em cada uma, para as suítes não precisarem dele; `CADE_WRITE_TRANSCRIPTS=1` com `go test -run ShippedTranscripts ./internal/retrievalsuite` o reescreve.

## Vídeos

`video/` guarda a reunião gravada da #60, gerada pelo `generate.sh`: três telas com texto inventado e dois clipes em português do mesmo conjunto do FLEURS, sob a mesma licença, convertidos e mixados. O `queries/videos.json` guarda o que os modelos de visão e de fala leem nela; `CADE_WRITE_VIDEOS=1` com `go test -run ShippedVideosWithModels ./internal/retrievalsuite` o reescreve.

## Um novo formato do cache do Teams

Quando uma atualização do Teams muda o cache e o `ingest teams` acusa formato não reconhecido, o leitor é adaptado e o novo formato fica como amostra de regressão, sem nenhuma mensagem real:

1. Rode `cade teams-schema DIR` no seu cache: ele mostra nomes de stores e campos, com tipos e contagens, sem valores.
2. Escreva uma página em `chrome-indexeddb-pages/` que crie os mesmos bancos, stores e campos com conteúdo sintético e os nomes fictícios acima (veja `teams-2026-09.html`).
3. Gere a amostra com um Chrome de verdade: `./chrome-indexeddb-pages/generate.sh ../teams-formats/<aaaa-mm>.leveldb <página>.html` (requer `google-chrome-stable`).
4. Acrescente uma entrada em `formatSamples`, em `internal/ingest/teamssource/format_sample_test.go`, com as mensagens que o leitor deve produzir. Mantenha as amostras antigas: pode haver caches nesses formatos.
