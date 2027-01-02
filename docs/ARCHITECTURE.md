<p align="center">
  <img src="../assets/cade2.png" alt="cade mascot: a Go gopher filing folders" width="200">
</p>

# cade — arquitetura

Como o código está organizado e qual componente chama qual, no estado da v0.0.0. Os diagramas são em Mermaid e seguem os nomes reais de pacotes, tipos e funções, para servirem de mapa ao ler o código. O que muda na v0.1.0 está no [ROADMAP](ROADMAP.md).

## Índice

- [Como funciona (visao geral)](#como-funciona-visao-geral)
- [Pacotes](#pacotes)
- [Montagem: quem cria as implementações](#montagem-quem-cria-as-implementações)
- [`cade ingest`](#cade-ingest)
- [`cade ask`](#cade-ask)
- [Busca de evidências (`rag.Answerer.Retrieve`)](#busca-de-evidências-raganswererretrieve)
- [`cade timeline` e `cade tasks`](#cade-timeline-e-cade-tasks)
- [`cade reindex`](#cade-reindex)
- [`cade sync`](#cade-sync)
- [Banco](#banco)

---

## Como funciona (visao geral)

Fluxo de alto nível para lembrar o caminho das fontes até as consultas:

```mermaid
flowchart LR
    subgraph Fontes
        git[Git]
        nav[Navegador]
        arq[Arquivos]
        teams[Teams · IndexedDB]
    end

    arq -->|imagens, opcional| visao[Descrição local<br/>Qwen3.5 + mmproj]
    visao --> ingest
    Fontes --> ingest[cade ingest<br/>normaliza + embedding]
    ingest --> db[(SQLite + sqlite-vec)]

    timeline[cade timeline] --> db
    tasks[cade tasks] --> relatorio[Tarefas e PRs<br/>por links de tarefa e PR]
    relatorio --> db

    ask[cade ask] --> plano[Interpreta a pergunta<br/>regras, ou LLM + gramática]
    plano -->|listar| filtro[Filtra no banco]
    plano -->|responder| busca[Filtra + busca vetorial]
    plano -->|tarefas| relatorio
    filtro --> db
    busca --> db
    busca --> llm[LLM local<br/>resposta com fontes]
```

---

## Pacotes

As setas são imports (`A --> B`: A usa B). O núcleo só conhece interfaces (`llm.Embedder`, `llm.Generator`, `storage.EventStore`); as implementações concretas (`llamacpp`, `sqlitestore`) só são importadas pelo `cmd/cade`.

```mermaid
flowchart TD
    main["cmd/cade<br/>main, sources"]

    subgraph interface["Interface"]
        cli["cli<br/>subcomandos, saída, idioma"]
        doctor["doctor"]
        discovery["discovery<br/>(cade init)"]
        config["config"]
    end

    subgraph consulta["Consulta"]
        queryplan["queryplan<br/>regras + planejador"]
        rag["rag<br/>busca e resposta"]
        timeline["timeline<br/>períodos e listagem"]
        tasks["tasks<br/>relatório de tarefas"]
        listing["listing<br/>critérios de pessoa/direção"]
        provenance["provenance<br/>origem de cada evento"]
    end

    subgraph ingestao["Ingestão"]
        ingest["ingest<br/>Pipeline, SourceSpec"]
        sources["ingest/gitsource<br/>ingest/browsersource<br/>ingest/filesource<br/>ingest/teamssource<br/>ingest/idbsource<br/>ingest/whatsappsource + msgstore (#77)"]
        chunking["chunking"]
        webstore["webstore<br/>registro e leitor de cada<br/>armazenamento do navegador (#73)"]
        indexeddb["indexeddb (Chromium)<br/>+ leveldbraw, snappyblock,<br/>v8value, filecopy<br/>firefoxidb + smclone (Firefox)"]
        requestcache["requestcache (#75)<br/>escopo de URLs, resposta → registro<br/>+ httpbody, jsonvalue<br/>chromiumcache + simplecache, protoscan<br/>firefoxcache"]
        sitestorage["sitestorage (#74)<br/>escopo de origens, texto e arquivo → registro<br/>chromiumstorage + leveldbraw<br/>firefoxstorage"]
        idbmap["idbmap<br/>schema de armazenamento,<br/>aplicação, deriva, histórico"]
        idbdiscovery["idbdiscovery<br/>schema pelo modelo local"]
        imagecaption["imagecaption<br/>descrição de imagens (fase 19)"]
        imagefile["imagefile<br/>png, jpeg, webp → RGB"]
        pdfplan["ingest/pdfplan<br/>lê os PDFs antes do coletor (#108)"]
        pdffile["pdffile<br/>páginas e escaneados, sobre<br/>spfdtextextractor (#108)"]
        audioplan["ingest/audioplan<br/>transcreve antes do coletor (#59)"]
        transcription["transcription<br/>trechos, silêncio e fala (#59)"]
        audiofile["audiofile<br/>wav, mp3, flac, ogg, m4a → PCM (#59)"]
        videoplan["ingest/videoplan<br/>quadros e fala antes do coletor (#60)"]
        framesample["framesample<br/>escolhe os quadros que mudam (#60)"]
        videofile["videofile<br/>mp4, mkv, webm → quadros e som (#60)"]
        faceindex["faceindex<br/>rostos das fotos já gravadas (#23)"]
        face["face<br/>YuNet e SFace: rostos e vetores (#23)"]
        onnxgraph["onnxgraph<br/>executor de ONNX em Go puro (#23)"]
        ingestrun["ingestrun<br/>estado e trava do ingest (#41)"]
        pacing["pacing<br/>descanso dos modelos (#41)"]
        modeldaemon["modeldaemon<br/>modelos carregados entre<br/>perguntas (#109)"]
    end

    subgraph troca["Troca entre computadores (#124)"]
        syncsession["syncsession<br/>a conversa dos dois lados<br/>e o pacote"]
        syncdata["syncdata<br/>registros, envio e junção"]
        sshlink["sshlink<br/>pelo ssh do sistema"]
        lanlink["lanlink<br/>rede local: TLS e pareamento,<br/>o único pacote com rede"]
        syncpackage["syncpackage<br/>arquivo cifrado"]
    end

    subgraph portas["Interfaces do núcleo"]
        llm["llm<br/>Embedder, Generator,<br/>StructuredGenerator, ImageDescriber,<br/>Transcriber"]
        storage["storage<br/>EventStore, EmbeddingIndex,<br/>ImageCaptionIndex, AudioTranscriptIndex,<br/>VideoIndex, FaceIndex"]
        event["event<br/>Event"]
    end

    subgraph impl["Implementações"]
        llamacpp["llm/llamacpp<br/>(cgo, llama.cpp)"]
        sqlitestore["storage/sqlitestore<br/>(SQLite, sqlite-vec, FTS5)"]
        imagepreview["imagepreview<br/>prévia de imagem citada<br/>(programa chafa, opcional)"]
        procctl["procctl<br/>processo fora do terminal,<br/>parada e prioridade (#41)"]
        localsocket["localsocket<br/>socket unix ou named pipe,<br/>sem o pacote net (#109)"]
    end

    main --> cli
    main --> sources
    main --> llamacpp
    main --> sqlitestore
    main --> config
    main --> imagepreview
    main --> procctl
    main --> localsocket

    cli --> doctor
    cli --> discovery
    cli --> queryplan
    cli --> rag
    cli --> timeline
    cli --> tasks
    cli --> ingest
    cli --> imagecaption
    cli --> provenance
    cli --> ingestrun
    cli --> pacing
    cli --> modeldaemon
    modeldaemon --> llm
    modeldaemon --> localsocket
    cli --> syncsession
    cli --> sshlink
    cli --> lanlink
    cli --> syncpackage
    syncsession --> syncdata
    syncdata --> storage
    syncdata --> ingest
    cli --> idbdiscovery
    idbdiscovery --> idbmap
    idbdiscovery --> webstore
    idbdiscovery --> llm

    queryplan --> llm
    queryplan --> listing
    queryplan --> timeline
    rag --> queryplan
    rag --> storage
    rag --> llm
    rag --> chunking
    rag --> provenance
    timeline --> storage

    sources --> ingest
    sources --> indexeddb
    sources --> idbmap
    sources --> webstore
    idbmap --> webstore
    indexeddb -. implementa .-> webstore
    requestcache -. implementa .-> webstore
    sitestorage -. implementa .-> webstore
    ingest --> chunking
    ingest --> llm
    ingest --> storage
    imagecaption --> sources
    imagecaption --> imagefile
    pdfplan --> pdffile
    pdfplan --> sources
    cli --> audioplan
    audioplan --> sources
    audioplan --> transcription
    transcription --> audiofile
    cli --> videoplan
    videoplan --> sources
    videoplan --> framesample
    videoplan --> videofile
    videoplan --> imagecaption
    videoplan --> transcription
    videofile --> audiofile
    cli --> faceindex
    faceindex --> face
    faceindex --> storage
    face --> onnxgraph
    face --> imagefile
    transcription --> llm
    imagecaption --> llm
    imagecaption --> storage
    pacing --> llm

    storage --> listing
    storage --> event
    tasks --> event

    imagepreview --> imagefile

    llamacpp -. implementa .-> llm
    sqlitestore -. implementa .-> storage
```

Pacotes que não aparecem: `textnorm` (normalização de texto, usada por quase todos), `rootfs` (sistema de arquivos para o `init` e o `doctor`), `idbschema` (o resumo sem valores do `cade teams-schema`, que a descoberta e a deriva também usam), `htmltext` (HTML de mensagem para texto, do Teams e do `html_text` dos schemas), `buildinfo` (`cade version`) e os de teste (`testfakes`, `testcheck`, `benchmarks`, `retrievalsuite`, `syntheticimage`, que desenha as imagens de teste, e `evalimages`, que abre o cache das descrições delas).

---

## Montagem: quem cria as implementações

`main` monta um `cli.Toolkit` com funções que abrem o banco e carregam os modelos. O `cli` recebe só essas funções, então os testes trocam tudo por fakes (`internal/testfakes`) sem llama.cpp nem SQLite.

```mermaid
flowchart LR
    main["main()"] -->|"productionToolkit()"| toolkit["cli.Toolkit"]
    toolkit --> run["cli.Run(ctx, args, stdout, stderr, toolkit)"]

    subgraph toolkitfns["Campos do Toolkit"]
        openStore["OpenStore → sqlitestore.OpenWithHooks<br/>(migrações, cópia antes)"]
        loadEmbedder["LoadEmbedder → llamacpp embedder"]
        loadGenerator["LoadGenerator → llamacpp generator<br/>(estado do prompt salvo)"]
        loadDescriber["LoadImageDescriber → llamacpp gerador + mmproj<br/>(só o ingest com imagens)"]
        sourcesFn["Sources → sourceSpecs(cfg, captions)<br/>git, browser, file, teams<br/>+ uma fonte por schema salvo"]
        loadConfig["LoadConfig / WriteConfig"]
        readIDB["StoreReaders → storeReaders(cfg.Sources)<br/>webstore.Readers: caches de requisições<br/>(escopo de request_cache_urls),<br/>localStorage e OPFS (escopo de storage_origins),<br/>indexeddb.ChromiumReader, firefoxidb.Reader"]
        schemaFiles["SchemaFiles → idbmap.OSSchemaFiles"]
    end

    toolkit --- toolkitfns
    run -->|"subcommands()"| cmds["runIngest · runAsk · runTimeline · runTasks<br/>runForget · runReindex · runInit · runDoctor<br/>runTeamsSchema · runSchemaDiscover · runSchemaCheck · runVersion"]
```

---

## `cade ingest`

Um `ingest` abre o banco, carrega só o modelo de embedding e passa cada coletor pelo mesmo `ingest.Pipeline`. Os coletores não sabem de banco nem de vetores: só emitem `event.Event`.

Com `sources.images` ligado e alvos da fonte `file`, uma primeira etapa (fase 19) descreve as imagens antes de o embedder carregar. O `imagecaption.Planner` percorre as pastas com o mesmo `filesource.Walk` do coletor, e o resultado (`ingest.ImageCaptions`, caminho → `event.Image`) vai para o coletor de arquivos, que usa a descrição como texto do evento. Daí em diante é o pipeline de sempre: máscara de segredos, pedaços, vetores, `chunks_fts`.

Com `sources.pdfs` ligado, o `pdfplan.Planner` faz o mesmo com os PDFs (#108): pula os já lidos nessa versão e entrega ao coletor o texto de cada um, com as páginas separadas por `chunking.PageSeparator`. O `chunking.Split` não deixa um pedaço atravessar páginas, e a página da citação sai da contagem dos separadores antes do pedaço, então sobrevive ao `reindex` e dispensa migração. Com `sources.images` também ligado, a imagem de cada página escaneada passa pelo `imagecaption.Planner` da mesma etapa, com o mesmo modelo e o mesmo limite por execução; ela vira uma entidade `Image` com o papel `page-image`, não `shows`, para uma pergunta sobre imagens não devolver um contrato.

Com `sources.audio` ligado, a etapa seguinte é a dos áudios (#59), depois de o modelo de visão ser liberado e antes de o embedder carregar. O `audioplan.Planner` pula o que já está transcrito nessa versão e reaproveita pelo SHA-256; o resto passa pelo `transcription.Listener`:

- **Primeiro a duração.** O arquivo inteiro é decodificado sem o modelo: o que não decodifica ou passa do limite fica `unreadable`, sem confiar no que o cabeçalho diz. Só depois o modelo carrega, uma vez por execução.
- **Trechos de até 30 s,** o que o codificador de áudio lê de uma vez, cortados no ponto mais silencioso dos últimos 10 s. O modelo não devolve instantes, então o instante citado é o começo do trecho, até 30 s antes da frase.
- **Silêncio e ruído não chegam ao modelo,** que inventa frases para eles. O que separa os dois é a variação do volume, não o volume: há voz gravada abaixo de −80 dBFS.
- **Os trechos usam o separador das páginas de um PDF** (`chunking.PageSeparator`), então `chunking.Split`, a citação e o `reindex` funcionam sem migração; o metadado `audio_part_starts_ms` guarda o começo de cada um.
- **Decodificadores:** wav, mp3 e flac pelo miniaudio que o llama.cpp já traz (`audiofile/miniaudio`, cgo), ogg por `pion/opus` e `jfreymuth/oggvorbis`, m4a por um leitor próprio de MP4 e `gen2brain/aac`. Um pânico deles num arquivo malformado vira erro daquele arquivo.

Com `sources.video` ligado, os vídeos (#60) entram nas duas etapas: os quadros enquanto o modelo de visão está carregado (exige `sources.images`), a fala enquanto o de fala está (exige `sources.audio`). O `videoplan.Planner` guarda o que cada etapa leu, então um vídeo pode ganhar a segunda trilha numa execução posterior sem refazer a primeira:

- **Decodificação em Go puro,** com os módulos `gen2brain/demux`, `h264`, `h265`, `vpx` e `gav1d`; o porquê e as licenças estão no [LICENSING](LICENSING.pt-BR.md). O arquivo é lido por partes. Um pânico ou uma trava num arquivo malformado custa só aquele arquivo (`videofile/guard.go`).
- **Um quadro a cada 10 s,** sempre que dá um quadro-chave, que decodifica sozinho. Entre dois a mais de 30 s um do outro, os do meio são decodificados em sequência, até metade da duração do vídeo em tempo de decodificação.
- **`framesample` descarta o quadro igual ao anterior** (menos de 2% de uma grade de 64×36 mudou) e, acima do orçamento, o que menos difere do vizinho. O limiar está calibrado em `difference_test.go`.
- **O texto do evento** intercala quadros e fala na ordem do vídeo, com o separador de páginas; `video_part_starts_ms` guarda o começo de cada parte, e a citação lê dali.
- **Um vídeo inalterado só é regravado se ganhar uma trilha sem perder a outra** (`ingest/video_advance.go`).

Com `sources.faces` ligado, os rostos (#23) são uma etapa à parte, depois que os eventos foram gravados e o modelo de embedding saiu da memória. O `faceindex.Scanner` percorre as fotos do banco ainda não examinadas, então as ingeridas antes de ligar a opção entram sem `reindex`:

- **Executor de ONNX próprio (`onnxgraph`):** o llama.cpp não lê ONNX, e os dois modelos usam só umas quinze operações. Uma operação desconhecida é erro ao carregar.
- **A foto é posta em pé antes** (orientação EXIF, `imagefile.DecodeUpright`), porque o detector não acha um rosto deitado. As descrições não usam isso.
- **O arquivo só vale se o SHA-256 ainda for o da `Image`;** uma foto trocada espera ser reingerida.

```mermaid
sequenceDiagram
    autonumber
    participant CLI as cli.describeImages
    participant PL as imagecaption.Planner
    participant S as storage.EventStore<br/>(ImageCaptionIndex)
    participant IF as imagefile
    participant V as llamacpp.ImageDescriber<br/>(gerador + mmproj)

    loop cada imagem das pastas (filesource.Walk)
        PL->>S: IsForgotten / StoredEvent(uid)
        alt mesma versão, já descrita ou ilegível
            PL-->>PL: pula sem ler o arquivo
        else nova, mudou ou pendente
            PL->>S: DescribedImage(sha256)
            alt mesmos bytes já descritos (movida, renomeada)
                S-->>PL: descrição reaproveitada
            else ainda cabe em max_images_per_run
                PL->>IF: Decode (limite de pixels, lado ≤ 1024)
                PL->>V: DescribeImage (carrega na 1ª vez)
                V-->>PL: descrição + texto visível
            else passou do limite
                PL-->>PL: pendente (próxima execução)
            end
        end
    end
    CLI->>V: Close (antes do LoadEmbedder)
```

```mermaid
sequenceDiagram
    autonumber
    participant CLI as cli.runIngest
    participant TK as Toolkit
    participant P as ingest.Pipeline
    participant C as EventCollector<br/>(git/browser/file/teams)
    participant CH as chunking
    participant E as llm.Embedder
    participant S as storage.EventStore

    CLI->>CLI: planIngestJobs(Sources(cfg), fonte, alvos)
    CLI->>TK: OpenStore (migrações pendentes rodam aqui)
    CLI->>TK: LoadEmbedder(cfg.Embedding)
    CLI->>P: NewPipeline(store, embedder, prefixo)
    loop cada alvo
        CLI->>C: spec.NewCollector(alvo)
        CLI->>P: Run(ctx, collector, progresso)
        P->>C: CollectEvents(ctx, emit)
        loop cada evento emitido
            C-->>P: emit(event)
            P->>S: StoredEvent(uid)
            alt já guardado e igual
                P-->>P: pula (sem embedding)
            else novo ou mudou na origem
                P->>S: StoredChunksForContent(texto)
                alt texto idêntico já embutido
                    S-->>P: pedaços com vetores reaproveitados
                else texto novo
                    P->>CH: pedaços de até 1.200 caracteres
                    loop cada pedaço
                        P->>E: Embed(prefixo + pedaço)
                    end
                end
                P->>S: SaveEvent ou UpdateEvent(evento, pedaços)
            end
        end
        opt AuthoredCollector (git)
            P->>S: marca os commits do usuário
        end
        opt SnapshotCollector (file)
            P->>S: marca arquivos que sumiram da pasta
        end
        P-->>CLI: Report (coletados, inseridos, atualizados…)
    end
```

Os coletores de IndexedDB têm um caminho próprio até o evento. O Chromium e o Firefox guardam o IndexedDB em formatos diferentes, mas os dois leitores entregam a mesma árvore `v8value.Value`, então o resto não sabe de que navegador o dado veio:

```mermaid
flowchart LR
    dir["pasta *.indexeddb.leveldb<br/>(Chromium)"] --> copy["filecopy<br/>cópia em /tmp (arquivos travados)"]
    fdir["pasta idb/*.sqlite<br/>(Firefox, Floorp)"] --> copy
    copy --> ldb["leveldbraw + snappyblock<br/>registros brutos"]
    ldb --> idb["indexeddb.ReadDirectory<br/>stores e registros"]
    idb --> v8["v8value<br/>valores serializados do V8"]
    copy --> fidb["firefoxidb<br/>SQLite + snappyblock"]
    fidb --> sm["smclone<br/>structured clone do SpiderMonkey"]
    v8 --> teams["teamssource.Collector<br/>mensagens, conversas, perfis"]
    v8 --> records["webstore.Record<br/>kind, origem, namespace,<br/>contêiner, valor"]
    sm --> teams
    sm --> records
    records -->|"Readers.ReadKind(records.kind)"| idbsrc["idbsource.Collector<br/>idbmap.Mapper + schema salvo"]
    teams -->|"emit(event.Event)"| pipeline["ingest.Pipeline"]
    idbsrc -->|"emit(event.Event)"| pipeline
```

O `idbsource` não sabe de onde os registros vêm: cada armazenamento do navegador tem um `webstore.Reader` (tipo, `Recognizes` pela estrutura do diretório e `Read`), e o `cmd/cade` junta os leitores em `storeReaders()`. O coletor lê com o leitor do `records.kind` do schema; a descoberta acha o leitor pela estrutura do diretório e grava o tipo no schema. Os registros de qualquer armazenamento têm a mesma forma (`webstore.Record`: tipo, origem, namespace e contêiner, valor no modelo do `v8value`), então um armazenamento novo entra só com um leitor, sem mexer no coletor, na descoberta nem no `idbmap`. Hoje os leitores são os do IndexedDB do Chromium e do Firefox e os dos caches de requisições (#75): cache HTTP e Cache API do Chromium (`chromiumcache`, sobre o `simplecache`) e do Firefox (`firefoxcache`). Esses leitores recebem no construtor o `requestcache.Scope` de `sources.request_cache_urls`, leem a chave de cada entrada e só leem o corpo de uma URL do escopo; o contêiner do registro é o nome do padrão que a URL casou, e o corpo passa pelo `httpbody` (Content-Encoding) e pelo `jsonvalue` (JSON → árvore do `v8value`). Os leitores do localStorage e do OPFS (#74) do Chromium (`chromiumstorage`, sobre o `leveldbraw`) e do Firefox (`firefoxstorage`) recebem o `sitestorage.Scope` de `sources.storage_origins`: no Chromium, em que um LevelDB guarda todas as origens, os itens de outra origem são pulados pela chave; no Firefox e no OPFS do Chromium, um diretório por origem, a origem fora do escopo é um erro. O `sitestorage` também transforma o texto de um item (JSON em árvore, senão texto) e um arquivo do OPFS (`OPFSFile`) em registro. Os leitores de cache e dos armazenamentos do site vêm antes dos do IndexedDB em `storeReaders()`, porque as pastas da Cache API, do `ls` e do `fs` do Firefox também têm um `.sqlite` e o localStorage do Chromium é um LevelDB.

O `whatsappsource` (#77) não passa por schema: ele lê o `msgstore.db` do WhatsApp para Android, já decifrado pelo usuário, com o `msgstore` (SQL sobre `message`, `chat`, `jid`, `jid_map` e `message_media`, e os `message_type` que viram mensagem). Ele completa eventos que outra fonte gravou, então implementa `ingest.PairingCollector`: o `Pipeline` chama `CollectPaired` com o store, e o coletor lê o banco inteiro e os eventos `whatsapp` do mesmo período **antes** do primeiro `emit`, que abre o lote (#51). O par é pelo `key_id`, que o Android e o WhatsApp Web compartilham, mais o sentido e a conversa (JID ou LID); com par, o evento gravado ganha o texto e `text_origin=backup` e mantém UID, nomes e marcas do schema; sem par, o UID é o que o schema daria (`webMessageID`). O `ingest.replaces` nunca troca um texto vindo do backup por uma leitura sem texto, porque o schema do WhatsApp não tem revisão.

O schema de um aplicativo sai do `cade schema-discover`: o `idbdiscovery` monta um catálogo dos stores (caminhos, tipos e amostras mascaradas), pergunta ao modelo duas vezes sob gramáticas geradas a partir desses caminhos e aplica o schema proposto aos próprios registros antes de salvá-lo. O `cade schema-check` mede a deriva contra a impressão digital do schema e, com `--update`, regenera, compara (`idbmap.CompareSchemas`) e troca guardando a revisão anterior; com `--rekey`, renomeia os UIDs já indexados (`storage.EventStore.RekeyEvents`, com cópia do banco).

### Em segundo plano (`ingest start`, `status`, `pause`, `resume`, `stop`, `--gentle`)

O `cli` não faz nada disso direto: o `Toolkit.IngestRuns` traz o arquivo de estado e a trava (`ingestrun`), o controle de processos (`procctl`) e o relógio do `pacing`, e os testes trocam tudo por fakes.

```mermaid
sequenceDiagram
    autonumber
    participant U as cade ingest start
    participant PC as procctl.System
    participant F as cade (filho, setsid)
    participant L as ingestrun.FileLock
    participant ST as ingestrun.JSONStateFile
    participant M as modelos (pacing)

    U->>U: planIngest (fonte errada falha aqui)
    U->>L: Acquire + libera (outra ingestão? recusa com o pid)
    U->>PC: StartDetached(--config C ingest -- ARGS, CADE_INGEST_DETACHED=1, ingest.log)
    PC-->>F: novo processo, sem terminal, stdin /dev/null
    F->>L: Acquire (até o processo acabar)
    F->>PC: LowerPriority (nice 19, E/S ociosa, cada thread)
    F->>ST: Write(running, args, modo)
    loop cada imagem / evento
        F->>M: DescribeImage / Embed, depois descansa (busy_percent)
        F->>ST: etapa e linha de progresso (no máximo 1 vez por segundo)
    end
    F->>ST: finished · interrupted (SIGTERM, SIGHUP, Ctrl-C) · failed
```

O processo filho é um `cade ingest` comum com `config.WithBackgroundLimits()` (threads, `gpu_layers`, imagens por execução de `ingest.background`) e com o embedder e o descritor de imagens embrulhados em `pacing.PacedEmbedder` e `pacing.PacedDescriber` (e o modelo de fala em `pacing.PacedTranscriber`). `--gentle` faz o mesmo no próprio terminal. `status` lê o estado e confere se o pid ainda existe (o `doctor` mostra a mesma data); `pause` manda SIGSTOP e grava `paused`, já que o processo congelado não grava nada; `stop` manda SIGTERM e SIGCONT, que cancelam o contexto como o Ctrl-C mesmo numa execução pausada; `resume` manda SIGCONT a uma pausada ou roda de novo os argumentos gravados, no mesmo modo, e a deduplicação (RF1.5) pula o que já foi gravado.

---

## `cade ask`

`askWithStore` interpreta a pergunta e escolhe um de três caminhos. Os modelos são carregados sob demanda por `askModels`: uma listagem lida por regras não carrega nenhum.

```mermaid
sequenceDiagram
    autonumber
    participant CLI as cli.askWithStore
    participant QP as queryplan
    participant G as llm.StructuredGenerator
    participant M as askModels
    participant TL as timeline.Lister
    participant TB as tasks.Builder
    participant A as rag.Answerer
    participant GEN as llm.Generator

    CLI->>M: newAskModels (nada carregado ainda)
    CLI->>QP: PlanByRules(pergunta)
    alt regras cobrem a pergunta
        QP-->>CLI: Plan
    else precisa do modelo
        CLI->>M: loadedGenerator()
        CLI->>QP: NewPlanner(G).Plan(pergunta)
        QP->>G: GenerateStructured(mensagens, gramática GBNF)
        G-->>QP: JSON
        QP-->>CLI: Plan (passado por guardPlan)
    end
    CLI->>QP: Resolve(pergunta, plan, flags, agora) → Query
    CLI->>CLI: announceQuery ("Entendi: …" no stderr)

    alt Query.Mode = listar
        CLI->>TL: List(dias, fonte)
        CLI->>CLI: Criteria.Apply (pessoas, direção)
        opt tem assunto
            CLI->>A: FilterByTopic(assunto, eventos)
        end
        CLI-->>CLI: renderTimeline
    else Query.Mode = tarefas
        CLI->>TB: Build(eventos do período, histórico)
        CLI-->>CLI: relatório de tarefas
    else responder com --json --no-answer
        CLI->>M: answerer() (carrega o embedder)
        CLI->>A: Retrieve(query, observer)
        A-->>CLI: evidências
        CLI-->>CLI: JSON com os trechos (nada é gerado)
    else responder
        CLI->>M: answerer() (carrega o embedder)
        CLI->>A: Answer(query, observer)
        A->>A: Retrieve (ver abaixo)
        alt nenhuma evidência
            A-->>CLI: Answer vazio ("não encontrei", sem chamar o modelo)
        else evidências
            A->>GEN: Generate(buildPrompt(pergunta, evidências, hoje))
            GEN-->>A: texto em streaming (tokens no terminal)
            A->>A: citedIndexes (citações [n] e as que não existem)
            A-->>CLI: Answer
        end
        CLI-->>CLI: render (resposta + fontes citadas) ou --json
    end
```

---

## Busca de evidências (`rag.Answerer.Retrieve`)

O caminho depende de a pergunta ter critérios exatos (pessoas, direção, pasta, ou os campos do grafo: entidades, modalidade, ampliação), um identificador (`PROJ-481`, hash) ou nenhum dos dois.

```mermaid
flowchart TD
    start["Retrieve(query)"] --> embed["embedQuery(searchText)<br/>llm.Embedder"]
    embed --> criteria{"Critérios exatos<br/>(pessoas, direção, pasta,<br/>entidades, modalidade)?"}

    criteria -->|sim| resolve["resolveFilter<br/>ResolveCriteria (event_people)<br/>ResolveAppearing (chunks_fts)"]
    resolve --> related{"relacionadas?"}
    related -->|sim| widen["widenByRelations<br/>pessoa → Reachable(1)<br/>→ eventos das entidades"]
    related -->|não| many
    widen --> many{"mais que<br/>max_filtered_events?"}
    many -->|não| rankAmong["rankAmong<br/>EventsMatching + distância de cada pedaço,<br/>fundida com as palavras do assunto (withKeywords)"]
    many -->|sim| searchAmong["searchAmong<br/>busca vetorial restrita"]
    rankAmong --> topk1["top_k<br/>(com grafo: uma por imagem,<br/>foldSharedImages)"]
    searchAmong --> topk1

    criteria -->|não| ident{"identificador<br/>na pergunta?"}
    ident -->|"sim, e achou"| lexId["searchLexical<br/>(FTS5, chunks_fts)"]
    ident -->|não| hybrid

    subgraph hybrid["search (modo híbrido)"]
        lex["searchLexical<br/>palavras da pergunta"]
        vec["searchDistinct<br/>SearchSimilar (sqlite-vec)"]
        fuse["fuseRankings<br/>reciprocal rank fusion"]
        repeats["collapseRepeats<br/>visitas ou mensagens repetidas = 1 fonte"]
        lex --> fuse
        vec --> fuse
        fuse --> repeats
    end

    hybrid --> scoped{"período ou fonte<br/>na pergunta?"}
    scoped -->|sim| out["evidências"]
    scoped -->|não| gates["relevantHits<br/>max_best_distance, max_distance"]
    gates --> out
    lexId --> out
    topk1 --> out
```

Os campos do grafo (#24) viram um `storage.GraphFilter` dentro do `EventFilter`, que o store aplica em SQL (`sqlitestore/graph_filter.go`) e o `GraphFilter.Keeps` reproduz em memória para o fake e os testes:

- **Modalidade:** eventos ligados a uma `Image` com o papel `shows`, ou mensagens com anexo de extensão de imagem.
- **Entidades que aparecem:** todas as palavras do nome (de 3 letras ou mais) num pedaço do evento (`chunks_fts`), ou num pedaço de outro evento que mostra a mesma `Image`.
- **Ampliação:** `rag/related.go` acha a entidade `Person` de cada pessoa citada pelos eventos dela, chega pelas relações às entidades que não são pessoas (`RelationIndex.Reachable`, 1 salto) e troca o filtro de pessoa pelos eventos dessas (`EntityIDs`).

Uma pergunta sem esses campos não passa por nada disso.

Depois disso, `generate` monta o prompt (`rag/prompt.go`): eventos que dão ordens ao assistente são marcados como não confiáveis e vão sem o texto (`rag/injection.go`), e mensagens sem conteúdo ("ok", "valeu") já ficaram de fora (`rag/chatter.go`).

---

### Com o `cade daemon` (#109)

O daemon serve **modelos, não perguntas**: o `ask` continua abrindo o banco, buscando e imprimindo, e só `Embed`, `Generate` e `GenerateStructured` atravessam o socket. Por isso o daemon nunca vê o banco nem a chave dele, e o `--json` sai do mesmo código.

- **Onde entra:** no primeiro modelo de que o `ask` precisa, `askModels.borrowModels` tenta um `modeldaemon.Session`, que implementa as mesmas interfaces do `llm`. Sem daemon, ou com um que responderia diferente, o `ask` carrega os próprios modelos.
- **`modeldaemon.Identity`:** versão do cade, caminho, tamanho, data e configuração dos dois modelos. O daemon só atende um `ask` com a identidade igual à dele.
- **Protocolo:** uma mensagem JSON por linha, e uma conexão por `ask`. Os textos vão em base64, porque uma string JSON trocaria UTF-8 inválido. Fechar a conexão (Ctrl-C) cancela a geração.
- **Uma pergunta por vez:** a seguinte espera, porque o gerador tem uma memória só. Ao fim de cada uma, `ForgetPrompt` a esvazia, e a próxima começa como num processo novo.
- **`localsocket`:** chama o sistema direto (`golang.org/x/sys`), porque só o `lanlink` pode importar o pacote `net`; o `TestOnlyTheLocalLinkHasNetworkCode` confere isso. No unix é um socket `600` numa pasta `700`; no Windows, um named pipe cujo dono e único usuário permitido é quem o criou.
- **Trava:** `ingestrun.FileLock` com `ForDaemon` garante um daemon só, e é o que permite remover o socket que um processo morto deixou.

Para comparar as respostas com e sem o daemon, faça as duas perguntas no mesmo minuto: o prompt leva a data e a hora.

## `cade timeline` e `cade tasks`

Nenhum dos dois carrega modelo.

```mermaid
flowchart LR
    subgraph tl["cade timeline"]
        t1["runTimeline"] --> t2["timeline.ParseDayRange"]
        t2 --> t3["timeline.Lister.List<br/>(+ versões de arquivo)"]
        t3 --> t4["store.EventsBetween"]
        t3 --> t5["renderTimeline<br/>ou timelineEntries (--json)"]
    end

    subgraph tk["cade tasks"]
        k1["runTasks"] --> k2["buildTaskReport"]
        k2 --> k3["store.EventsBetween<br/>período + histórico para PRs"]
        k3 --> k4["tasks.NewBuilder(task_url_patterns).Build"]
        k4 --> k5["render do relatório<br/>ou taskReports (--json)"]
    end
```

---

## `cade reindex`

Reaproveita o `ingest.Pipeline` sem coletor: só refaz os vetores. Com `--captions`, descreve de novo as imagens cuja descrição veio de outro modelo ou versão do prompt, em lotes de `ingest.max_images_per_run`: em cada lote, o `imagecaption.Recaptioner` descreve com o modelo de visão, que é liberado antes de o embedder carregar para `Pipeline.ReplaceStored` gravar o texto novo (com a máscara). `--transcripts` faz o mesmo com os áudios (`audioplan.TranscribeAgain`), em lotes de `ingest.max_audios_per_run`. Os vídeos vêm depois, em cada um, com a trilha daquele modelo relida e a outra mantida (`videoplan.Planner.Again`), em lotes de `ingest.max_videos_per_run`; todos dividem o laço de lotes (`reindex_batches.go`).

```mermaid
sequenceDiagram
    participant CLI as cli.runReindex
    participant P as ingest.Pipeline
    participant IX as storage.EmbeddingIndex
    participant E as llm.Embedder

    CLI->>P: NewPipeline(store, embedder, prefixo)
    CLI->>P: Reindex(index, modelo)
    P->>IX: EmbeddingModel()
    alt modelo mudou ou rebuild pendente
        P->>IX: StartReindex(modelo) (apaga os vetores)
    end
    loop lotes
        P->>IX: EventsWithoutEmbedding(lote)
        P->>E: Embed(cada pedaço)
        P->>IX: SaveEmbeddings
    end
```

---

## `cade sync`

Os três caminhos usam a mesma conversa (`syncsession`) sobre um `io.ReadWriter`: o processo do `ssh`, uma conexão TLS da rede local ou, num sentido só, um arquivo. O formato é JSON Lines comprimido em zstd (`syncdata`).

```mermaid
sequenceDiagram
    participant A as quem chama
    participant B as quem responde

    A->>B: Hello (versão, id, nome, modelo de embedding)
    B->>A: Hello
    A->>B: até onde já tenho de cada fonte sua
    B->>A: esquecidos e eventos que faltam, em lotes
    Note over A: cada lote e a posição dele<br/>na mesma transação
    B->>A: até onde já tenho de cada fonte sua
    A->>B: esquecidos e eventos que faltam, em lotes
```

- **O que mudou:** triggers em `events` dão um número novo a cada evento gravado ou alterado (`event_changes`), então nenhuma escrita escapa, venha de onde vier. O `forget` e os rostos têm as suas listas (`forget_changes`, `face_changes`, `forgotten_faces`). Quem recebe guarda até que número já viu de cada fonte de cada computador (`sync_cursors`), e o que veio de um computador não volta para ele.
- **Arquivos:** o UID de um arquivo daqui não muda. Fora daqui, ele é identificado pelo computador de origem mais o UID de lá (`files_elsewhere`), e por isso o mesmo caminho em dois computadores são dois eventos, mesmo quando a cópia passa por um terceiro.
- **Conflito (`syncdata/merge.go`):** num arquivo, vale a última palavra do computador dele. No resto, decide a regra da ingestão (`ingest.Replaces`) e, no empate, o próprio texto. Nada depende de quem chegou primeiro, então todos os computadores terminam iguais em qualquer ordem de troca.
- **Rede:** o `lanlink` é o único pacote do cade que pode importar `net` e `crypto/tls`, e só o `cade sync lan` o usa. Dois testes guardam isso: um lê os imports do binário dos quatro sistemas (`cmd/cade/network_test.go`), o outro roda os demais comandos com uma rede falsa (`TestNoOtherCommandUsesTheNetwork`).
- **Pareamento:** cada banco tem uma chave ed25519. O código de 80 bits não é enviado: ele autentica um HMAC sobre o material exportado daquela conexão TLS, então quem estiver no meio, com outra conexão de cada lado, não consegue reaproveitá-lo.
- **Trava:** a troca segura a mesma `ingestrun.Lock` do `ingest`.

---

## Banco

Um arquivo SQLite (`~/.local/share/cade/cade.db`), com as extensões sqlite-vec e FTS5. As migrações ficam em `internal/storage/sqlitestore/migrations.go` e estão listadas no [CHANGELOG](../CHANGELOG.pt-BR.md#migrações).

```mermaid
flowchart LR
    events["events<br/>uid, fonte, data, título,<br/>texto, metadado, content_hash,<br/>direction; índice do image_sha256"]
    chunks["chunks<br/>por texto: fonte, content_hash,<br/>posições no texto"]
    vec["chunk_embeddings<br/>(sqlite-vec, int8)<br/>fonte, first_at, last_at"]
    fts["chunks_fts<br/>(FTS5)"]
    ids["event_identifiers_fts<br/>(FTS5) hash do commit,<br/>caminho do arquivo"]
    people["event_people<br/>nomes por evento"]
    entities["entities<br/>tipo, chave, nome<br/>(pessoa, arquivo)"]
    links["event_entities<br/>evento, entidade, papel"]
    relations["relationships<br/>origem, relação, destino,<br/>evento de onde saiu"]
    reps["representations<br/>modalidade, tipo, modelo,<br/>revisão, conteúdo"]
    repvec["representation_vectors<br/>(sqlite-vec, int8)<br/>tipo"]
    scans["face_scans<br/>fotos já examinadas,<br/>modelo"]
    faces["faces<br/>posição, confiança,<br/>modelo, vetor"]
    verdicts["face_verdicts<br/>rosto, pessoa,<br/>confirmado ou rejeitado"]
    files["file_modifications<br/>versões anteriores<br/>(data, tamanho)"]
    settings["store_settings<br/>embedding_model,<br/>embedding_dimensions"]

    changes["event_changes,<br/>forget_changes, face_changes<br/>o que mudou, em ordem (#124)"]
    elsewhere["files_elsewhere<br/>computador e UID de origem"]
    computers["sync_computers, sync_cursors<br/>outros computadores e<br/>até onde foi cada troca"]

    events --> changes
    events --> elsewhere
    changes -.-> computers
    events -->|"fonte + content_hash"| chunks
    chunks --> vec
    chunks --> fts
    events --> ids
    events --> people
    events --> files
    events --> links --> entities
    entities --> relations
    events --> relations
    entities --> reps --> repvec
    entities --> scans --> faces --> verdicts
    entities --> verdicts
```

- **Pedaços por texto (#67):** eventos com o mesmo texto e a mesma fonte dividem um conjunto de `chunks`, vetores e entradas no `chunks_fts`; o evento chega a ele pelo `content_hash`. O conjunto é gravado com o primeiro evento do texto e apagado com o último (`releaseText` em `chunks.go`).
- **Palavras apagadas:** `chunks_fts` e `event_identifiers_fts` não guardam o texto (contentless), então um `DELETE` só grava uma marca e as palavras ficam nos blocos do índice, fora do alcance do `secure_delete` e do `VACUUM`. O `compact` do store (`forget`, retenção, `compact`, `reindex`) junta os segmentos com `optimize` antes do `VACUUM`; o fim de cada ingestão faz o mesmo só no índice que tem marcas (`EraseReplacedWords`). As opções `secure-delete` e `rebuild` do FTS5 recusam esse tipo de tabela (`keyword_erasure.go`).
- **Filtros na busca vetorial (CA9.1):** a fonte é uma coluna do vec0. A data não pode ser, porque os eventos de um texto podem estar anos distantes: o vec0 guarda a primeira e a última data deles (`first_at`, `last_at`), o KNN fica com os textos cujo intervalo cruza o período, e os eventos decidem. Se menos de k textos têm evento no período, o k aumenta até o limite do sqlite-vec (`search.go`). Cada texto achado vira um resultado por evento dele que passa nos filtros.
- **Identificadores por evento:** o hash de um commit e o caminho de um arquivo ficam no `event_identifiers_fts`, por evento; a busca por palavras junta os dois índices pelo BM25.
- **Entidades (#20):** o que vários eventos citam, uma linha por tipo e chave: uma pessoa pela `listing.NameKey` (as mesmas entradas do `event_people`, sem o título da conversa), um arquivo pelo caminho. `entity.RefsOf(ev)` deriva as entidades do evento; o `SaveEvent`, o `UpdateEvent` e a migração 15 usam a mesma função, então um banco migrado fica igual a um novo, e os coletores não sabem das entidades. O `forget` e uma edição apagam a entidade que fica sem evento (`entities.go`); `storage.EntityIndex` lê os dois sentidos. Uma entidade não tem datas: elas vêm dos eventos.
- **Relações (#21):** `entity.RelationsOf(ev)` deriva as relações que o evento afirma entre as entidades dele; hoje, o autor de um commit `changed` cada arquivo do commit (o caminho do arquivo é o do repositório mais o do commit, o mesmo `File` da fonte de arquivos). Uma relação é única por origem, relação, destino e evento; a `confidence` fica NULL quando a fonte a afirma. Apagar o evento ou uma das entidades apaga a relação (`ON DELETE CASCADE`). `storage.RelationIndex` lista as relações de saída e de entrada e percorre vários saltos nos dois sentidos com uma CTE recursiva, até `MaxRelationHops` (3).
- **Representações (#22):** o que um modelo derivou de uma entidade, uma por modalidade e tipo (`internal/representation`), com o modelo e a revisão que a escreveram. Hoje a descrição e o texto visível de uma imagem são representações da entidade `Image` (chave = SHA-256): o store as grava a partir de `event.Image()` ao gravar e editar o evento e guarda o evento sem elas (`event.WithoutImageText`); o texto do evento continua com a descrição, então a busca não muda. `DescribedImage` (reuso pelo hash) e `OutdatedImages` (`reindex --captions`) leem as representações, então o `imagecaption` não sabe da tabela. A transcrição de um áudio segue o mesmo caminho (#59): entidade `Audio` pelo SHA-256, papel `plays`, `event.WithoutTranscript`, `TranscribedAudio` e `OutdatedAudios`. Um vídeo (#60) usa as duas: os quadros descritos são entidades `Image` com o papel `video-frame`, a fala é a entidade `Audio` com o hash do arquivo, e a entidade `Video` (papel `records`) só serve para achar uma cópia pelo hash (`storage.VideoIndex`). O vetor de uma representação fica em `representation_vectors` (vec0, criada pelo primeiro vetor, com a dimensão dele); triggers o apagam junto com a representação ou quando o conteúdo muda, porque o vec0 não tem chave estrangeira. `storage.RepresentationIndex` grava, lista e busca por vetor.
- **Rostos (#23):** as três tabelas saem em cascata com a entidade `Image`. O `face_scans` registra também a foto sem rosto e a que teve um rosto esquecido, e é por isso que ele não volta. Um rosto confirmado liga a `Person` a cada evento que mostra a foto (papel `appears`, relação `appears_in`); esses vínculos são refeitos a partir de `face_verdicts` quando o evento é regravado. A semelhança é o `vec_distance_cosine` sobre a tabela comum, sem índice vec0, que guardaria números apagados até o `compact`.
- **Imagens fora de arquivos (#24):** uma mensagem do Teams guarda os endereços das imagens (`image_urls`); com imagens ligadas, o `ingest teams` lê os bytes do cache HTTP do perfil (`chromiumcache.ResponseBodies`), o `imagecaption.Planner.PlanImageBytes` os descreve pelo endereço, e a primeira imagem vira a `event.Image` da mensagem, que mostra a `Image` como um arquivo. Uma foto do WhatsApp só tem o nome do anexo: o store a liga (`shows`) à `Image` do arquivo de imagem guardado cujo caminho termina nesse nome, seja qual for gravado primeiro (`attachment_links.go`, migração 19).
- **Nome lido do e-mail (#24):** com `ingest.names_from_email`, o pipeline grava em cada commit o `author_alias` (`listing.NameFromEmail`); o índice de pessoas e as entidades o tratam como autor, e o `ingest git` acerta os commits guardados quando a opção muda.
- **Vizinhos no tempo (#21):** sem tabela. `timeline --around` e o `ask` leem os eventos da janela com `EventsBetween` (`timeline/around.go`, `rag/neighbors.go`).
