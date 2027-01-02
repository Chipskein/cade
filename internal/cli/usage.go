package cli

// usageFor returns the help text in language.
func usageFor(language Language) string {
	return language.pick(usagePortuguese, usageEnglish)
}

const usagePortuguese = `cade — histórico pessoal local (git, browser, arquivos, teams)

Uso:
  cade [--config ARQUIVO] [--verbose] [--version] <comando> [argumentos]

Comandos:
  init                                  acha históricos, caches do Teams e repositórios,
                                        pergunta o que incluir e cria a configuração
  doctor                                confere modelos, FTS5, banco e caminhos, e diz
                                        o que corrigir (não altera o banco)
  ingest [--gentle] <fonte|all> [ALVO...]
                                        ingere uma fonte (git, browser, file, teams,
                                        whatsapp-backup ou um schema salvo);
                                        sem ALVO usa os alvos configurados; --gentle
                                        usa os limites de CPU/GPU de ingest.background
  ingest start <fonte|all> [ALVO...]    o mesmo em segundo plano, com esses limites;
                                        continua depois de fechar o terminal
  ingest status|pause|resume|stop       acompanha, pausa (modelos na memória),
                                        continua ou para a ingestão
  timeline [--source F] [--all-authors] [--json] DATA [DATA_FIM]
                                        eventos de um dia ou intervalo (DATA: AAAA-MM-DD,
                                        hoje, ontem); commits de outros autores só com
                                        --all-authors; --json: a referência de cada evento
  timeline --around UID [--window 2h]   o evento e o que aconteceu até 2h antes e depois
  ask [--source F] [--from D] [--to D] [--no-filters] [--json] PERGUNTA
                                        pergunta em linguagem natural (inclusive
                                        sobre tarefas: "quais tarefas finalizei?")
  ask --json --no-answer PERGUNTA       só as evidências, com o trecho de cada uma,
                                        sem gerar a resposta
  daemon start|status|stop              mantém os modelos carregados para o ask responder
                                        mais rápido (~2 GB de memória da GPU); encerra
                                        sozinho após daemon.idle_minutes sem perguntas
  daemon run                            o mesmo sem sair do terminal
  tasks [--all] [--json] [DATA] [FIM]   tarefas trabalhadas (links de tarefa); PR aberto
                                        significa visita à criação, sem saber aprovação/merge
  reindex                               recalcula os vetores com o modelo de embedding
                                        configurado (após trocar de modelo); retomável
  reindex --captions                    descreve de novo as imagens e os vídeos cuja
                                        descrição veio de outro modelo ou prompt;
                                        retomável
  reindex --transcripts                 transcreve de novo os áudios e os vídeos cuja
                                        transcrição veio de outro modelo ou versão;
                                        retomável
  compact                               devolve ao disco o espaço dos vetores apagados
                                        (sem recalcular embeddings); precisa de espaço
                                        livre para uma cópia dos vetores
  encrypt [--yes]                       cifra o banco com uma chave guardada no cofre
                                        do sistema (ou uma frase-senha) e mostra a
                                        chave de recuperação
  decrypt [--yes]                       volta o banco para texto puro e apaga a chave
  forget <fonte> | --uid UID            apaga eventos de uma fonte ou um evento;
                                        com --everywhere, a fonte sai também dos seus
                                        outros computadores e não volta;
  forget --match TEXTO [--source F]     localiza eventos; --yes confirma em scripts
                                        (também aceita --from D --to D);
                                        o que já saiu da fonte (ex.: cache do Teams
                                        expirado) não volta
  forget --person NOME                  apaga tudo sobre uma pessoa (o que ela mandou,
                                        menções, chats só com ela e o rosto dela, mas
                                        não as fotos), depois de listar
  forget --backups                      apaga as cópias do banco (antes de migrações),
                                        que ainda guardam o que foi esquecido
  export [--source F] [--from D --to D] tudo o que o cade guarda, em JSON Lines
                                        (um evento por linha, com os derivados);
                                        --person NOME: só o que é sobre ela
  sync ssh DESTINO                      junta o que este computador e outro seu guardam, nos
                                        dois sentidos, pelo ssh; envia as fontes de
                                        sync.sources; --remote-command CMD se o cade não
                                        está no PATH de lá; --full pede tudo de novo
  sync answer                           o lado que responde, chamado pelo ssh
  sync lan pair [ENDEREÇO]              pareia dois computadores da rede local: sem
                                        endereço, mostra um código; com, pede o código
  sync lan listen [--port N]            atende os pareados enquanto estiver aberto
  sync lan NOME [--at ENDEREÇO]         sincroniza com um pareado que esteja atendendo
  sync lan unpair NOME                  não deixa mais entrar um computador pareado
  sync pack ARQUIVO [--to NOME]         o mesmo num arquivo cifrado, para um computador que
                                        o ssh não alcança; --to manda só o que falta nele
  sync unpack ARQUIVO                   guarda o que veio num pacote
  sync key [--enter]                    mostra a chave dos pacotes, ou digita a do outro
  sync status                           seus outros computadores e a última troca
  sync embed                            calcula os vetores que não vieram na troca
  sync new-identity NOME                conserta um banco copiado do computador NOME
  faces                                 quantos rostos foram achados nas fotos e quantos
                                        têm nome (com sources.faces ligado)
  faces show FOTO                       os rostos de uma foto, numerados da esquerda
  faces name NOME FOTO[#N]              diz de quem é o rosto (N, se a foto tem vários)
  faces similar FOTO[#N]                os rostos mais parecidos com ele
  faces review [NOME]                   mostra rostos parecidos com os que têm nome, para
                                        você confirmar ou rejeitar um a um
  faces forget [--yes]                  apaga todos os rostos e nomes; as fotos ficam
  teams-schema DIR...                   estrutura (sem valores) de um IndexedDB
                                        do Chrome, p/ desenhar o ingestor do Teams
  schema-discover --name N [--force] [--print] DIR
                                        gera com o modelo local um schema para
                                        ingerir o armazenamento de um aplicativo
                                        no navegador (IndexedDB); --rollback
                                        --name N volta à revisão anterior;
                                        antes idb-discover, que continua valendo
  schema-check [--update [--rekey]] [N...]
                                        confere se os aplicativos ainda batem com
                                        os schemas; --update regenera o que mudou;
                                        --rekey aceita um schema que muda os UIDs e
                                        renomeia os eventos já indexados (com cópia);
                                        antes idb-check, que continua valendo
  version                               versão, commit, data e tipo de build (CPU/CUDA)
  help                                  mostra esta ajuda

Exemplos:
  cade ingest git ~/src/meu-projeto
  cade ingest browser ~/.mozilla/firefox/xyz.default/places.sqlite
  cade ingest all
  cade ingest start file
  cade timeline ontem
  cade timeline 2026-09-01 2026-09-07
  cade ask --source browser --from 2026-09-19 "o que pesquisei sobre sqlite?"

Flags de cada comando (antes ou depois dos argumentos): cade <comando> -h
`

