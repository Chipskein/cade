<p align="center">
  <img src="../assets/cade2.png" alt="cade mascot: a Go gopher filing folders" width="200">
</p>

# Referência de configuração

`cade init` grava `~/.config/cade/config.json` (no macOS, `~/Library/Application Support/cade/config.json`; no Windows, `%APPDATA%\cade\config.json`; `cade --config ARQUIVO` escolhe outro). Você pode usar o
[`config.example.json`](../config.example.json) como referência completa.

| Campo | Finalidade |
|---|---|
| `database_path` | Caminho do banco SQLite. |
| `ingest.redact` | Mascara segredos reconhecidos no texto (padrão `true`). Globs de arquivos e remoção de parâmetros de URL sempre valem. |
| `ingest.names_from_email` | Guarda em cada commit o nome que o e-mail do autor escreve (`fernanda.rocha@…` para `F. Rocha`), para o `ask` achar a pessoa no git e nas mensagens (padrão `false`). É um tipo novo de dado pessoal, então fica desligado até você ligar; o próximo `cade ingest git` preenche os commits guardados, e desligar apaga os nomes no próximo. Veja o [PRIVACY](../PRIVACY.pt-BR.md). |
| `ingest.max_image_bytes` | Imagens maiores que isso não são descritas (padrão 20 MiB); ficam só com o nome, como os outros binários. |
| `ingest.max_images_per_run` | Imagens novas descritas por `ingest` (padrão 50, ~20 min numa CPU de 6 núcleos); as outras ficam para as próximas execuções. |
| `ingest.max_pdf_bytes` | PDFs maiores que isso não são lidos (padrão 64 MiB); ficam só com o nome e marcados como ilegíveis. |
| `ingest.max_pdf_pages` | PDFs com mais páginas que isso não são lidos (padrão 500), como os acima. |
| `ingest.max_audio_bytes` | Áudios maiores que isso não são transcritos (padrão 256 MiB); ficam só com o nome e marcados como ilegíveis. |
| `ingest.max_audio_minutes` | Áudios mais longos que isso não são transcritos (padrão 180), como os acima. Vale a duração decodificada, não a que o arquivo declara. |
| `ingest.max_audios_per_run` | Áudios novos transcritos por `ingest` (padrão 20); os outros ficam para as próximas execuções. |
| `ingest.max_video_bytes` | Vídeos maiores que isso não são lidos (padrão 8 GiB); ficam só com o nome e marcados como ilegíveis. |
| `ingest.max_video_minutes` | Vídeos mais longos que isso não são lidos (padrão 180), como os acima. |
| `ingest.video_frames_per_minute` | No máximo tantos quadros descritos por minuto de vídeo (padrão 2). Uma tela que não muda rende menos. |
| `ingest.max_frames_per_video` | No máximo tantos quadros descritos por vídeo (padrão 60); um vídeo longo fica com menos por minuto. |
| `ingest.max_videos_per_run` | Vídeos novos lidos por `ingest` (padrão 5); os outros ficam para as próximas execuções. |
| `ingest.max_face_images_per_run` | Fotos em que se procuram rostos por `ingest` (padrão 500); as outras ficam para as próximas execuções. |
| `ingest.background.threads` | Threads de CPU de todos os modelos nas execuções `ingest start` e `ingest --gentle` (padrão `2`; `0` = núcleos físicos). |
| `ingest.background.gpu_layers` | Camadas na GPU de todos os modelos nessas execuções (padrão `-1` = todas); `0` deixa a GPU livre. |
| `ingest.background.busy_percent` | Parte do tempo em que os modelos podem trabalhar nessas execuções (padrão `50`, de `1` a `100`); eles descansam depois de cada chamada, e é isso que limita a GPU. |
| `ingest.background.max_images_per_run` | Substitui `ingest.max_images_per_run` nessas execuções (padrão `500`). |
| `ingest.background.max_audios_per_run` | Substitui `ingest.max_audios_per_run` nessas execuções (padrão `200`). |
| `ingest.background.max_videos_per_run` | Substitui `ingest.max_videos_per_run` nessas execuções (padrão `50`). |
| `ingest.background.max_face_images_per_run` | Substitui `ingest.max_face_images_per_run` nessas execuções (padrão `5000`). |
| `ingest.retention.max_age_days` | Limite opcional de idade, em dias, por fonte; vazio por padrão. Exemplo: `{ "teams": 365 }`. Aplicado depois de cada ingestão da fonte. |
| `ingest.retention.max_age_days.git` | Defina uma idade positiva em dias para git; `0` desativa a retenção. |
| `ingest.retention.max_age_days.browser` | Defina uma idade positiva em dias para browser; `0` desativa a retenção. |
| `ingest.retention.max_age_days.file` | Defina uma idade positiva em dias para arquivos; `0` desativa a retenção. |
| `ingest.retention.max_age_days.teams` | Defina uma idade positiva em dias para Teams; `0` desativa a retenção. |
| `embedding.model_path` | Caminho do modelo GGUF de embeddings. |
| `embedding.context_tokens` | Limite de contexto/tokens do embedding. |
| `embedding.threads` | Threads de CPU para embedding (`0` = núcleos físicos). |
| `embedding.gpu_layers` | Camadas na GPU para embedding (`-1` = todas; padrão `-1`, `0` no macOS, onde o Metal não foi testado). |
| `embedding.query_prefix` | Prefixo usado nos embeddings de consulta. |
| `embedding.document_prefix` | Prefixo usado nos embeddings de documento. |
| `generation.model_path` | Caminho do modelo GGUF de geração. |
| `generation.context_tokens` | Limite de contexto/tokens da geração. |
| `generation.threads` | Threads de CPU para geração (`0` = núcleos físicos). |
| `generation.gpu_layers` | Camadas na GPU para geração (`-1` = todas; padrão `-1`, `0` no macOS, onde o Metal não foi testado). |
| `vision.projector_path` | Projetor de visão (GGUF mmproj) do modelo de geração; só o `ingest` carrega, para descrever imagens. |
| `vision.context_tokens` | Contexto da geração ao descrever uma imagem (padrão 2048: imagem de 1024 px, o prompt e a descrição). |
| `audio.model_path` | Caminho do GGUF do modelo de fala; só o `ingest` e o `reindex --transcripts` carregam. |
| `audio.projector_path` | Projetor de áudio (GGUF mmproj) que acompanha o modelo de fala. |
| `audio.context_tokens` | Contexto do modelo de fala (padrão 1024: até 30 s de áudio e o que foi dito). |
| `audio.threads` | Threads de CPU para o modelo de fala (`0` = núcleos físicos). |
| `audio.gpu_layers` | Camadas na GPU para o modelo de fala (`-1` = todas; padrão `-1`, `0` no macOS, onde o Metal não foi testado). |
| `faces.detector_path` | Arquivo ONNX do YuNet, que acha os rostos; só o `ingest` carrega, na CPU. |
| `faces.recognizer_path` | Arquivo ONNX do SFace, que transforma cada rosto nos números que são comparados; idem. |
| `daemon.idle_minutes` | Minutos sem um `ask` até o `cade daemon` encerrar e liberar a memória (padrão `10`; `0` = só com `cade daemon stop`). |
| `sync.sources` | Fontes cujos eventos o `cade sync` manda para seus outros computadores, como `["git", "file"]` (padrão nenhuma: nada é enviado até você escolher). |
| `sync.faces` | Sincroniza também os rostos achados nas suas fotos e os nomes que você deu a eles (padrão `false`). Precisa estar ligado nos dois computadores, com `"file"` em `sync.sources`. |
| `sync.computer_name` | Como seus outros computadores mostram este (padrão: o nome do sistema). |
| `retrieval.top_k` | Quantidade de eventos considerados como evidência. |
| `retrieval.max_distance` | Corte de relevância para perguntas sem filtros. |
| `retrieval.max_best_distance` | Qualidade mínima do melhor resultado para responder. |
| `retrieval.max_answer_tokens` | Tamanho máximo da resposta em tokens. |
| `retrieval.mode` | Modo de busca (`hybrid`, `vector` ou `lexical`). |
| `retrieval.max_filtered_events` | Limite para ranqueamento por evento em consultas filtradas. |
| `sources.git_repositories` | Repositórios usados no `ingest git`. |
| `sources.git_authors` | Restringe ingestão a autores selecionados. |
| `sources.git_identities` | Identidades tratadas como "você". |
| `sources.browser_histories` | Arquivos de histórico usados no `ingest browser`. |
| `sources.teams_indexeddb_dirs` | Diretórios IndexedDB do Teams usados no `ingest teams`. |
| `sources.whatsapp_backups` | Arquivos `msgstore.db` do WhatsApp para Android, já decifrados, usados no `ingest whatsapp-backup` (veja [WhatsApp do Android](#whatsapp-do-android-experimental)). |
| `sources.indexeddb_schema_dir` | Pasta dos schemas de IndexedDB, um `<nome>.json` cada, gerados pelo `cade schema-discover` e editáveis à mão (padrão `~/.config/cade/idb-schemas`). |
| `sources.indexeddb_dirs` | Diretórios IndexedDB que cada schema lê, pelo nome do schema, ex.: `{"whatsapp": ["~/.floorp/<perfil>/storage/default/https+++web.whatsapp.com/idb"]}`; o `ingest <nome>` usa esses diretórios. |
| `sources.request_cache_urls` | As únicas URLs lidas do cache HTTP e da Cache API dos navegadores, como padrões com nome, ex.: `{"discord-messages": ["https://discord.com/api/v*/channels/*/messages*"]}`; `*` casa qualquer sequência de caracteres, e a origem é literal. Vazio (o padrão) não lê nada desses caches. |
| `sources.storage_origins` | As únicas origens lidas do localStorage e do Origin Private File System (OPFS), ex.: `["https://chatgpt.com"]`, no formato `scheme://host[:port]`. Vazio (o padrão) não lê nada desses armazenamentos. |
| `sources.directories` | Pastas usadas no `ingest file`. |
| `sources.ignored_dir_names` | Nomes de pastas ignoradas na ingestão de arquivos. |
| `sources.ignored_file_globs` | Padrões de nomes de arquivo ignorados; ao configurar, substitui a lista padrão inteira. |
| `sources.max_file_bytes` | Tamanho máximo de arquivo para ingerir texto. |
| `sources.images` | Descreve os arquivos png, jpeg e webp de `sources.directories` com o modelo de visão local (padrão `false`; o `cade init` pergunta). |
| `sources.pdfs` | Lê o texto dos arquivos PDF de `sources.directories` (padrão `false`; o `cade init` pergunta). As páginas escaneadas só são descritas com `sources.images` também ligado, e esperam até lá. |
| `sources.audio` | Transcreve os arquivos de áudio (wav, mp3, flac, ogg, opus, m4a) de `sources.directories` com o modelo de fala local (padrão `false`; o `cade init` pergunta). |
| `sources.video` | Lê os vídeos (mp4, m4v, mov, mkv, webm) de `sources.directories` (padrão `false`; o `cade init` pergunta). Os quadros também precisam de `sources.images`, e a fala, de `sources.audio`; com os dois desligados, a config é recusada. |
| `sources.faces` | Acha os rostos nos arquivos de imagem de `sources.directories`, para você dizer de quem são (padrão `false`; exige `sources.images`). Isso guarda dados biométricos das pessoas das suas fotos: veja [PRIVACY.pt-BR.md](../PRIVACY.pt-BR.md). |
| `ui.language` | Idioma da interface (`auto`, `pt`, `en`). |
| `ui.date_order` | Ordem de leitura de datas numéricas. |
| `tasks.task_url_patterns` | Regexes usadas para detectar links de tarefas. |

## Links de tarefas

O `cade tasks` mostra **PR aberto** quando o histórico local registra uma visita à página de criação do PR; sem rede, não dá para saber se ele foi aprovado ou mergeado. Para reconhecer um rastreador específico do projeto, como o Proj4me, adicione um padrão:

```json
"task_url_patterns": ["proj4\\.me/projects/(\\d+)/tasks/(\\d+)"]
```

## Comportamento da ingestão de arquivos

**O que é lido:** texto UTF-8 válido (sem bytes NUL) até `sources.max_file_bytes` (padrão 256 KiB). Arquivos maiores são registrados sem conteúdo. Imagens (png, jpeg, webp) com `sources.images` ligado recebem uma descrição do modelo de visão local no lugar do texto bruto.

**PDFs:** com `sources.pdfs` ligado, o texto de cada página de um PDF, de qualquer tamanho até `ingest.max_pdf_bytes` e `ingest.max_pdf_pages`. Uma página com quase nenhum texto e uma imagem cobrindo a maior parte dela conta como escaneada: com `sources.images` também ligado, essa imagem vai para o modelo de visão, sob o mesmo `ingest.max_images_per_run`; com ele desligado, a página espera, e é descrita quando as imagens forem ligadas. PDFs cifrados ou corrompidos, os acima dos limites e os escaneados em JBIG2 ou JPEG 2000 ficam com o que deu para ler, e nunca param um `ingest`. Um PDF guardado só pelo nome antes de os PDFs serem ligados é lido na execução seguinte. Desligar os PDFs mantém o que foi lido; o `cade forget` apaga.

**Áudios:** com `sources.audio` ligado, o que é dito em cada arquivo wav, mp3, flac, ogg, opus ou m4a, transcrito pelo modelo de fala que `go tool mage speechModels` baixa (em português, inglês e outras línguas, reconhecidas sozinhas). O `ask` cita o arquivo e o instante ("reuniao.m4a, 12:40"), que é onde começa o trecho de até 30 s com a resposta. O arquivo é decodificado inteiro antes de o modelo carregar: um corrompido, ou acima de `ingest.max_audio_bytes` ou `ingest.max_audio_minutes`, fica só com o nome e nunca para um `ingest`. Cada áudio é transcrito uma vez, e um movido ou copiado reaproveita a transcrição; passado `ingest.max_audios_per_run`, os outros esperam as próximas execuções. Um áudio guardado pelo nome antes de ligar é transcrito na próxima execução. Depois de trocar o modelo, `cade reindex --transcripts` transcreve de novo os guardados. Desligar mantém o que foi transcrito; o `cade forget` remove. Veja a [PRIVACY](../PRIVACY.pt-BR.md#áudios) antes de ligar para gravações com outras pessoas.

**Vídeos:** com `sources.video` ligado, o que um vídeo mostra e o que é dito nele. `sources.images` liga os quadros e `sources.audio`, a fala; ligar o outro depois completa os vídeos guardados na próxima execução. O `ask` cita o arquivo e o instante ("reuniao.mp4, 3:15"). Arquivos com H.264, H.265, VP8, VP9 ou AV1 são lidos sem instalar nada. A cada 10 segundos um quadro é examinado, o que repete o anterior é descartado, e os que mais mudam são descritos, até `ingest.video_frames_per_minute` e `ingest.max_frames_per_video`. Eles não contam em `ingest.max_images_per_run`. Um arquivo corrompido ou acima de um limite fica só com o nome e nunca para um `ingest`. Um vídeo movido ou copiado reaproveita o que foi lido. O `cade reindex --captions` e o `--transcripts` também refazem os vídeos depois de trocar o modelo. Desligar mantém o que foi lido; o `cade forget` remove.

**Rostos:** com `sources.faces` ligado, cada `ingest` procura rostos nos arquivos de imagem depois de lê-los, com os dois modelos que `go tool mage faceModels` baixa (39 MB). Ninguém recebe nome automaticamente: `cade faces name "Ana" foto.jpg` diz de quem é um rosto, e `cade faces review` mostra os parecidos com pessoas que você já nomeou, para confirmar ou rejeitar. Depois disso, o `ask` acha as fotos em que uma pessoa nomeada aparece. Só arquivos de imagem são examinados, não imagens do Teams, vídeos nem páginas de PDF, e rostos muito pequenos numa foto de grupo podem não ser achados. Desligar mantém o que foi achado; `cade faces forget` apaga tudo.

**O que é ignorado:**
- Arquivos não-UTF-8 e arquivos com bytes NUL (binários).
- Diretórios cujo nome está em `sources.ignored_dir_names` (padrão: `.git`, `node_modules`, `vendor`, `__pycache__`, `.venv`, `target`) — toda a subárvore é pulada.
- Arquivos que casam com `sources.ignored_file_globs` (padrão: `.env*`, `*.pem`, `*.key`, `id_rsa*`, `id_ed25519*`, `*.p12`, `*.pfx`, `credentials*`, `.netrc`, `.npmrc`, `.pypirc`, `.git-credentials`). Definir esse campo substitui a lista padrão inteira.

**Pedaços:** o texto é dividido em pedaços de 1.200 caracteres com sobreposição de 120 caracteres, para que uma frase cortada na borda apareça inteira em um dos pedaços. Cada pedaço recebe seu próprio vetor de embedding.

**Detecção de mudança:** o cade guarda um hash do conteúdo por arquivo. Um arquivo sem alteração é ignorado na próxima execução; um arquivo alterado substitui a entrada anterior. Um arquivo removido da pasta é marcado como apagado e deixa de aparecer nos resultados.

## Como a busca funciona

O `cade ask` executa uma **busca híbrida**: similaridade vetorial (embedding contra pedaços) e palavras-chave (BM25/FTS5) são executadas de forma independente e depois mescladas por **reciprocal rank fusion** — a pontuação de cada evento é `Σ 1/(60 + posição)` nas duas listas, para que o topo de nenhuma delas afogue a outra. O modo pode ser alterado com `retrieval.mode` (`hybrid`, `vector` ou `lexical`).

A busca vetorial percorre todos os pedaços de forma linear (sem índice aproximado). Numa CPU de 6 núcleos, isso custa ~114 ms para 100 mil eventos (sem filtro; veja [`bench/baseline-cpu.txt`](../bench/baseline-cpu.txt)). Um filtro de data ou fonte reduz proporcionalmente. Medições detalhadas em [BENCHMARKS.pt-BR.md](BENCHMARKS.pt-BR.md).

## Espaço em disco

Os vetores são a maior parte do banco. O sqlite-vec os guarda em blocos de 1.024 posições e nunca reaproveita uma posição apagada, então o `cade forget`, os eventos atualizados e as migrações deixam posições vazias que a busca continua lendo. O `cade doctor` avisa quando 20% delas estão vazias; o `cade compact` então reescreve os blocos só com os vetores vivos e diminui o arquivo. Não carrega modelo e mantém os mesmos resultados, mas precisa de espaço livre para uma cópia dos vetores (~3 KB por pedaço) enquanto roda. O `cade reindex` deixa os blocos cheios e compacta o arquivo sozinho. Medições em [BENCHMARKS.pt-BR.md](BENCHMARKS.pt-BR.md#compactação-dos-vetores-65).

## Custo da descrição de imagens

Com `sources.images` ligado, cada imagem custa cerca de 1,8 s numa RTX 3060 e 21 s numa CPU de 6 núcleos: uma pasta com 1.000 capturas leva ~30 min com GPU e ~6 h em CPU, divididos entre execuções por `ingest.max_images_per_run`. Medições em [BENCHMARKS.pt-BR.md](BENCHMARKS.pt-BR.md).

## Fonte Teams *(experimental)*

- Depende do formato interno do IndexedDB que o cliente web do Teams grava num perfil Chromium — o formato pode mudar sem aviso.
- Só enxerga o que o cliente tem em cache. Uma conversa que você nunca abriu não tem mensagens aqui.
- Mensagens apagadas na origem depois da ingestão permanecem no cade até `cade forget`.
- Ingere apenas mensagens de chat — não eventos de calendário nem histórico de chamadas.

Aponte `sources.teams_indexeddb_dirs` para o diretório do IndexedDB do perfil do Teams: um diretório `*.indexeddb.leveldb` no Chromium (ex.: `~/.config/teams-for-linux/Partitions/teams-4-linux/IndexedDB/https_teams.cloud.microsoft_0.indexeddb.leveldb`) ou o diretório `idb` da origem do Teams no Firefox e no Floorp (ex.: `~/.floorp/<perfil>/storage/default/https+++teams.microsoft.com/idb`). No Windows, o `cade init` também oferece o novo app desktop do Teams, cujo perfil WebView2 guarda o mesmo IndexedDB (`~/AppData/Local/Packages/MSTeams_8wekyb3d8bbwe/LocalCache/Microsoft/MSTeams/EBWebView/WV2Profile_tfw/IndexedDB/…`); esse caminho ainda não foi conferido numa máquina de verdade (#54).

## Outros aplicativos por schemas de IndexedDB *(experimental)*

Aplicativos que guardam os dados no IndexedDB do navegador podem ser ingeridos sem código próprio. O modelo local escreve um **schema** uma vez por aplicativo: um arquivo JSON que diz em que store estão as mensagens e de onde vem cada campo. A ingestão lê com o schema e nunca roda o modelo. São lidos perfis Chromium (`*.indexeddb.leveldb`) e perfis do Firefox e do Floorp (`storage/default/<origem>/idb`).

Um schema diz qual armazenamento do navegador ele lê (`records.kind`). O cade lê o IndexedDB (`indexeddb`), o localStorage (`local_storage`), o Origin Private File System (`opfs`), o cache HTTP (`http_cache`) e a Cache API (`cache_api`). Os comandos descobrem qual armazenamento um diretório guarda pela estrutura dele.

**Caches de requisições (cache HTTP e Cache API).** Alguns apps não guardam mensagens no IndexedDB, mas o navegador guarda em cache as respostas da API que as trazem: as últimas mensagens de cada canal aberto no Discord, por exemplo, até o navegador descartá-las. Um cache de requisições tem as respostas de todos os sites, então o cade só lê as URLs que você nomeia em `sources.request_cache_urls`; sem nenhuma, não lê nada desses caches. Cada nome é o que o `records.container` de um schema seleciona, quaisquer que sejam os ids na URL; o corpo precisa ser JSON (gzip, deflate, br e zstd são decodificados).

| Armazenamento | Chromium e apps Electron | Firefox e Floorp |
|---|---|---|
| Cache HTTP | `Cache/Cache_Data` (ex.: `~/.config/discord/Cache/Cache_Data`) | `cache2` no diretório de cache do perfil (ex.: `~/.cache/floorp/<perfil>/cache2`) |
| Cache API | `Service Worker/CacheStorage/<hash da origem>` | `storage/default/<origem>/cache` |

Para o Discord, com o schema revisado de `testdata/idb-schemas/discord.json` copiado para `sources.indexeddb_schema_dir`:

```json
"request_cache_urls": {
  "discord-messages": [
    "https://discord.com/api/v*/channels/*/messages*",
    "https://discordapp.com/api/v*/channels/*/messages*"
  ]
},
"indexeddb_dirs": {"discord": ["~/.config/discord/Cache/Cache_Data"]}
```

Depois, `cade ingest discord`. Só se lê o que ainda está no cache: os canais que você abriu, até o navegador descartá-los; uma mensagem que está em duas respostas é um evento só.

**Armazenamentos do site (localStorage e OPFS).** Os sites guardam estado no localStorage e no Origin Private File System. O localStorage de um perfil tem todos os sites, tokens de sessão entre eles, então o cade só lê as origens que você nomeia em `sources.storage_origins` (`scheme://host[:porta]`); sem nenhuma, não lê nada desses armazenamentos, e um diretório configurado de outra origem é um erro que a nomeia. Cada item do localStorage é um registro cujo `records.container` é a chave do item, com o valor em árvore quando é JSON e texto nos outros casos. Cada arquivo do OPFS é um registro cujo `namespace_prefix` é comparado com o diretório dele e cujo contêiner é o nome; só arquivos JSON de até 16 MiB são decodificados (um banco SQLite no OPFS, como o do Notion, não é lido).

| Armazenamento | Chromium e apps Electron | Firefox e Floorp |
|---|---|---|
| localStorage | `Local Storage/leveldb` (todas as origens do perfil) | `storage/default/<origem>/ls` |
| OPFS | `File System/<número>`, o número que o banco `File System/Origins` dá à origem; outros buckets (`WebStorage/<id>/FileSystem`) não são lidos | `storage/default/<origem>/fs` |

Uma origem particionada (um site dentro de outro, `^partitionKey=` no Firefox) ou de um contêiner do Firefox nunca é lida. Para os rascunhos não enviados do ChatGPT, as únicas mensagens que um levantamento dos apps do dia a dia achou nesses armazenamentos (2026-10), com o schema revisado de `testdata/idb-schemas/chatgpt-drafts.json` copiado para `sources.indexeddb_schema_dir`:

```json
"storage_origins": ["https://chatgpt.com"],
"indexeddb_dirs": {"chatgpt-drafts": ["~/.floorp/<perfil>/storage/default/https+++chatgpt.com/ls"]}
```

1. `cade schema-discover --name whatsapp <diretório>` lê o diretório, pergunta ao modelo (duas perguntas curtas, sob uma gramática que só aceita caminhos que existem) e salva `whatsapp.json` em `sources.indexeddb_schema_dir`. `--print` só mostra; `--force` substitui um já salvo; `--source` dá a fonte dos eventos quando ela é diferente do nome.
2. Acrescente o diretório em `sources.indexeddb_dirs` (o comando mostra a linha) e rode `cade ingest whatsapp`. Cada schema salvo vira uma fonte com o mesmo nome; um com o nome de uma fonte embutida (`teams`, `git`…) é ignorado.
3. Revise o schema: o rascunho de um modelo pequeno às vezes lê um campo do caminho errado. Na amostra do Teams ele acertou o store, os ids, o remetente e as horas, mas não pôs condição para mensagens de sistema; no WhatsApp Web leu a conversa do id de uma chave de criptografia. Edite o arquivo à mão; ele é conferido ao ser carregado.

**Formato do schema** (`version` 2, `target` `message/1`):

| Chave | Significado |
|---|---|
| `records` | `kind` é o armazenamento (`indexeddb`, `local_storage`, `opfs`, `http_cache`, `cache_api`); `namespace_prefix` e `container` escolhem os registros (no IndexedDB, o começo do nome do banco e o object store; no localStorage, nada e a chave do item; no OPFS, o diretório e o nome do arquivo; nos caches de requisições, o nome do cache, vazio no cache HTTP, e o nome em `sources.request_cache_urls`); `each`, quando presente, os itens de cada registro que são mensagens (`$.messageMap.<id>`), cujos caminhos podem então ler o registro com `^`. |
| `require` | Condições que um item precisa cumprir: `in` / `not_in` (valores do texto em `path`), `kind_not` (`object`, `undefined`…; um valor ausente é `undefined`). |
| `fields` | `message_id`, `conversation_id`, `sent_at` (obrigatórios); `sender`, `sender_id`, `conversation`, `text`, `sent_by_me`, `revision`. |
| `paths` do campo | Lidos em ordem; o primeiro com valor vence. |
| `split` do campo | `separator` e `index`: fica com uma parte de um valor composto (`false_<chat>_<id>`). Um flag também lê uma parte igual a `true`. |
| `transform` do campo | Texto: `trim`, `html_text`. Hora: `unix_ms`, `unix_s`, `iso8601`; um `Date` do JavaScript não precisa de nenhum. |
| `lookup` do campo | Lê `values` (o primeiro com valor) do registro em outro `namespace_prefix` e `container`, do mesmo armazenamento, cujo `match` é igual ao `key_path` do item, ou ao valor de outro campo (`key_field`, um nível). |
| `default`, `required` do campo | O valor quando nada mais tem um; `required` descarta o item quando o campo fica vazio. |

Schemas salvos como `version` 1 (de antes do `kind`) continuam funcionando sem edição: são lidos como `indexeddb`, com `database_prefix` e `store` no lugar de `namespace_prefix` e `container`, e uma substituição os grava como versão 2.

Os caminhos usam a notação que o `cade teams-schema` mostra: `$` é o registro ou o item, `.chave`, `[]` itens de lista, `{}` valores de Map, `<>` membros de Set, e `.<id>` / `.<text>` para chaves que são dados (casam com toda chave assim). O UID de uma mensagem é a fonte, o id da conversa e o id da mensagem, então a mesma mensagem lida duas vezes continua um evento só.

Com `each`, um caminho que começa com `^` lê o registro que contém o item, não o item (`^.title`), para o que só o registro tem: o ChatGPT guarda o id e o texto de cada mensagem dentro da conversa, e o id, o título e a hora só na conversa. O `^` é recusado sem `each`, no próprio `each` e no `match` e nos `values` de um lookup; o `schema-discover` oferece assim os valores únicos do registro. Para as conversas do ChatGPT no Chrome, com o schema revisado de `testdata/idb-schemas/chatgpt.json` copiado para `sources.indexeddb_schema_dir`:

```json
"indexeddb_dirs": {"chatgpt": ["~/.config/google-chrome/Default/IndexedDB/https_chatgpt.com_0.indexeddb.leveldb"]}
```

O ChatGPT não guarda hora nem autor por mensagem, então toda mensagem fica com a última atualização da conversa como hora e sem remetente.

**Quando o aplicativo muda.** Aplicativos mudam o jeito de guardar os dados sem aviso. Um schema feito pelo `schema-discover` guarda uma impressão digital: os caminhos que ele lê com os tipos, sem valores.

- `cade schema-check [NOME…]` compara cada schema com os diretórios dele agora e lista os caminhos que sumiram ou mudaram de tipo. Ele sai com erro enquanto houver mudança sem resolver, então pode rodar num timer; o `ingest` só lê e aponta para ele quando nada mais mapeia.
- `cade schema-check --update` regenera o que mudou. O modelo também lê o schema atual e a mudança. O schema novo só substitui o atual se mapear pelo menos tantas mensagens e mantiver o UID de pelo menos 90% delas; o atual vai para `history/<nome>.<revisão>.json`. Senão, ele é salvo como `<nome>.candidate.json` para revisão, e a ingestão nunca o lê.
- `--rekey` aceita também um schema que muda a identidade das mensagens (o aplicativo trocou o campo de id): as mensagens já indexadas ganham o UID novo, depois de uma cópia `cade.db.before-rekey-<data>`. Uma mensagem esquecida continua esquecida.
- `cade schema-discover --rollback --name NOME` volta à revisão anterior.

`idb-discover` e `idb-check`, os nomes de quando os schemas só liam IndexedDB, continuam rodando os mesmos comandos.

Uma troca de schema nunca apaga eventos já indexados. Uma revisão nova que lê uma mensagem de outro jeito a substitui na próxima ingestão, se o aplicativo ainda a tiver; uma mensagem que já saiu do cache do aplicativo fica com o que a revisão antiga leu.

**Limites.** O WhatsApp Web cifra o corpo das mensagens no IndexedDB, então as mensagens dele são indexadas só por metadados (quem, qual conversa, quando, se foi você que enviou); o banco do Android completa o texto delas (próxima seção). Os filtros de mensagem por pessoa e direção do `ask` por enquanto só funcionam para o Teams.

## WhatsApp do Android *(experimental)*

O WhatsApp para Android guarda todas as mensagens no `msgstore.db` e faz o backup dele cifrado como `msgstore.db.crypt15`. O cade só lê o banco decifrado: decifre o backup você mesmo com a chave de 64 dígitos que o aplicativo mostra ao ativar o backup criptografado de ponta a ponta (por exemplo com o [wa-crypt-tools](https://github.com/ElDavoo/wa-crypt-tools): `wadecrypt <chave> msgstore.db.crypt15 msgstore.db`). O cade nunca decifra, nem pede ou guarda a chave.

```json
"whatsapp_backups": ["~/whatsapp/msgstore.db"]
```

O `cade ingest whatsapp-backup [ARQUIVO…]` lê uma cópia de cada arquivo; o arquivo em si nunca é aberto pelo SQLite. Os eventos têm a fonte `whatsapp`, a mesma do schema do WhatsApp Web:

- **Mensagens que o WhatsApp Web já indexou** (só por metadados) são achadas pelo id da mensagem, que os dois clientes compartilham, na mesma conversa. Cada uma mantém o evento e ganha o texto: nenhum evento a mais. Um `ingest whatsapp` depois não apaga o texto, e importar o mesmo arquivo de novo não muda nada.
- **As outras mensagens** viram eventos novos, com o id que o WhatsApp Web daria a elas, para que o Web, ao lê-las depois, as encontre já gravadas (o id reconstruído bateu com o do Web em 95% das mensagens de um banco real).
- **O que entra:** texto, fotos, vídeos, áudios, documentos, figurinhas, contatos, localizações e enquetes, com a legenda quando houver e o nome do arquivo anexo. Avisos do sistema, chamadas e mensagens apagadas ficam de fora.
- **Nomes:** o `msgstore.db` não tem os nomes dos contatos (eles ficam no `wa.db`). O nome dos grupos vem do banco; o das pessoas, dos eventos que o WhatsApp Web já indexou; quem não estiver lá fica `desconhecido`.

Rode o `ingest whatsapp` antes do primeiro `ingest whatsapp-backup`, para que as mensagens que o Web tem sejam completadas em vez de ganharem id novo. Um histórico grande demora na primeira vez: o texto de cada mensagem passa pelo embedding.

## Criptografia do banco

Desligada por padrão ([#111](https://github.com/Chipskein/cade/issues/111)). A criptografia de disco continua sendo a proteção principal; o banco cifrado acrescenta as cópias da sua pasta pessoal que saem da máquina (backups, sincronização). O que ela cobre e o que não cobre está no [PRIVACY](../PRIVACY.pt-BR.md#criptografia); o custo, nos [BENCHMARKS](BENCHMARKS.pt-BR.md#banco-cifrado-111).

```sh
cade encrypt   # pede confirmação (--yes em scripts); mostra a chave de recuperação
cade doctor    # "criptografia": onde a chave está, e cópias ainda em texto puro
cade decrypt   # volta para texto puro; tira a chave do cofre
```

- **A chave:** o `cade encrypt` gera uma chave aleatória e a guarda no cofre do sistema, e a lê de volta antes de mexer no banco. Onde não há cofre, a chave é uma frase-senha (12 caracteres ou mais).

| Sistema | Onde a chave fica |
|---|---|
| Linux com systemd 256 ou mais novo | `systemd-creds --user`, selada em `cade.db.key.cred` ao lado do banco; soma ~0,8 s a cada comando |
| macOS | o Keychain de login, item `cade-database` |
| Windows | DPAPI, selada em `cade.db.key.dpapi` ao lado do banco |
| FreeBSD, Linux mais antigo | uma frase-senha: `CADE_DB_PASSPHRASE`, ou digitada no terminal |

- **Chave de recuperação:** o `cade encrypt` a mostra uma vez, em grupos de cinco caracteres. Guarde fora da máquina (num gerenciador de senhas, no papel). Numa máquina cujo cofre não tem a chave (reinstalação, TPM novo, cópia restaurada em outro lugar), defina `CADE_DB_RECOVERY_KEY` com ela; um erro de digitação falha na soma de verificação. Sem a chave e sem a chave de recuperação o banco não abre, e as fontes de onde ele veio podem ter expirado.
- **Onde a chave é procurada**, nesta ordem: `CADE_DB_RECOVERY_KEY`, `CADE_DB_PASSPHRASE`, o cofre, uma frase-senha digitada no terminal. Quando nenhum a tem, o erro lista todos os lugares. Um banco em texto puro abre como antes, sem procurar.
- **Ingestão agendada:** o timer do systemd lê o `systemd-creds` sem sessão gráfica. Com frase-senha, ponha `CADE_DB_PASSPHRASE` no ambiente do serviço (`systemctl --user edit cade-ingest.service`), já que o timer não tem terminal para digitá-la.
- **Cópias:** o `cade encrypt` e o `cade decrypt` tiram antes uma cópia completa (`cade.db.before-encrypt-*`, cifrada; `cade.db.before-decrypt-*`, em texto puro), precisam de espaço livre para duas cópias do banco e seguram a trava da ingestão enquanto rodam. As cópias de antes do `cade encrypt` continuam em texto puro: ele as lista, o `cade doctor` avisa enquanto sobrar alguma e o `cade forget --backups` as apaga.
- **Antes da primeira ingestão,** o `cade encrypt` cria o banco já cifrado, então nada é gravado em texto puro.

## Vários computadores

O `cade sync` junta o que os seus computadores guardam ([#124](https://github.com/Chipskein/cade/issues/124)). Depois dele, cada banco responde ao `ask` sozinho, com os outros desligados. O que sai da máquina, e o que o protege no caminho, está no [PRIVACY](../PRIVACY.pt-BR.md#vários-computadores); o custo, nos [BENCHMARKS](BENCHMARKS.pt-BR.md#sincronizar-computadores-124).

Primeiro escolha, no `config.json` de **cada** computador, as fontes que ele manda. Sem nenhuma, ele só recebe:

```json
{ "sync": { "sources": ["git", "file"], "computer_name": "notebook" } }
```

Depois use o caminho que servir:

| Quando | Comando |
|---|---|
| o outro computador atende SSH | `cade sync ssh usuario@desktop` |
| os dois estão na mesma rede local | `cade sync lan` |
| eles nunca se encontram | `cade sync pack` e `cade sync unpack`, com um arquivo |

Os três mandam só o que mudou desde a última troca. Se uma for interrompida, o que chegou fica guardado, e rodar de novo continua dali. O `ssh` e o `lan` vão nos dois sentidos de uma vez; um pacote vai em um só. Uma troca e um `ingest` não rodam ao mesmo tempo num computador: o que vier depois para e avisa.

### Por SSH

```sh
cade sync ssh usuario@desktop
cade sync ssh usuario@desktop --remote-command '~/.local/bin/cade'   # quando o cade não está no PATH de uma sessão SSH
```

- **Ele roda o seu `ssh`,** com o seu `~/.ssh/config`, chaves e `known_hosts`, e chama o `cade sync answer` do outro lado. Só o outro computador precisa de um servidor SSH.
- **Para uma chave poder sincronizar e nada mais,** ponha isto no `~/.ssh/authorized_keys` do computador que responde, numa linha só: `restrict,command="/home/voce/.local/bin/cade sync answer" ssh-ed25519 AAAA…`
- **Com o outro banco cifrado,** o cofre dele é tentado primeiro. Se o cofre não abrir numa sessão SSH, o cade pede a chave de recuperação aqui e a manda por dentro da conexão SSH.

### Na rede local

```sh
# uma vez, para parear
cade sync lan pair                    # em um: mostra os endereços dele e um código, que vale 5 minutos
cade sync lan pair 192.168.0.10       # no outro: pede o código

# para sincronizar
cade sync lan listen                  # em um: atende os pareados até o Ctrl-C
cade sync lan desktop                 # no outro: o nome do que está atendendo
cade sync lan desktop --at 192.168.0.23   # quando o endereço dele mudou
cade sync lan unpair desktop
```

- **Porta 47124/TCP,** ou a do `--port`. Um firewall no computador que atende precisa liberá-la; o Windows pergunta na primeira vez.
- **Só endereços, em número:** nomes não são resolvidos, e um endereço de fora da rede local é recusado.

### Com um arquivo

```sh
cade sync key                     # em um: mostra a chave dos pacotes, criada no primeiro uso
cade sync key --enter             # no outro, uma vez: digita essa chave
cade sync pack mudancas.cade      # grava o arquivo cifrado
cade sync unpack mudancas.cade    # no outro computador
```

- **O primeiro pacote leva tudo** o que está em `sync.sources`. Depois que um voltar do outro computador, `--to NOME` empacota só o que falta naquele.
- **Um arquivo danificado, ou feito com outra chave, é recusado inteiro.** Desempacotar o mesmo arquivo duas vezes não muda nada.

### Depois de uma troca

- **Um arquivo de outro computador** aparece com o nome dele: `notebook:/home/voce/notas.md`. O mesmo caminho em dois computadores são dois eventos. A ingestão nunca marca os arquivos de outro computador como apagados.
- **O mesmo commit ou a mesma mensagem nos dois** é um evento só. Um commit fica com o caminho do repositório do computador em que foi guardado primeiro.
- **Os vetores vão junto** quando os dois usam o mesmo modelo de embedding. Senão, são calculados aqui no fim; o `cade sync embed` continua se isso for interrompido. No computador que responde, o cálculo roda em segundo plano e escreve no `ingest.log`.
- **`cade sync status`** lista os computadores, quando cada um sincronizou e o que este manda. O `cade doctor` também mostra.
- **`--full`** (`ssh` e `lan`) pede tudo de novo ao outro lado.
- **Esquecer:** `cade forget --uid`, `--match` e `--person` chegam aos outros computadores na próxima sincronização deles. O `cade forget FONTE` vale só para este computador, a menos que você acrescente `--everywhere` ([PRIVACY](../PRIVACY.pt-BR.md#esquecer-em-todos-os-computadores)).
- **Rostos** só vão com `sync.faces` ligado nos dois computadores e `"file"` em `sync.sources`. Quando os dois dão nomes diferentes ao mesmo rosto, fica a resposta mais recente. O `cade faces forget` vale só para este computador.
- **Um cade mais novo** do outro lado é recusado antes de qualquer coisa ser guardada: atualize este.
- **Um banco copiado de outro computador** tem a identidade dele, e os dois se recusam a sincronizar. No computador que recebeu a cópia, rode `cade sync new-identity NOME`, com o nome do original: os arquivos dela passam a ser daquele computador, os rostos achados neles são apagados aqui, e o próximo `cade ingest file` lê os deste.

## Modelos carregados para o `ask`

Cada `cade ask` carrega os dois modelos e os libera no fim. O `cade daemon` os mantém carregados entre as perguntas:

```sh
cade daemon start    # carrega os dois modelos em segundo plano e volta quando estiver pronto
cade daemon status   # pid, desde quando, quantas perguntas; o `cade doctor` também mostra
cade daemon stop     # encerra e libera a memória
cade daemon run      # o mesmo sem sair do terminal
```

- **Quando compensa:** na GPU, onde corta 59–78% do tempo até o primeiro token e ocupa ~2,2 GB de memória da GPU ([BENCHMARKS](BENCHMARKS.pt-BR.md#ask-com-os-modelos-carregados-109)). Na CPU quase não economiza.
- **Opt-in:** só você o inicia. Ele encerra depois de `daemon.idle_minutes` sem perguntas (padrão 10).
- **As respostas não mudam:** o `ask` abre o banco, busca e imprime como antes, e só as chamadas aos modelos vão para o daemon. Cada pergunta começa com a memória do modelo vazia.
- **Uma pergunta por vez:** um segundo `ask` espera o primeiro.
- **Depois de mudar** os modelos, as configurações deles ou a versão do cade, o `ask` avisa, ignora o daemon e carrega os próprios modelos, até você reiniciá-lo.
- **Memória para o `ingest`:** ele carrega os próprios modelos, com ou sem o daemon. Numa GPU pequena, rode `cade daemon stop` antes.
- **Arquivos:** a trava, o log e o socket (`daemon.lock`, `daemon.log`, `daemon.sock`) ficam em `~/.local/state/cade` (ou sob `$XDG_STATE_HOME`). O Windows usa um named pipe no lugar do socket.

## Saída em JSON para agentes de IA

Para usar o cade com um agente de IA (Claude Code, Codex), deixe-o rodar os comandos com `--json`. O documento vai para o stdout; avisos e progresso vão para o stderr, então leia só o stdout. Um resultado vazio é `[]`. Os códigos do JSON não mudam com o idioma da interface. Não há nada a configurar.

Leia antes a [PRIVACY](../PRIVACY.pt-BR.md#saída-em-json-e-agentes-de-ia): o que um agente na nuvem lê sai do seu computador.

### `cade timeline --json`

```sh
cade timeline --json ontem
cade timeline --json --source git 2026-09-01 2026-09-07
cade timeline --json --around UID --window 4h
```

Um array, do mais antigo ao mais novo, com uma referência por evento: `uid`, `source`, `occurred_at`, `locator` (`repositório@hash`, URL, caminho ou link da mensagem) e `summary`. `--source`, `--all-authors` e `--window` valem como na saída em texto. No `--around`, o evento perguntado vem com `"anchor": true`.

### `cade tasks --json`

```sh
cade tasks --json hoje
cade tasks --json --all 2026-09-01 2026-09-07
```

Um array de tarefas: `key`, `title`, `status` (`pr_aberto`, `em_andamento`), `involvement` (`sua`, `consultada`, `citada_por_outros`), `prs` (`ref`, `title`, `opened_at`, `link`: `exata` ou `provavel`) e `evidence`, as referências dos eventos dela. Sem `--all`, as tarefas citadas só por outras pessoas ficam de fora. As contagens que o texto mostra para elas e para os eventos sem tarefa não entram no JSON.

### `cade ask --json --no-answer`

```sh
cade ask --json --no-answer "o que li sobre sqlite?"
cade ask --json --no-answer --no-filters --from 2026-09-01 "migração do banco"
```

Recupera as evidências e para: `answer.text` vem vazio, `cited` é falso e `found` diz se há evidência. Cada item tem `excerpt`, o trecho do evento que casou (bytes `excerpt_start` a `excerpt_end` do texto dele); a evidência não confiável não o tem. O modelo de geração só é carregado quando a leitura da pergunta precisa dele; com `--no-filters`, nunca. Perguntas que listam eventos ou relatam tarefas respondem como só com `--json`. `--no-answer` sem `--json` é erro.

## Ingestão em segundo plano

Uma ingestão longa (a primeira, uma pasta com milhares de imagens) pode rodar por horas sem prender um terminal nem a máquina inteira:

```sh
cade ingest start all   # sai do terminal; continua depois de fechá-lo
cade ingest status      # etapa, progresso, ETA, caminho do log
cade ingest pause       # congela: sem uso de CPU nem GPU, modelos mantidos na memória
cade ingest resume      # continua uma pausada, ou roda de novo a última não concluída
cade ingest stop        # encerra e libera a memória; o que já foi gravado fica
```

- **Progresso:** a ingestão em andamento grava a etapa e a linha de progresso em `~/.local/state/cade/ingest-state.json` (ou em `$XDG_STATE_HOME`) cerca de uma vez por segundo; `status` lê de qualquer terminal, e o `cade doctor` mostra quando a última rodou e como terminou. Execuções em segundo plano escrevem a saída em `ingest.log`, na mesma pasta.
- **ETA:** a descrição de imagens e as fontes `file` e `git` mostram um ETA, pelo tempo dos itens recentes; `browser` e `teams` não conseguem contar os eventos antes e mostram a taxa.
- **Pausar ou parar:** `pause` congela o processo (SIGSTOP): ele não usa CPU nem GPU, mas os modelos ficam na memória (~2,5 GB de VRAM no padrão), e `resume` o continua na hora. `stop` o encerra (SIGTERM, como o Ctrl-C) e libera a memória; `resume` então roda de novo, pulando eventos gravados e imagens descritas sem usar os modelos, e continua de onde parou. No Windows, que não tem sinais (#54), `pause` suspende as threads do processo, `stop` deixa um pedido de parada que a ingestão vê em meio segundo e espera até 30 s ela terminar antes de encerrá-la à força, e `--gentle` usa o modo de segundo plano (prioridade baixa de CPU, I/O e memória); o estado fica em `%LOCALAPPDATA%\cade\state`.
- **Uma por vez:** enquanto uma ingestão está rodando ou pausada, iniciar outra (`cade ingest …` ou `start`) é recusado com o pid dela. Uma interrompida ou que falhou não bloqueia novas execuções, para que um timer nunca pare de ingerir por causa de uma falha antiga.

### Como os limites funcionam

`ingest start` e `ingest --gentle` aplicam `ingest.background`, em quatro camadas:

| Camada | Campo | O que limita | O que não limita |
|---|---|---|---|
| Threads | `threads` (2) | núcleos de CPU que o llama.cpp usa; os outros programas ficam com o resto | o trabalho na GPU |
| Camadas na GPU | `gpu_layers` (-1) | quanto de cada modelo roda na GPU: `0` deixa a GPU livre e roda na CPU | a carga da GPU enquanto trabalha |
| Descanso entre chamadas | `busy_percent` (50) | a parte do tempo em que os modelos trabalham: depois de cada embedding ou imagem, a execução espera em proporção ao tempo do trabalho (com 50, 2 s de trabalho, 2 s de descanso), então a carga média de CPU/GPU, o consumo e o calor acompanham essa parte | o pico de consumo durante cada trabalho |
| Prioridade | nenhum | CPU (nice 19) e disco (classe ociosa): qualquer outro programa vem antes | a GPU, que não tem prioridade entre processos |

O descanso é a única alavanca que o cade tem sobre a GPU. Com imagens, cada descrição é ~1,7 s de GPU numa RTX 3060, então com 50 % a GPU alterna ~1,7 s em potência máxima e ~1,7 s parada; o consumo médio cai mais ou menos à metade e a temperatura se estabiliza mais baixa, porque o cooler tem o tempo parado para compensar. Os embeddings levam milissegundos cada, curtos demais para esquentar.

**Um limite rígido de potência ou temperatura** é configurado na própria GPU, não pelo cade: precisa de root e vale para todos os programas que usam a GPU.

```sh
nvidia-smi -q -d POWER            # limite de potência padrão e mínimo
sudo nvidia-smi -pl 110           # limita a 110 W até reiniciar (a RTX 3060 vem com 170 W)
sudo nvidia-smi -lgc 300,1500     # ou limita o clock do núcleo (MHz)
sudo nvidia-smi -rgc              # desfaz o limite de clock
```

Limitar a potência custa pouca velocidade: perto do topo da faixa, a GPU perde muito menos desempenho que consumo. Junto com o `busy_percent`, isso mantém baixos tanto o pico quanto a média.

## Ingestão agendada

> **O Chrome apaga visitas com mais de ~90 dias e o cliente do Teams só guarda em cache o que você abriu — se você pular uma execução, essa janela fecha para sempre.**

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
Description=Executa cade ingest diariamente

[Timer]
OnCalendar=daily
Persistent=true

[Install]
WantedBy=timers.target
```

```sh
systemctl --user enable --now cade-ingest.timer
```

Ou com crontab:

```cron
0 8 * * * ~/.local/bin/cade ingest --gentle all
```

`--gentle` evita que uma execução agendada deixe lento o que você estiver fazendo na hora; tire-o para ingerir na velocidade máxima. Não use `ingest start` num timer: ele sai do terminal na hora, e o systemd tomaria a execução por concluída.