const usageEnglish = `cade — local personal history (git, browser, files, teams)

Usage:
  cade [--config FILE] [--verbose] [--version] <command> [arguments]

Commands:
  init                                  finds histories, Teams caches and repositories,
                                        asks what to include and writes the config
  doctor                                checks models, FTS5, database and paths, and
                                        says what to fix (does not change the database)
  ingest [--gentle] <source|all> [TARGET...]
                                        ingests a source (git, browser, file, teams,
                                        whatsapp-backup or a saved schema);
                                        without TARGET uses the configured targets;
                                        --gentle uses the ingest.background CPU/GPU limits
  ingest start <source|all> [TARGET...] the same in the background, with those limits;
                                        keeps going after the terminal closes
  ingest status|pause|resume|stop       follows, pauses (models kept in memory),
                                        continues or stops the ingestion
  timeline [--source S] [--all-authors] [--json] DATE [END_DATE]
                                        events of a day or range (DATE: YYYY-MM-DD,
                                        hoje, ontem); other authors' commits only with
                                        --all-authors; --json: the reference of every event
  timeline --around UID [--window 2h]   the event and what happened up to 2h before and after
  ask [--source S] [--from D] [--to D] [--no-filters] [--json] QUESTION
                                        natural-language question, in English or
                                        Portuguese (also about tasks: "which tasks did I finish?")
  ask --json --no-answer QUESTION       the evidence only, each with its excerpt,
                                        without writing an answer
  daemon start|status|stop              keeps the models loaded so ask answers sooner
                                        (~2 GB of GPU memory); ends by itself after
                                        daemon.idle_minutes without questions
  daemon run                            the same without leaving the terminal
  tasks [--all] [--json] [DATE] [END]   tasks worked on (task links); PR opened means a
                                        visit to its creation page; approval/merge unknown
  reindex                               recomputes vectors with the configured
                                        embedding model (after changing it); resumable
  reindex --captions                    describes again the images and videos whose
                                        description another model or prompt wrote;
                                        resumable
  reindex --transcripts                 transcribes again the audios and videos whose
                                        transcript another model or version wrote;
                                        resumable
  compact                               returns the space of deleted vectors to the
                                        disk (no embedding recomputed); needs free
                                        space for a copy of the vectors
  encrypt [--yes]                       encrypts the database with a key kept in the
                                        system's vault (or a passphrase) and shows
                                        the recovery key
  decrypt [--yes]                       puts the database back in plain text and
                                        deletes the key
  forget <source> | --uid UID           deletes a source's events or one event;
                                        with --everywhere, the source also leaves your
                                        other computers, for good;
  forget --match TEXT [--source S]      finds events; --yes confirms in scripts
                                        (also accepts --from D --to D);
                                        what left the source (e.g. an expired Teams
                                        cache) does not come back
  forget --person NAME                  deletes everything about a person (what they
                                        sent, mentions, chats with only them and their face,
                                        but not the photos), after listing
  forget --backups                      deletes the database copies (before migrations),
                                        which still hold what was forgotten
  export [--source S] [--from D --to D] everything cade keeps, as JSON Lines
                                        (one event per line, with what was derived);
                                        --person NAME: only what is about them
  sync ssh DESTINATION                  joins what this computer and another of yours keep,
                                        both ways, through ssh; sends the sources of
                                        sync.sources; --remote-command CMD if cade is not
                                        in the PATH there; --full asks for everything again
  sync answer                           the side that answers, called by ssh
  sync lan pair [ADDRESS]               pairs two computers of the local network: without
                                        an address, shows a code; with one, asks for it
  sync lan listen [--port N]            answers the paired ones while it is open
  sync lan NAME [--at ADDRESS]          syncs with a paired one that is answering
  sync lan unpair NAME                  no longer lets a paired computer in
  sync pack FILE [--to NAME]            the same in an encrypted file, for a computer ssh
                                        does not reach; --to sends only what it lacks
  sync unpack FILE                      stores what came in a package
  sync key [--enter]                    shows the packages' key, or types the other's
  sync status                           your other computers and the last sync
  sync embed                            computes the vectors a sync did not bring
  sync new-identity NAME                repairs a database copied from the computer NAME
  faces                                 how many faces were found in the photos and how
                                        many have a name (with sources.faces on)
  faces show PHOTO                      the faces of a photo, numbered from the left
  faces name NAME PHOTO[#N]             says whose the face is (N, if the photo has several)
  faces similar PHOTO[#N]               the faces most like it
  faces review [NAME]                   shows faces like the named ones, for you to
                                        confirm or reject one by one
  faces forget [--yes]                  deletes every face and name; the photos stay
  teams-schema DIR...                   structure (no values) of a Chrome IndexedDB,
                                        to design the Teams ingestor
  schema-discover --name N [--force] [--print] DIR
                                        generates with the local model a schema to
                                        ingest an application's browser storage
                                        (IndexedDB); --rollback --name N restores
                                        the previous revision; formerly
                                        idb-discover, which still works
  schema-check [--update [--rekey]] [N...]
                                        checks the applications still match their
                                        schemas; --update regenerates what changed;
                                        --rekey accepts a schema that changes UIDs and
                                        renames indexed events (after a copy);
                                        formerly idb-check, which still works
  version                               version, commit, date and build type (CPU/CUDA)
  help                                  shows this help

Examples:
  cade ingest git ~/src/my-project
  cade ingest browser ~/.mozilla/firefox/xyz.default/places.sqlite
  cade ingest all
  cade ingest start file
  cade timeline ontem
  cade timeline 2026-09-01 2026-09-07
  cade ask --source browser --from 2026-09-19 "what did I search about sqlite?"

Labels follow the locale, or ui.language in the config; answers follow
the question's language. Flags of each command (before or after the
arguments): cade <command> -h
`
