<p align="center">
  <img src="../assets/cade2.png" alt="cade mascot: a Go gopher filing folders" width="200">
</p>

# cade — roadmap

O que falta, e em que ordem. A [v0.3.0](https://github.com/Chipskein/cade/releases/tag/v0.3.0), das [fases 33 a 40](#foco-da-v030), saiu em 2026-12-29, e a [v0.3.1](https://github.com/Chipskein/cade/releases/tag/v0.3.1) corrige um aviso falso do `cade doctor`. A v0.4.0, planejada nas [fases 41 a 44](#foco-da-v040), dá saída em JSON para agentes de IA. A [v0.2.1](https://github.com/Chipskein/cade/releases/tag/v0.2.1) saiu em 2026-10-11 e levou o cade ao FreeBSD, ao macOS e ao Windows ([fase 32](#fase-32--freebsd-macos-e-windows-v021)). A [v0.2.0](https://github.com/Chipskein/cade/releases/tag/v0.2.0) saiu no mesmo dia. A [v0.1.0](https://github.com/Chipskein/cade/releases/tag/v0.1.0) saiu em 2026-09-30; o que ela e a v0.0.0 entregaram, fase a fase (0 a 21) e com as medições, está no [CHANGELOG](../CHANGELOG.pt-BR.md), e os gráficos em [BENCHMARKS.pt-BR.md](BENCHMARKS.pt-BR.md). Qual componente chama qual está em [ARCHITECTURE.md](ARCHITECTURE.md). Os requisitos citados no código (`RF`, `RNF`, `CA`) estão em [USECASES.md](USECASES.md).

Cada fase é uma issue no GitHub, com as tasks e os arquivos de cada uma. Aqui fica a ordem, o porquê e o aceite resumido.

## Como cada entrega é feita

- Uma fase (ou parte dela) por vez. Cada task é um commit que passa no `go tool mage check` sozinho e muda no máximo 10 arquivos, contando testes e docs ([AGENTS.md](../AGENTS.md)).
- Cada entrega vem com testes (`go tool mage test`), a suíte (`go tool mage eval`) quando afeta busca ou plano, `go tool mage bench` quando afeta desempenho, e docs (README EN/PT, `docs/USECASES.md`, PRIVACY quando toca dados, CHANGELOG, e os diagramas de `docs/ARCHITECTURE.md` quando muda quem chama quem).
- Mudança de esquema é migração (`PRAGMA user_version`, com cópia quando reescreve dados), nunca `forget` + `ingest`: reimportar perde dados, porque o cache do Teams expira e o histórico do Chrome guarda só ~90 dias.
- Tudo continua local, sem rede em tempo de execução. Propostas que dependem de rede (por exemplo, consultar a API do GitHub para saber se um PR foi mergeado) ficam fora. A única exceção é o `cade sync` ([fase 39a](#fase-39a--vários-computadores)): entre computadores da própria pessoa, e só quando ela roda o comando.

## Foco da v0.2.0

A v0.1.0 cuidou do risco no uso real: privacidade, respostas honestas, custo da resposta e imagens. A v0.2.0 faz o `cade` entender **quem e o quê** aparece nos eventos, e não só o que aconteceu. Nesta ordem:

1. **Base medida:** gravar menos no disco (#51), benchmarks reproduzíveis (#14) e um plano de espaço (#40), para comparar o antes e o depois das tabelas novas.
2. **Regras de privacidade antes dos dados novos:** as entidades concentram dados pessoais (pessoas, mensagens), então as lacunas da LGPD e do GDPR são levantadas antes (#25). As três lacunas que o levantamento achou também entram: exportar tudo (#85), apagar e exportar por pessoa (#86) e as cópias de migração que guardam o que foi esquecido (#87).
3. **Entidades e relacionamentos:** entidades (#20), relações entre elas (#21), representações multimodais (#22) e a busca que usa tudo isso (#24).
4. **IndexedDB por schema:** indexar outras aplicações que usam IndexedDB sem escrever um coletor para cada uma (#19), e depois os outros armazenamentos do navegador pela mesma via (#73 a #80).

Rostos ficaram para a v0.3.0. macOS e Windows, planejados para ela, saíram antes, na v0.2.1, junto com o FreeBSD.

## Foco da v0.3.0

A v0.2.0 ensinou o `cade` a entender quem e o quê aparece nos eventos. A v0.3.0 o leva a **outros tipos de arquivo**: documentos, áudio, vídeo e rostos. Antes disso, protege o que já está guardado. Nesta ordem:

1. **Proteger antes de acrescentar:** decidir se o banco passa a ser cifrado (#57) antes de entrar mais dado sensível. O formato do arquivo muda numa migração, e é mais barato mudá-lo antes das tabelas novas.
2. **Fechar o que ficou aberto:** macOS e Windows numa máquina real e as medições do CI (#110).
3. **Fontes multimodais:** PDFs (#108), áudios pela transcrição (#59), vídeos pelos quadros e pela fala (#60) e rostos (#23). Todos usam as representações da [fase 28](#fase-28--representações-multimodais), vêm desligados por padrão e seguem as [regras para dados sensíveis e biométricos](../PRIVACY.pt-BR.md#regras-para-dados-sensíveis-e-biométricos).
4. **Custo da pergunta:** o modo daemon do `ask` (#109), medido no fim, com o `ask` como as fases anteriores o deixarem.
5. **Vários computadores:** juntar os dados da mesma pessoa (#124), com as migrações no mesmo lançamento das outras.

## Foco da v0.4.0

A v0.3.0 levou o `cade` a outros tipos de arquivo. A v0.4.0 o deixa **servir um agente de IA** (Claude Code, Codex): os mesmos dados, em JSON, com a referência de cada evento. Nesta ordem:

1. **Timeline em JSON** (#136), que traz o codificador compartilhado e o aviso na PRIVACY de que a saída entregue a um agente na nuvem sai da máquina.
2. **Tarefas em JSON** (#137).
3. **Evidências sem resposta** (#138): `ask --json --no-answer`, sem gerar texto com o modelo local.

Servidor MCP e fontes novas ficam fora.

## Situação

| Fase | Tema | Issue | Situação | Impacto | Esforço |
| ---- | ---- | ----- | -------- | ------- | ------- |
| 22 | [Transações em lote na ingestão](#fase-22--transações-em-lote-na-ingestão) | [#51](https://github.com/Chipskein/cade/issues/51) | feito | médio | baixo |
| 23 | [Benchmarks reproduzíveis](#fase-23--benchmarks-reproduzíveis) | [#14](https://github.com/Chipskein/cade/issues/14) | feito | médio | baixo |
| 24 | [Plano de espaço](#fase-24--plano-de-espaço) | [#40](https://github.com/Chipskein/cade/issues/40) | feito | médio | médio |
| 24a | [Compactar os vetores](#fase-24a--compactar-os-vetores) | [#65](https://github.com/Chipskein/cade/issues/65) | feito | médio | baixo |
| 24b | [Vetores em `int8`](#fase-24b--vetores-em-int8) | [#66](https://github.com/Chipskein/cade/issues/66) | feito | alto | médio |
| 24c | [Um vetor por texto](#fase-24c--um-vetor-por-texto) | [#67](https://github.com/Chipskein/cade/issues/67) | feito | médio | alto |
| 25 | [LGPD e GDPR](#fase-25--lgpd-e-gdpr) | [#25](https://github.com/Chipskein/cade/issues/25) | feito | alto | baixo |
| 26 | [Modelo de entidades](#fase-26--modelo-de-entidades) | [#20](https://github.com/Chipskein/cade/issues/20) | feito | alto | alto |
| 27 | [Relacionamentos](#fase-27--relacionamentos) | [#21](https://github.com/Chipskein/cade/issues/21) | feito | alto | médio |
| 28 | [Representações multimodais](#fase-28--representações-multimodais) | [#22](https://github.com/Chipskein/cade/issues/22) | feito | médio | médio |
| 29 | [Busca por entidades e relações](#fase-29--busca-por-entidades-e-relações) | [#24](https://github.com/Chipskein/cade/issues/24) | feito | alto | alto |
| 30 | [Schemas de IndexedDB via modelo local](#fase-30--schemas-de-indexeddb-via-modelo-local) | [#19](https://github.com/Chipskein/cade/issues/19) | feito | médio | alto |
| 30a | [Outras fontes do navegador](#fase-30a--outras-fontes-do-navegador) | [#73](https://github.com/Chipskein/cade/issues/73) a [#80](https://github.com/Chipskein/cade/issues/80) | feito | médio | alto |
| 25a | [Exportar os dados guardados](#fase-25a--exportar-os-dados-guardados) | [#85](https://github.com/Chipskein/cade/issues/85) | feito | alto | médio |
| 25b | [Apagar e exportar por pessoa](#fase-25b--apagar-e-exportar-por-pessoa) | [#86](https://github.com/Chipskein/cade/issues/86) | feito | alto | médio |
| 25c | [Cópias de migração com dados esquecidos](#fase-25c--cópias-de-migração-com-dados-esquecidos) | [#87](https://github.com/Chipskein/cade/issues/87) | feito | médio | baixo |
| 31 | [Empacotamento da v0.2.0](#fase-31--empacotamento-da-v020) | — | feito | pré-requisito do lançamento | baixo |
| 32 | [FreeBSD, macOS e Windows (v0.2.1)](#fase-32--freebsd-macos-e-windows-v021) | [#101](https://github.com/Chipskein/cade/issues/101), [#53](https://github.com/Chipskein/cade/issues/53), [#54](https://github.com/Chipskein/cade/issues/54) | feito | médio | alto |
| 33 | [Criptografia do banco](#fase-33--criptografia-do-banco) | [#57](https://github.com/Chipskein/cade/issues/57) | feito | alto | médio |
| 33a | [Banco cifrado (opt-in)](#fase-33a--banco-cifrado-opt-in) | [#111](https://github.com/Chipskein/cade/issues/111) | feito | alto | alto |
| 34 | [Pendências da v0.2.1 e do CI](#fase-34--pendências-da-v021-e-do-ci) | [#110](https://github.com/Chipskein/cade/issues/110) | parcial | médio | baixo |
| 35 | [Busca em PDFs](#fase-35--busca-em-pdfs) | [#108](https://github.com/Chipskein/cade/issues/108) | feito | alto | médio |
| 36 | [Busca em áudios pela transcrição](#fase-36--busca-em-áudios-pela-transcrição) | [#59](https://github.com/Chipskein/cade/issues/59) | feito | alto | alto |
| 37 | [Busca em vídeos pelos quadros e pela fala](#fase-37--busca-em-vídeos-pelos-quadros-e-pela-fala) | [#60](https://github.com/Chipskein/cade/issues/60) | feito | médio | alto |
| 38 | [Rostos](#fase-38--rostos) | [#23](https://github.com/Chipskein/cade/issues/23) | feito | médio | alto |
| 39 | [Modo daemon do `ask`](#fase-39--modo-daemon-do-ask) | [#109](https://github.com/Chipskein/cade/issues/109) | feito | médio | médio |
| 39a | [Vários computadores](#fase-39a--vários-computadores) | [#124](https://github.com/Chipskein/cade/issues/124) | feito | alto | alto |
| 40 | [Empacotamento da v0.3.0](#fase-40--empacotamento-da-v030) | — | feito | pré-requisito do lançamento | baixo |
| 41 | [Saída em JSON no `timeline`](#fase-41--saída-em-json-no-timeline) | [#136](https://github.com/Chipskein/cade/issues/136) | planejado | médio | baixo |
| 42 | [Saída em JSON no `tasks`](#fase-42--saída-em-json-no-tasks) | [#137](https://github.com/Chipskein/cade/issues/137) | planejado | baixo | baixo |
| 43 | [Evidências sem resposta no `ask`](#fase-43--evidências-sem-resposta-no-ask) | [#138](https://github.com/Chipskein/cade/issues/138) | planejado | alto | médio |
| 44 | [Empacotamento da v0.4.0](#fase-44--empacotamento-da-v040) | — | planejado | pré-requisito do lançamento | baixo |
| — | [A definir](#a-definir) | — | em aberto | — | — |

A tabela está na ordem sugerida. Na v0.2.0:
- **Lotes e benchmarks primeiro (22, 23):** as tabelas novas das fases 26 a 28 aumentam a escrita por evento, e o tamanho e o tempo delas só podem ser comparados com uma base medida e reproduzível.
- **Espaço logo depois (24):** mede o tamanho por tabela na base da fase 23 e decide quantização, compressão e deduplicação antes de as fases 26 a 28 criarem tabelas novas, que já nascem no formato escolhido.
- **Alavancas de espaço (24a a 24c):** as escolhidas na fase 24, da mais barata para a mais cara. A 24a não tem perda e não muda a busca. A 24b reescreve os vetores e precisa do `evalRetrieval`. A 24c muda o caminho da busca e pode esperar se a 24b já bastar; a fase 28 (#22, representações) é a primeira tabela nova que depende do formato dos vetores.
- **LGPD antes das entidades (25):** a fase 26 cria a entidade `Person`. As regras (o que guardar, como exportar, como o `forget` apaga) precisam existir antes de os dados existirem.
- **Entidades, relações, representações e busca (26 a 29):** cada uma depende da anterior. Cada uma começa pelos casos da suíte (`go tool mage eval`) que falham hoje; sem um caso que falhe, a fase espera. A fase 27 começa pelo passo barato de [Contexto temporal](#contexto-temporal-e-relações-entre-eventos) (`timeline --around`), para ver se ele já resolve parte dos casos.
- **IndexedDB (30) independente:** não depende das anteriores e pode correr em paralelo a qualquer uma a partir da 22. Fica no fim da tabela porque é a que menos muda o que já existe.
- **Outras fontes do navegador (30a) depois da 30:** a abstração (#73) vem antes dos leitores novos; as investigações não dependem de nada e podem correr a qualquer momento.
- **Lacunas da LGPD (25a a 25c) depois da busca:** a exportação (25a) inclui os derivados das fases 26 a 29 (entidades, relações, representações, nomes lidos do e-mail), então vem depois delas. O apagar e exportar por pessoa (25b) parte da entidade `Person` e usa a exportação da 25a. As cópias de migração (25c) não dependem de nada e podem correr a qualquer momento.
- **Empacotamento (31) por último.**

Na v0.3.0:
- **Criptografia primeiro (33, 33a):** a decisão foi cifrar, como opt-in. A conversão é só para quem ligar, então não bloqueia as fases seguintes, mas a abertura com chave (`inspect`, `doctor`, backups) precisa existir antes de as fases 35 a 38 guardarem documentos, transcrições e rostos.
- **Pendências logo depois (34):** são baratas, não dependem de nada e podem correr em paralelo, mas esperam alguém com um Mac ou um Windows de verdade.
- **PDFs antes de áudio (35):** usam a fonte de arquivos e a descrição de imagem da fase 19 para as páginas escaneadas, sem runtime novo. Também estreiam a citação com posição no arquivo ("p. 12"), que áudio e vídeo repetem com o instante.
- **Áudio antes de vídeo (36, 37):** o vídeo usa a transcrição do áudio para a trilha de fala.
- **Rostos por último entre as fontes (38):** é dado biométrico, precisa de outro runtime de inferência e de um modelo com licença compatível com a GPLv3.
- **Daemon no fim (39):** é independente e pode correr em paralelo. Fica no fim porque só dá para decidir se compensa medindo o `ask` como as fases anteriores o deixarem.
- **Vários computadores depois das fontes (39a):** o que viaja de um computador para outro inclui os derivados das fases 35 a 38, então o formato só fecha depois delas.
- **Empacotamento (40) por último.**

Na v0.4.0:
- **Timeline primeiro (41):** as fases 42 e 43 usam o codificador JSON que ela separa do `ask`.
- **Tarefas e evidências depois (42, 43):** são independentes uma da outra.
- **Empacotamento (44) por último.**

### Onde cada fase entra no código

Fases da v0.2.0, com os mesmos componentes dos diagramas de [ARCHITECTURE.md](ARCHITECTURE.md); em destaque, os que cada fase muda. As fases 23 a 25 são de medição e docs e não aparecem.

```mermaid
flowchart LR
    subgraph ingestao["cade ingest"]
        collectors["coletores<br/>git · browser · file · teams"]
        idbsource["coletor por schema<br/>IndexedDB (novo)"]
        pipeline["ingest.Pipeline<br/>lotes"]
        linker["entidades e relações<br/>dos eventos (novo)"]
    end

    subgraph banco["banco"]
        store["storage.EventStore<br/>sqlitestore"]
        entities["entities<br/>(novo)"]
        relationships["relationships<br/>(novo)"]
        representations["representations<br/>(novo)"]
    end

    subgraph consulta["cade ask"]
        planner["queryplan<br/>entidade, relação, modalidade"]
        answerer["rag.Answerer"]
    end

    subgraph descoberta["descoberta"]
        idbschema["idbschema<br/>+ modelo com GBNF"]
    end

    collectors --> pipeline
    idbsource --> pipeline
    idbschema -.->|schema salvo| idbsource
    pipeline --> linker --> entities
    linker --> relationships
    pipeline --> store
    pipeline --> representations
    planner --> answerer
    answerer --> relationships
    answerer --> store

    classDef f22 fill:#fde2e2,stroke:#c0392b
    classDef f26 fill:#fdebd0,stroke:#d35400
    classDef f27 fill:#fcf3cf,stroke:#b7950b
    classDef f28 fill:#d5f5e3,stroke:#1e8449
    classDef f29 fill:#d6eaf8,stroke:#2471a3
    classDef f30 fill:#e8daef,stroke:#7d3c98

    class pipeline,store f22
    class entities,linker f26
    class relationships f27
    class representations f28
    class planner,answerer f29
    class idbsource,idbschema f30
```

| Cor | Fase | Componente |
| --- | ---- | ---------- |
| vermelho | 22 | `ingest.Pipeline` grava em lotes; `sqlitestore` e o fake ganham a transação em lote |
| laranja | 26 | tabela `entities`, associação com eventos e a ligação feita na ingestão |
| amarelo | 27 | tabela `relationships`, consultas com vários saltos |
| verde | 28 | tabela `representations`, com as descrições de imagem da fase 19 migradas para ela |
| azul | 29 | `queryplan` (gramática, `guard`, regras) e `rag.Answerer` usando os candidatos do grafo |
| roxo | 30 | descoberta de schema com o modelo e o coletor genérico de IndexedDB |

---

## Fase 22 — Transações em lote na ingestão

**Issue:** [#51](https://github.com/Chipskein/cade/issues/51).

- **Problema:** cada evento é uma transação (`SaveEvent`, `UpdateEvent`). Na primeira ingestão de 3.620 eventos, o `cade` escreveu 485 MB no disco para um banco de 17 MB.
- **Mudança:** o `ingest.Pipeline` grava em transações de N eventos (N numa constante, escolhido medindo 50, 200 e 1.000). Uma interrupção perde no máximo o lote aberto, e a deduplicação (RF1.5) o recupera. Avaliar também `synchronous=NORMAL`. O `secure_delete=on` fica.
- **Aceite:** bytes escritos por evento caem, medidos em `/proc/PID/io` num banco em disco; o tempo da primeira ingestão não piora; interromper e rodar de novo dá os mesmos eventos (teste de regressão); `go tool mage eval` sem mudança.
- **Resultado** ([BENCHMARKS](BENCHMARKS.pt-BR.md#escrita-no-disco-na-ingestão-51)): lotes de 200 eventos (`eventsPerCommit`), gravados também depois de 2 s abertos (`batchMaxAge`). Na primeira ingestão de 2.287 eventos num SSD, 357 → 99 MB escritos (156 → 43 KB por evento), sem piorar o tempo (59 → 56 s). O `synchronous=NORMAL` já era o modo em uso (`go-sqlite3` com WAL).

---

## Fase 23 — Benchmarks reproduzíveis

**Issue:** [#14](https://github.com/Chipskein/cade/issues/14).

- **Problema:** o BENCHMARKS junta números de `bench/*.txt` e do CHANGELOG, com gráficos atualizados à mão, sem dizer com que comando, data e build cada um foi medido. Também existe só em português, sem o sufixo `.pt-BR`.
- **Mudança:** cada seção com o comando, a data, a máquina e o build; os números de hoje medidos de novo; seções sem comando reproduzível removidas ou marcadas como históricas; bytes escritos na ingestão (fase 22) incluídos; `BENCHMARKS.md` em inglês e `BENCHMARKS.pt-BR.md` em português.
- **Aceite:** todo número do BENCHMARKS pode ser reproduzido pelo comando ao lado dele; EN e PT com os links atualizados.
- **Resultado** ([BENCHMARKS](BENCHMARKS.pt-BR.md#máquina-e-builds)): cada seção com o comando, a data, o commit e o build; os números medidos de novo em 2026-09-30 (`f4e5379`), com a GPU a 120 W anotada; o que nenhum comando reproduz foi para [Histórico](BENCHMARKS.pt-BR.md#histórico); um glossário das métricas em linguagem simples; `BENCHMARKS.md` em inglês e `BENCHMARKS.pt-BR.md` em português.

---

## Fase 24 — Plano de espaço

**Issue:** [#40](https://github.com/Chipskein/cade/issues/40).

- **Problema:** o histórico cresce sem limite. Na base sintética são ~3,5 KB por evento; no banco real da fase 22, ~4,7 KB. Não se sabe em que tabela está o espaço.
- **Mudança:** medir o tamanho por tabela e índice (`events`, `chunks`, `chunks_fts`, vetores, `file_modifications`, `event_people`) com 1 mil, 10 mil e 100 mil eventos, e avaliar cada alavanca pelo espaço, pela busca (recall e MRR do `go tool mage evalRetrieval`) e pela ingestão: quantização dos vetores no sqlite-vec (`int8`, binário), compressão do texto, deduplicação, não duplicar a fonte (só viável para arquivos e git, em que a fonte continua lá) e estratégias diferentes para dados recentes e antigos.
- **Aceite:** a tabela de tamanho por tabela no BENCHMARKS; cada alavanca com o ganho e o custo; as escolhidas viram issues próprias, e as que couberem entram antes da fase 26.
- **Resultado** ([BENCHMARKS](BENCHMARKS.pt-BR.md#alavancas-de-espaço-40)):
  - Os vetores são 82% da base sintética e 79% do banco real (985 de 1.242 MB).
  - Três alavancas viraram fases: [24a](#fase-24a--compactar-os-vetores), [24b](#fase-24b--vetores-em-int8) e [24c](#fase-24c--um-vetor-por-texto). Juntas levam o banco real de ~1,24 GB para ~0,35 GB.
  - Ficaram de fora: comprimir o texto (−3%, e quebra os filtros SQL em `metadata`), guardar só a referência de `file`/`git` (−1%) e `bit` para dados antigos (perde um quarto do top-10).

---

## Fase 24a — Compactar os vetores

**Issue:** [#65](https://github.com/Chipskein/cade/issues/65).

- **Problema:** o vec0 não reaproveita as posições apagadas; no banco real, 89.270 de 335.872 (27%, ~262 MB) estão vazias.
- **Mudança:** reescrever `chunk_embeddings` só com os vetores vivos no fim do `reindex` e num comando explícito.
- **Aceite:** `ceil(vetores / 1024)` blocos depois de compactar; o mesmo top-k antes e depois.
- **Resultado** ([BENCHMARKS](BENCHMARKS.pt-BR.md#compactação-dos-vetores-65)): `cade compact`, sem gerar embedding, e `VACUUM` no fim do `reindex`. Numa cópia do banco real, 480 → 407 blocos (= ceil(415.963 / 1.024)) e 2.949,5 → 1.715,7 MB em 91 s, com as mesmas distâncias nas 54 consultas medidas. O `cade doctor` sugere compactar a partir de 20% de posições vazias.

---

## Fase 24b — Vetores em `int8`

**Issue:** [#66](https://github.com/Chipskein/cade/issues/66).

- **Problema:** cada vetor ocupa 3.072 bytes em `float32`.
- **Mudança:** `int8[768]` com cada vetor escalado pelo seu maior componente, numa migração com cópia. Nos vetores reais, mantém 99,4% do top-10 exato (a escala `unit` do sqlite-vec mantém 95,5%), com a mesma latência e 1/4 do espaço.
- **Aceite:** recall e MRR do `go tool mage evalRetrieval` iguais aos de hoje; `bytes/event` cai ~2,3 KB.
- **Resultado** ([BENCHMARKS](BENCHMARKS.pt-BR.md#vetores-em-int8-66)): migração 11, com cópia. Recall, MRR e rejeição iguais (1,00 / 0,87 / 1,00), e a calibração dos limiares também; `bytes/event` de 3.805 para 1.490 (−2,3 KB) em 100 mil eventos. Numa cópia do banco real, 1.799 → 837 MB em 28 s, 305 de 306 do top-6 mantidos e a busca sem filtro 25% mais rápida.

---

## Fase 24c — Um vetor por texto

**Issue:** [#67](https://github.com/Chipskein/cade/issues/67).

- **Problema:** 47% dos pedaços são de texto que outro evento já tem (uma página visitada várias vezes). O vetor é reaproveitado na ingestão, mas gravado de novo, e as cópias disputam o top-k.
- **Mudança:** pedaços, vetores e FTS5 por `content_hash`, com os eventos apontando para eles; os filtros de fonte e período (CA9.1) ganham outro desenho.
- **Aceite:** um pedaço por texto distinto; recall e MRR iguais ou melhores; filtros e `forget` com o mesmo resultado de hoje.
- **Resultado** ([BENCHMARKS](BENCHMARKS.pt-BR.md#um-conjunto-de-pedaços-por-texto-67)): migrações 12 (hash e caminho indexados por evento), 13 (primeira e última data por vetor) e 14 (pedaços por texto), com cópia. O filtro de período vai no vec0 como intervalo de datas e os eventos decidem: exato e o mais rápido dos três desenhos medidos. Recall, MRR e rejeição iguais (1,00 / 0,87 / 1,00). Numa cópia do banco real, 415.963 → 295.350 pedaços e vetores (um conjunto por texto), 837,5 → 767,4 MB em 53 s, e a busca 19–29% mais rápida; a chave do texto em `chunks` custa +30,5 MB.

---

## Fase 25 — LGPD e GDPR

**Issue:** [#25](https://github.com/Chipskein/cade/issues/25).

- **Problema:** muito já existe (tudo local, PRIVACY, `forget` por fonte, UID, texto e período, `secure_delete`, banco só do dono), mas ninguém comparou isso com a LGPD e o GDPR. Falta, por exemplo, exportar os dados de uma pessoa ou de uma fonte.
- **Mudança:** tabela "requisito → como o `cade` atende → lacuna" no PRIVACY (EN e PT), sem amarrar o `cade` a uma lei. Cada lacuna vira uma issue. As regras para a entidade `Person` (fase 26) e para dados biométricos (rostos, v0.3.0) ficam definidas aqui.
- **Aceite:** a tabela no PRIVACY; uma issue por lacuna; as regras para `Person` definidas antes da fase 26 começar.
- **Resultado** ([PRIVACY](../PRIVACY.pt-BR.md#dados-pessoais-e-leis-de-privacidade)): os dados pessoais por fonte (seus e de outras pessoas, e onde pode haver dado sensível), a tabela de requisitos e lacunas e cinco regras para dados sensíveis e biométricos, que valem para a fase 26 e para a #23: opt-in por tipo, nada sensível deduzido, biometria numa tabela à parte e só comparada com os seus arquivos, derivados apagados com o evento, e exportação com os derivados. Três lacunas viraram issues, depois puxadas para a v0.2.0 como fases 25a a 25c: exportação ([#85](https://github.com/Chipskein/cade/issues/85)), apagar e exportar por pessoa ([#86](https://github.com/Chipskein/cade/issues/86)) e as cópias de migração que guardam o que foi esquecido ([#87](https://github.com/Chipskein/cade/issues/87)); a criptografia continua na #57.

---

## Fase 26 — Modelo de entidades

**Issue:** [#20](https://github.com/Chipskein/cade/issues/20).

- **Problema:** o `cade` guarda eventos, mas não os objetos que aparecem em vários deles (pessoa, arquivo, imagem, repositório, mensagem, URL).
- **O que já existe:** `event_people` (pessoas por evento, com as grafias juntadas por `listing.NameKey`), um evento por arquivo com as versões em `file_modifications`, e as descrições de imagem reaproveitadas pelo hash.
- **Mudança:** tabela `entities` com identificador estável, tipo numa enumeração e metadata livre por tipo, e a associação com os eventos. `Person` e `File` são preenchidas a partir do que já existe, numa migração com backup. O `forget` apaga as associações e as entidades que ficarem sem evento.
- **Aceite:** os casos da suíte que motivaram a fase passam; a migração tem teste; `go tool mage eval` não piora nos casos existentes.
- **Resultado** ([CHANGELOG](../CHANGELOG.pt-BR.md#entidades-20)): `entities` e `event_entities`, derivadas no store por `entity.RefsOf` (coletores intocados); `Person` pela chave de nome, `File` pelo caminho; `event_people`, `file_modifications` e as descrições convivem com elas. O `forget` apaga as órfãs. A migração 15 levou 6,8 s em 269.999 eventos (+15,9 MB). O caso que motivou a fase (a mesma pessoa como "Fernanda Rocha" e "F. Rocha") ficou na suíte com `pending_issue` para a #24: os nomes sozinhos não juntam as duas grafias, e juntar por e-mail ou id pede opt-in (regra 1 do PRIVACY).

---

## Fase 27 — Relacionamentos

**Issue:** [#21](https://github.com/Chipskein/cade/issues/21).

- **Antes:** o passo barato de [Contexto temporal](#contexto-temporal-e-relações-entre-eventos) (`cade timeline --around UID` e os vizinhos no tempo no `ask`), sem tabela nova. Só os casos que continuarem falhando justificam o grafo.
- **Mudança:** tabela `relationships` (origem, relação, destino, confiança, evento de onde saiu), com os tipos numa enumeração, restrição contra duplicatas e consultas com vários saltos por CTE recursiva. Os coletores gravam as relações que já sabem (quem enviou a mensagem, arquivo citado num commit). O `forget` de um evento apaga as relações derivadas dele.
- **Aceite:** os casos da suíte passam; nenhum banco de grafos externo; `go tool mage eval` não piora.
- **Resultado** ([CHANGELOG](../CHANGELOG.pt-BR.md#relacionamentos-e-vizinhos-no-tempo-21)): o passo barato veio antes. `timeline --around` e os vizinhos no tempo no `ask` resolveram "o que eu estava lendo quando corrigi o webhook?" sem tabela nova. "quem mais mexeu no arquivo que o Rui alterou?" continuou falhando e justificou o grafo: `relationships` (autor `changed` arquivo, derivada no store por `entity.RelationsOf`, sem mudar os coletores), consultas de entrada e saída e até 3 saltos por CTE recursiva. O caso passa para a #24, porque o `ask` ainda não usa o grafo. A migração 16 levou 20,5 s em 269.999 eventos (+24,6 MB).

---

## Fase 28 — Representações multimodais

**Issue:** [#22](https://github.com/Chipskein/cade/issues/22).

- **Problema:** a descrição de imagem (fase 19) fica na metadata do evento. OCR, embeddings visuais e outras representações futuras não teriam onde ficar sem se acoplar à imagem.
- **Mudança:** tabela `representations` (modalidade, tipo, modelo, conteúdo, vetor no `sqlite-vec`). As descrições existentes migram para ela, e o `reindex --captions` passa a gravar lá. O `forget` apaga as representações derivadas.
- **Aceite:** a migração tem teste e `go tool mage evalCaptions` não muda; o tamanho do banco e o tempo do `ask`, antes e depois, no BENCHMARKS.
- **Resultado** ([CHANGELOG](../CHANGELOG.pt-BR.md#representações-22)): `representations` por entidade (modalidade, tipo, modelo, revisão, conteúdo) e `representation_vectors` no sqlite-vec. A descrição e o texto visível de uma imagem são representações da entidade `Image` (SHA-256) e saíram da metadata; o texto do evento continua com a descrição, então a busca não muda. O store grava e lê a camada nova, então a ingestão e o `reindex --captions` não mudaram. `evalCaptions` igual; banco compactado igual (804,87 → 804,85 MB); o `ask` a frio dentro do ruído de uma execução. Os números ficaram no CHANGELOG, não no BENCHMARKS: o `ask` não lê a tabela nova, e o tempo medido é de uma execução só. Nada grava vetores ainda.

---

## Fase 29 — Busca por entidades e relações

**Issue:** [#24](https://github.com/Chipskein/cade/issues/24).

- **Problema:** perguntas como "documentos do projeto X que o João enviou" ou "imagens que o Pedro me mandou" dependem de quem enviou, do que está ligado a quê e da modalidade, não só da semelhança.
- **Mudança:** o `queryplan` ganha entidade, relação e modalidade (gramática GBNF, `guard`, regras); o `ask` usa o grafo para restringir ou ampliar os candidatos e depois aplica a busca híbrida de hoje. Perguntas sem relacionamento seguem o caminho atual. Pessoa entra como remetente ou citada; reconhecer pelo rosto fica para a v0.3.0.
- **Aceite:** casos novos nas suítes de plano e de recuperação (entidade + imagem, pessoa + imagem, pessoa + remetente + imagem, entidade + texto + relacionamento); `go tool mage eval` não piora nos casos existentes; os resultados mantêm a proveniência até o conteúdo original.
- **Resultado** ([CHANGELOG](../CHANGELOG.pt-BR.md#busca-por-entidades-relações-e-modalidade-24)): o plano lê `entidades`, `modalidade` e `relacionadas`, e o guard só os mantém quando a pergunta os sustenta. O store seleciona por eles (`storage.GraphFilter`, em SQL e com referência em memória), e o `ask` amplia pelas relações a partir das pessoas, com um resultado por imagem. As imagens do Teams passaram a ser descritas a partir do cache HTTP do navegador, e as fotos do WhatsApp se ligam ao arquivo de mesmo nome (migração 19). O `ingest.names_from_email` (opt-in) junta "F. Rocha" a Fernanda. Os quatro casos pendentes para a #24 passam. A suíte de recuperação foi de 35 para 43 casos, com recall 1,00, MRR 0,84 → 0,83 e rejeição 1,00; a de plano, de 155 para 165, acima dos pisos. Pelo rosto, fica para a #23.

---

## Fase 30 — Schemas de IndexedDB via modelo local

**Issue:** [#19](https://github.com/Chipskein/cade/issues/19).

- **Problema:** cada aplicação com IndexedDB precisa de um coletor em código; só existe o do Teams. O `cade teams-schema` já resume a estrutura sem valores, mas o mapeamento para eventos é escrito à mão.
- **Mudança:** o modelo local atua como tradutor. Ele recebe o resumo do `idbschema` e poucas amostras e preenche um mapeamento declarativo para o evento do `cade`, com a saída restrita por gramática GBNF. O mapeamento é gerado uma vez por aplicação, salvo fora do código e editável. A indexação usa o schema salvo sem rodar o modelo. O decodificador do Chromium (`indexeddb`, `v8value`) não muda; um leitor do Firefox é acrescentado.
- **Aceite:** o schema do Teams produz os mesmos UID, hora, remetente e texto do `teamssource` de hoje (teste; o título e o tipo da conversa podem divergir); uma segunda aplicação é indexada sem código específico; o PRIVACY diz o que o modelo vê na descoberta.
- **Resultado:** `cade idb-discover`, `cade idb-check [--update] [--rekey]` e uma fonte do `ingest` por schema salvo, com leitor de IndexedDB do Firefox e do Floorp (`firefoxidb`, `smclone`). Com o Qwen3.5-2B na GPU (120 W), o rascunho do Teams sai em 6,4 s e acerta store, ids, remetente com lookup, texto e hora; o do WhatsApp Web, em 10,5 s, erra os campos que a cifragem confunde. Os dois foram revisados à mão (`testdata/idb-schemas/`). O do Teams bate com o `teamssource` em 3 mensagens reais e 5 de borda. O WhatsApp Web, cujo texto é cifrado, entra só por metadados: 9.633 mensagens numa cópia da base real, 85% com nome. A linguagem cresceu com casos reais: `required` (o Teams descarta corpo só de tags), `split`, `key_field` e `values` (chaves compostas do WhatsApp). Pendente: filtros de pessoa e direção do `ask` para fontes além do Teams.
- **Continuações:** viraram issues próprias, sub-issues da #19, na [fase 30a](#fase-30a--outras-fontes-do-navegador).

---

## Fase 30a — Outras fontes do navegador

**Issues:** [#73](https://github.com/Chipskein/cade/issues/73) a [#80](https://github.com/Chipskein/cade/issues/80), sub-issues da #19.

- **Problema:** a fase 30 só lê IndexedDB. As mensagens de outros apps ficam em outros armazenamentos do navegador (o Discord só no cache HTTP), e o texto do WhatsApp Web é cifrado.
- **Mudança:** separar de onde vêm os registros (IndexedDB, localStorage, OPFS, cache HTTP, Cache API, cookies) de como eles viram mensagem; o IndexedDB vira a primeira implementação e os outros armazenamentos entram como leitores da mesma interface, com o mesmo schema, a mesma descoberta e o mesmo `schema-check`.
- **Aceite:** os schemas da fase 30 continuam funcionando sem edição; cada leitor lê só as origens configuradas; o PRIVACY diz o que cada um lê.
- **Resultado:** o `webstore` separa de onde vêm os registros de como viram mensagem, com leitores de IndexedDB, localStorage, OPFS, cache HTTP e Cache API, no Chromium e no Firefox, cada um só nas origens e URLs configuradas. O WhatsApp do Android entra pelo `msgstore.db` decifrado pelo usuário, e os caminhos `^` leem mensagens aninhadas (ChatGPT). Cookies e sessionStorage ficaram de fora por decisão, e as investigações #79 e #80 fecharam sem código.

| Issue | Tema | Observação |
| ----- | ---- | ---------- |
| [#73](https://github.com/Chipskein/cade/issues/73) | Abstração das fontes de mensagens do navegador | **feito:** pacote `webstore` (registro e leitor por armazenamento, IndexedDB do Chromium e do Firefox como primeiros leitores), schema versão 2 com `records.kind` e `namespace_prefix`/`container` (a versão 1 continua lida), `schema-discover` e `schema-check` com `idb-*` como alias |
| [#74](https://github.com/Chipskein/cade/issues/74) | localStorage e OPFS | **feito:** leitores do localStorage e do OPFS do Chromium/Electron e do Firefox/Floorp, só as origens de `sources.storage_origins`; o levantamento só achou mensagens nos rascunhos do ChatGPT (schema revisado); SQLite no OPFS fica para outra issue |
| [#75](https://github.com/Chipskein/cade/issues/75) | Cache HTTP e Cache API (Discord) | **feito:** leitores do cache HTTP e da Cache API do Chromium/Electron e do Firefox/Floorp, só as URLs de `sources.request_cache_urls`, schema revisado do Discord (90 de 99 mensagens do cache do app desktop) |
| [#76](https://github.com/Chipskein/cade/issues/76) | sessionStorage e cookies | **feito:** decisão de não ler nenhum dos dois ([abaixo](#decisão-sessionstorage-e-cookies-76)) |
| [#77](https://github.com/Chipskein/cade/issues/77) | Importar o banco do WhatsApp do Android | **feito:** `cade ingest whatsapp-backup` lê o `msgstore.db` já decifrado pelo usuário (o cade não decifra) e casa pelo id da mensagem: num banco real, 9.276 mensagens do Web ganharam o evento completo (8.357 com texto) e 128.254 entraram novas, com o id que o Web daria; o `.txt` exportado ficou de fora por não ter ids |
| [#78](https://github.com/Chipskein/cade/issues/78) | Caminhos `^.` para mensagens aninhadas (ChatGPT) | **feito:** caminhos `^` leem o registro que contém o item (só com `each`), a descoberta os oferece, schema revisado do ChatGPT (918 de 1.050 mensagens do cache do Chrome, com a hora e o título da conversa) |
| [#79](https://github.com/Chipskein/cade/issues/79) | Textos cifrados pelos apps | **descartada** depois do levantamento (o resumo está num comentário da issue): decifrar fica fora |
| [#80](https://github.com/Chipskein/cade/issues/80) | Buscar mensagens no servidor do app | **fechada sem implementação** e sem a decisão escrita na issue; buscar no servidor continua fora, pelo princípio de não usar rede em tempo de execução |

### Decisão: sessionStorage e cookies (#76)

**O `cade` não lê cookies nem sessionStorage, e nenhum dos dois entra na descoberta.** O levantamento de 2026-10-03, nesta máquina (Floorp, Chrome e Discord desktop), olhou só nomes, hosts e tamanhos, nunca valores:

- **Cookies sem mensagens.** O Floorp tem 1.964 cookies de 693 hosts em `cookies.sqlite`, em texto puro; o Chrome, 2.412 de 610 hosts em `Cookies`, todos cifrados (`v10`/`v11`, com a chave no keyring); o Discord, 7 cookies vazios do Cloudflare. Os 63 hosts com valores que parecem frase guardam consentimento (`OptanonConsent`), proteção contra robôs (`_abck`, `bm_*`) e rastreio de campanha. O resto são identificadores e credenciais (`session-token`, `jwt_token`, `SID`, `__Secure-*-BearerToken`). No Chromium, ler o conteúdo exigiria decifrar com a chave do keyring, o mesmo que tirar as senhas de sessão do navegador.
- **sessionStorage sem mensagens e passageiro.** O Firefox e o Floorp só o gravam em `sessionstore-backups/recovery.jsonlz4`, para restaurar as abas abertas: com o Floorp aberto, uma origem (GitHub, 8 itens de estado da tela) e nenhum formulário. O mesmo arquivo traz 1.079 cookies de sessão em texto puro, então lê-lo é tocar em credenciais. No Chromium, `Session Storage/` estava vazio no Chrome e com um mapa vazio no Discord. A especificação apaga o sessionStorage ao fechar a aba, então o que estiver ali some antes do próximo `ingest`; o que um app de mensagens quer manter vai para o IndexedDB ou o localStorage, que o `cade` já lê.
- **Risco sem ganho.** Não há uma regra que separe token de conteúdo pelo nome ou pelo formato; o mascaramento do `ingest.redact` reconhece formatos conhecidos, não todos. Sem mensagens para ganhar, não existe filtro aceitável.

Sem issue de implementação. Se um app passar a guardar mensagens ali, a issue nova começa por esse app e tem a regra de nunca indexar nem mostrar ao modelo um cookie ou o `recovery.jsonlz4` inteiro. Usar cookies para se autenticar no servidor do app é a #80.

---

## Fase 25a — Exportar os dados guardados

**Issue:** [#85](https://github.com/Chipskein/cade/issues/85).

- **Problema:** não há como tirar do `cade` uma cópia completa e legível por máquina do que ele guarda. O `ask --json` devolve no máximo `top_k` eventos, e o `timeline` imprime texto. É a lacuna de acesso e portabilidade da fase 25.
- **Mudança:** `cade export [--source F] [--from D --to D]` escreve JSON Lines no stdout, um evento por linha: UID, fonte, hora, texto, metadados e os derivados (pessoas do `event_people`, entidades, relações e representações; sem vetores). Só leitura, sem rede.
- **Aceite:** sem filtros, devolve todos os eventos do banco (teste com o fake e com o SQLite); filtros de fonte e período iguais aos do `forget --match`; a linha "Acesso e portabilidade" do PRIVACY aponta para o comando.
- **Resultado** ([CHANGELOG](../CHANGELOG.pt-BR.md#exportação-85)): `cade export` escreve um evento por linha, com pessoas, entidades, relações que o evento afirma e representações, sem vetores, lendo o histórico de 500 em 500 (`storage.EventPager`, pelo id da linha). Os filtros são os do `forget --match`, numa função só, e uma fonte desconhecida dá erro. Num banco com os 306 commits deste repositório, exportar um dia deu 10 linhas.

---

## Fase 25b — Apagar e exportar por pessoa

**Issue:** [#86](https://github.com/Chipskein/cade/issues/86).

- **Problema:** o `forget` apaga por fonte, UID, texto e período, mas nada apaga ou exporta tudo sobre uma pessoa. Se alguém que aparece nas suas mensagens pede para sair, o `forget --match` por texto não acha as grafias que a `listing.NameKey` junta. É a lacuna de eliminação e acesso por titular da fase 25.
- **Mudança:** `cade forget --person NOME` (com revisão e `--yes`, como o `--match`) e `cade export --person NOME`, a partir da entidade `Person` e do `event_people`, com a mesma chave de nome e, quando ligado, o nome lido do e-mail (#24). O `forget` apaga a entidade que fica sem evento (regra 4 do PRIVACY).
- **Aceite:** `forget --person` acha as grafias juntadas e mostra a lista antes de apagar; nada do nome sobra no banco depois (teste: `event_people`, entidades, texto, pedaços, FTS).
- **Resultado** ([CHANGELOG](../CHANGELOG.pt-BR.md#apagar-e-exportar-por-pessoa-86)): o `storage.PersonIndex` acha os nomes completos que um nome casa e os eventos de uma pessoa: o que ela mandou ou escreveu (com o nome lido do e-mail), as @menções ao primeiro nome e as conversas só com ela, pelos dados e não pelo título (toda mensagem que o usuário não mandou é dela). Grupos ficam, por escolha do usuário. "Ana" com duas Anas para e lista as duas. Uma @menção só tem o primeiro nome, então conta para todas as pessoas com ele; a lista mostra antes de apagar.

---

## Fase 25c — Cópias de migração com dados esquecidos

**Issue:** [#87](https://github.com/Chipskein/cade/issues/87).

- **Problema:** as migrações com cópia (`cade.db.before-v*`) e o `schema-check --rekey` (`cade.db.before-rekey-*`) guardam o banco inteiro, e o `forget` não toca nelas. O que foi esquecido continua no disco até o usuário apagar as cópias à mão; o PRIVACY só avisa.
- **Mudança:** o `forget` termina listando as cópias que existem, com data e tamanho; o `cade doctor` as mostra e diz há quanto tempo existem; uma forma explícita de apagá-las (por exemplo `cade forget --backups`, com confirmação), sem apagar nada sozinho.
- **Aceite:** com cópias presentes, o `forget` as lista, e sem cópias não diz nada; apagar as cópias pede confirmação e nunca toca no `cade.db`.
- **Resultado** ([CHANGELOG](../CHANGELOG.pt-BR.md#cópias-do-banco-que-guardam-dados-esquecidos-87)): todo `forget` termina listando as cópias com data e tamanho; `forget --backups` as apaga depois de confirmar, nunca o banco; o `doctor` mostra quantas, desde quando e de que tamanho, sem contar como aviso. Os nomes das cópias ficaram num lugar só (`dbcopy`), usado pelo store. Com as fases 25a a 25c, as três lacunas de eliminação e acesso da fase 25 estão fechadas.

---

## Fase 31 — Empacotamento da v0.2.0

O processo da v0.1.0 continua:

1. Trocar o cabeçalho do topo do CHANGELOG (EN/PT) pela versão e data, e escrever `docs/release-notes/v0.2.0.md`, avisando: as migrações com cópia (entidades e representações), o que muda no `ask --json` se a fase 29 mudar, e como gerar e editar um schema de IndexedDB.
2. Conferir os [critérios de release](#critérios-de-release).
3. Levar o `dev` para o `master` por PR com merge commit e criar a tag lá: `git tag v0.2.0 origin/master && git push origin v0.2.0`. O workflow testa, gera o binário e publica o release; uma tag fora do `master` falha sem publicar.

**Resultado:** a v0.2.0 saiu em 2026-10-11 (PRs #99 e #100, tag no `master`).

## Fase 32 — FreeBSD, macOS e Windows (v0.2.1)

- **Problema:** o cade só rodava no Linux. O laptop do mantenedor é FreeBSD, e ninguém no projeto tem Mac ou Windows.
- **Mudança:** a base comum (nome do arquivo de release, flags de link e raízes de navegador por sistema) veio com o FreeBSD (#101). Em seguida vieram o macOS com Metal (#53) e o Windows com MinGW (#54). Os detalhes estão no CHANGELOG.
- **Validação:**
  - **FreeBSD:** no laptop, sem CI.
  - **macOS e Windows:** nos jobs `macos` (runner `macos-15`; `macos-14` até o GitHub o retirar) e `windows` (`windows-latest`), que são obrigatórios. O Windows também roda como binário compilado de forma cruzada no wine.
- **Resultado:**
  - **FreeBSD:** a suíte de busca em CPU dá o mesmo que no Linux.
  - **macOS:** usa CPU por padrão, porque o Metal gerou lixo nos Macs virtuais.
  - **Windows:** o CI achou um bug que o wine escondia, o `LOCK` do LevelDB travado pelo navegador. Ele foi corrigido.
  - **Arquivos:** os de macOS e Windows saem como experimentais. Os critérios de uso real numa máquina de verdade ficaram sem verificar quando a #53 e a #54 fecharam.

---

## Fase 33 — Criptografia do banco

**Issue:** [#57](https://github.com/Chipskein/cade/issues/57).

- **Problema:** hoje o banco é protegido só pelas permissões (`600`) e pela recomendação de criptografia de disco no PRIVACY. Além do arquivo principal, os dados ficam no WAL e nas cópias de migração. Não se sabe se isso basta.
- **Mudança:** investigação sem código no repositório. Um protótipo fora dele compara o SQLite3 Multiple Ciphers e o SQLCipher com o build atual: sqlite-vec, FTS5 e migrações funcionando; se o WAL e o `VACUUM INTO` das cópias saem cifrados; como converter um banco existente; e o custo nos benchmarks de storage. A pesquisa cobre a ameaça (o que a criptografia do banco cobre que o disco cifrado e as permissões não cobrem), onde guardar a chave sem rede em cada sistema (inclusive no timer do systemd, sem sessão gráfica) e a licença.
- **Aceite:** dados e ameaças no PRIVACY (EN e PT), cada pergunta da issue respondida com a medição, e a decisão registrada aqui. Se a decisão for cifrar, a implementação vira uma issue nova e uma fase depois desta.
- **Resultado** ([medições na #57](https://github.com/Chipskein/cade/issues/57#issuecomment-6156058529), [PRIVACY](../PRIVACY.pt-BR.md#criptografia)): cifrar como opt-in, com o SQLite3 Multiple Ciphers (MIT, sem OpenSSL), na [fase 33a](#fase-33a--banco-cifrado-opt-in).
  - **Testes e cópias:** os dois candidatos passaram nos 168 testes do storage com a chave. O WAL e as cópias do `VACUUM INTO` saem cifrados.
  - **Conversão:** uma cópia de 808 MB do banco real foi convertida em 3,5–7,4 s, com +1,4% de espaço (+2,4% no SQLCipher).
  - **Custo:** decifrar cada página lida, de 2 a 10 vezes nas consultas com 100 mil eventos e o cache de 2 MB; com o cache de 256 MB e quente, nada no sqlite3mc. Como cada `ask` começa frio, o custo é uns 10% por pergunta.
  - **Chave:** o `systemd-creds --user` funciona sem sessão gráfica, inclusive no timer.
  - **Por que opt-in:** a criptografia de disco continua sendo a proteção principal, e perder a chave perde dados que as fontes já expiraram.

## Fase 33a — Banco cifrado (opt-in)

**Issue:** [#111](https://github.com/Chipskein/cade/issues/111).

- **Problema:** o banco, o WAL e as cópias de migração ficam em texto puro. Um backup ou uma sincronização do `$HOME` os leva para fora da máquina legíveis.
- **Mudança:**
  - O amalgamation do sqlite3mc entra no lugar do da SQLite no go-sqlite3. Sem chave, ele se comporta igual, então os leitores de outros arquivos SQLite não mudam.
  - Provedores de chave por sistema, atrás de uma interface do projeto: `systemd-creds`, Keychain, DPAPI e frase-senha.
  - `cade encrypt` e `cade decrypt`, com backup e chave de recuperação.
  - Um `cache_size` maior compensa a decifragem.
- **Aceite:** sem `cade encrypt`, tudo igual a hoje. Depois dele, nenhum texto legível no banco, no WAL e nas cópias novas, e `ask`, `ingest` (inclusive pelo timer), `forget`, `doctor` e `export` funcionando. O custo frio e quente no BENCHMARKS. CI verde no Linux, macOS e Windows.
- **Resultado** ([BENCHMARKS](BENCHMARKS.pt-BR.md#banco-cifrado-111)): entregue no PR [#113](https://github.com/Chipskein/cade/pull/113). Um `ask` frio com 100 mil eventos custa 0,3 s a mais, e o `systemd-creds` soma 0,8 s por comando. O `go tool mage eval` não rodou naquele PR; passou depois, nas fases 35 e 36.
- **Pendente:** conferir o Keychain num Mac de verdade e a DPAPI num Windows de verdade; hoje os cobrem um fake e o wine.

## Fase 34 — Pendências da v0.2.1 e do CI

**Issue:** [#110](https://github.com/Chipskein/cade/issues/110).

- **Problema:** o macOS (#53) e o Windows (#54) foram validados só nos runners do GitHub. Os critérios de uso real ficaram sem verificar, e o Metal gerou lixo num Mac virtual. Do CI da fase 10 (v0.0.0), faltam o tempo com o cache quente, um PR quebrado ficando vermelho e quanto o `eval.yml` leva em CPU.
- **Mudança:** medir o CI e registrar em `docs/DEVELOPMENT.md`. Rodar os critérios da #53 e da #54 numa máquina de verdade, se alguém com um Mac ou um Windows puder. No Mac, se o Metal funcionar, voltar o padrão para a GPU.
- **Aceite:** as medições do CI em EN e PT. Os critérios das duas plataformas verificados, ou a pendência registrada aqui com o motivo.
- **Resultado:** a issue fechou em 2026-11-14 sem nenhuma entrega. Os três registros do CI foram tirados depois das execuções que já existiam ([DEVELOPMENT](DEVELOPMENT.pt-BR.md#ci)).
- **Pendente, por falta de máquina:** os critérios de uso real da #53 e da #54 e o Metal num Mac de verdade. Os arquivos dos dois sistemas continuam experimentais.
- **`eval.yml`:** a execução semanal falhava desde 2026-10-05, com recall 0,92 em CPU contra o piso de 0,93. A causa era a busca, que dependia da máquina em três perguntas, e foi corrigida na [#127](https://github.com/Chipskein/cade/issues/127) ([BENCHMARKS](BENCHMARKS.pt-BR.md#em-outra-máquina-127)).

## Fase 35 — Busca em PDFs

**Issue:** [#108](https://github.com/Chipskein/cade/issues/108).

- **Problema:** a fonte de arquivos indexa texto e imagens, mas não PDFs. Relatórios, contratos e artigos salvos ficam de fora.
- **Mudança:** PDFs entram como eventos da fonte de arquivos (extração de texto → pedaços → `TextEmbedder` → `sqlite-vec` e `chunks_fts`), com a página no metadado para citar ("relatorio.pdf, p. 12"). As imagens foram para a fase 19, descritas pelo Qwen3.5 em vez do detector (YOLO/DETR) planejado na v0.0.0. Pelo mesmo caminho, a imagem embutida numa página escaneada é descrita, em vez de passar pelo Tesseract. O leitor é próprio, [spfdtextextractor](https://github.com/chipskein/spfdtextextractor) (GPL-3.0-or-later), em Go puro, para funcionar nas quatro plataformas sem renderizador.
- **Aceite:** um PDF é encontrado por uma frase dele, com a página na citação; casos novos na suíte de recuperação; o custo de ingestão por página em CPU medido; `forget` e PRIVACY cobrindo o texto extraído.
- **Resultado** ([BENCHMARKS](BENCHMARKS.pt-BR.md#pdfs)): 0,42 ms por página de texto; 1,28 s na GPU e 18,5 s na CPU por página escaneada. O `go tool mage eval` não piorou. Ficaram de fora JBIG2, JPEG 2000, páginas em tiras e PDFs cifrados; e o `reindex --captions` não cobre as páginas.

## Fase 36 — Busca em áudios pela transcrição

**Issue:** [#59](https://github.com/Chipskein/cade/issues/59).

- **Problema:** gravações de reunião, notas de voz e podcasts baixados não têm texto a buscar.
- **Mudança:** transcrever os áudios da fonte de arquivos no `ingest` e guardar a transcrição como representação (fase 28), com o instante de cada trecho para citar ("reuniao.m4a, 12:40"). Antes, escolher o runtime (`mtmd` do llama.cpp ou whisper.cpp) e o modelo, com a licença compatível com a GPLv3, e a decodificação sem ffmpeg. Vem desligada por padrão (`sources.audio`).
- **Aceite:** um áudio é encontrado por uma frase dita nele; o custo por minuto em CPU e GPU e a taxa de erro (PT e EN) no BENCHMARKS; `forget` cobrindo as transcrições; `go tool mage eval` sem piorar.
- **Resultado** ([BENCHMARKS](BENCHMARKS.pt-BR.md#áudios)): Qwen3-ASR 1.7B (Apache-2.0) no `mtmd` que o cade já tinha, sem whisper.cpp; 4,9% de erro por palavra em português e 3,7% em inglês no FLEURS, que é fala lida e limpa; 2,0 s por minuto de áudio na GPU e 25,6 s na CPU. wav, mp3, flac, ogg e m4a sem ffmpeg. O instante citado é o começo de um trecho de até 30 s, porque o modelo não devolve instantes. Ficaram de fora quem fala, mensagens de voz e um filtro "só áudios" na pergunta.

## Fase 37 — Busca em vídeos pelos quadros e pela fala

**Issue:** [#60](https://github.com/Chipskein/cade/issues/60).

- **Problema:** gravações de tela e reuniões gravadas não têm texto a buscar.
- **Mudança:** tratar o vídeo como quadros amostrados (descritos como na fase 19) mais uma trilha de áudio (transcrita como na fase 36). Os dois viram representações com o instante. A decodificação (FFmpeg por cgo, o binário do sistema ou Go puro para alguns formatos) é a decisão de licença mais difícil da versão. Vem desligada por padrão (`sources.video`).
- **Aceite:** um vídeo é encontrado pelo que aparece e pelo que é dito, com o instante na citação; o custo por minuto no BENCHMARKS; `forget` cobrindo quadros e transcrições; `go tool mage eval` e `evalCaptions` sem piorar.
- **Resultado** ([BENCHMARKS](BENCHMARKS.pt-BR.md#vídeos)): H.264, H.265, VP8, VP9 e AV1 decodificados em Go puro, sem ffmpeg nem cgo, com quadros idênticos aos do ffmpeg. Um minuto de vídeo em 1080p custa 4,6 s na GPU e 63 s na CPU, e o `go tool mage eval` não piorou. Cada quadro é uma entidade `Image` e a fala uma `Audio`, em vez de uma modalidade `video`, porque uma entidade guarda uma representação de cada tipo. Ficaram de fora quem fala e os vídeos do WhatsApp e do Teams, e pode escapar o que fica menos de 10 s na tela.

## Fase 38 — Rostos

**Issue:** [#23](https://github.com/Chipskein/cade/issues/23).

- **Problema:** a descrição de uma imagem diz o que ela mostra, não quem está nela. "Todas as imagens em que João aparece" não tem resposta.
- **Mudança:** detecção e embedding de rostos como representações (fase 28). Uma pessoa é cadastrada a partir de imagens, e cada correspondência sugerida é confirmada ou rejeitada antes de virar a relação `Person` → `appears_in` → `Image` (fase 27). Precisa de outro runtime de inferência e de um modelo com licença compatível com a GPLv3. É dado biométrico: segue as [regras do PRIVACY](../PRIVACY.pt-BR.md#regras-para-dados-sensíveis-e-biométricos), com opt-in e um comando que apaga tudo.
- **Aceite:** os critérios da issue; os rostos fora por padrão; `forget` cobrindo os rostos; PRIVACY com a seção de dados biométricos.
- **Resultado** ([BENCHMARKS](BENCHMARKS.pt-BR.md#rostos)): YuNet (MIT) e SFace (Apache-2.0) num executor de ONNX próprio, em Go puro, com vetores ao menos 99,9% parecidos com os do OpenCV; de 0,2 a 0,6 s por foto na CPU, sem GPU. Os rostos ficam em tabelas próprias (migração 22), e não como representações, porque uma foto tem vários rostos e uma entidade guarda uma representação de cada tipo. O `cade faces` dá nome, sugere e apaga; o `ask` acha as fotos de quem foi confirmado, e o `go tool mage eval` não piorou. Ficaram de fora as imagens do Teams, os vídeos, as páginas de PDF e a troca dos modelos com as confirmações mantidas.

## Fase 39 — Modo daemon do `ask`

**Issue:** [#109](https://github.com/Chipskein/cade/issues/109).

- **Problema:** cada `cade ask` carrega os dois modelos. Com o cache de página frio, isso domina na GPU (7,7 s de 8,5 s). Em CPU, o que domina é ler as evidências, que um daemon não evita; a fase 17 reduziu esse custo com o `top_k` 6.
- **Mudança:** primeiro medir. Se compensar, um processo opt-in que mantém os modelos carregados, atende o `cade ask` por um socket Unix só do dono e encerra depois de um tempo parado. Sem código de rede no binário.
- **Aceite:** a decisão medida, com o tempo ganho por pergunta contra a memória ocupada (~2,5 GB de GPU ou ~3,9 GB de RAM). Se implementado, `ask` e `ask --json` iguais com e sem o daemon.
- **Resultado:** implementado, opt-in (`cade daemon start`). A regra era cortar pelo menos 50% do tempo até o primeiro token na GPU com o cache quente, e a medição deu 78% (pergunta lida por regras) e 59% (lida pelo modelo), por ~2,2 GB de memória da GPU ([BENCHMARKS](BENCHMARKS.pt-BR.md#ask-com-os-modelos-carregados-109)). O segundo número depende do atalho da gramática, da mesma fase; sem ele eram 34%. Na CPU o daemon quase não ajuda.
- **Pendente:** conferir o named pipe numa instalação de verdade do Windows; o CI cobre os testes dele.

## Fase 39a — Vários computadores

**Issue:** [#124](https://github.com/Chipskein/cade/issues/124).

- **Problema:** cada computador tem o seu banco, e o `ask` só acha o que aquele computador ingeriu. O `cade export` escreve os eventos, mas nada os lê de volta, e dois arquivos com o mesmo caminho em computadores diferentes têm o mesmo UID.
- **Mudança:** `cade sync` troca o que falta entre dois bancos da mesma pessoa, com os derivados e os vetores: por SSH, direto na rede local (pareados por um código) ou num pacote cifrado. Cada instalação ganha um id, e um arquivo de outro computador leva o id dele. O que o `cade forget` apaga some dos outros na sincronização seguinte.
- **Decisões:**
  - O código de rede fica no próprio cade, num pacote só, e um teste impede que outro o use. `net/http` continua fora.
  - `cade forget <fonte>` vale só para o computador em que foi rodado; `--everywhere` apaga em todos. O forget de eventos (`--uid`, `--match`, `--person`) sempre se propaga.
  - Os rostos só vão com `sync.faces` ligado.
- **Aceite:** os critérios da issue; nada sai do computador e nenhuma porta é aberta sem o comando; um banco existente migra sem `forget` + `ingest`; dados enviados e tempo no BENCHMARKS.
- **Medido:** 10 mil eventos são 8,0 MB com os vetores e 4,9 s para guardar ([BENCHMARKS](BENCHMARKS.pt-BR.md#sincronizar-computadores-124)). Os vetores vão junto: recalculá-los levaria ~5 min numa CPU.
- **Falta uma máquina real:** a troca entre dois computadores de verdade, o firewall do Windows no `cade sync lan listen`, o Keychain numa sessão SSH, e se a sincronização do próprio navegador faz a mesma visita virar dois eventos.

## Fase 40 — Empacotamento da v0.3.0

O processo da [fase 31](#fase-31--empacotamento-da-v020): CHANGELOG (EN e PT) com a versão e a data, `docs/release-notes/v0.3.0.md` avisando das migrações com cópia e das fontes novas, e o que for opt-in. Depois, conferir os [critérios de release](#critérios-de-release), levar o `dev` para o `master` por PR com merge commit e criar a tag no `master` só depois do merge.

## Fase 41 — Saída em JSON no `timeline`

**Issue:** [#136](https://github.com/Chipskein/cade/issues/136).

- **Problema:** um agente de IA só recebe a timeline como texto para pessoas, sem UID nem localizador.
- **Mudança:** `cade timeline --json` para dia, intervalo e `--around`, com a referência de cada evento e os mesmos filtros da saída em texto. No `--around`, o evento âncora vem marcado.
- **Aceite:** JSON válido no stdout e avisos só no stderr; os mesmos eventos do texto; `[]` quando não há nenhum; a PRIVACY diz que a saída entregue a um agente na nuvem sai da máquina.

## Fase 42 — Saída em JSON no `tasks`

**Issue:** [#137](https://github.com/Chipskein/cade/issues/137).

- **Problema:** o relatório de tarefas só sai em JSON por uma pergunta ao `ask`.
- **Mudança:** `cade tasks --json`, no formato das tarefas do `ask --json`. Sem `--all`, as citadas só por outras pessoas ficam de fora, como no texto.
- **Aceite:** JSON válido no stdout; `--all` com o mesmo efeito do texto; `[]` quando não há tarefas.

## Fase 43 — Evidências sem resposta no `ask`

**Issue:** [#138](https://github.com/Chipskein/cade/issues/138).

- **Problema:** um agente quer as evidências, não a resposta do modelo local, e o `ask` sempre carrega o modelo de geração para escrevê-la.
- **Mudança:** `cade ask --json --no-answer` faz só a recuperação e devolve cada evidência com o trecho (`excerpt`). Evidência não confiável vai sem o trecho (RF4.14). O modelo de geração só é carregado quando a leitura da pergunta precisa dele.
- **Aceite:** com `--no-filters`, nenhum carregamento do modelo de geração; mesma saída com e sem o daemon; `--no-answer` sem `--json` é erro.
- **Limitação:** o `summary` vem do conteúdo do evento e pode carregar texto injetado, também nas fases 41 e 42; a PRIVACY registra isso.

## Fase 44 — Empacotamento da v0.4.0

O processo da [fase 31](#fase-31--empacotamento-da-v020): CHANGELOG (EN e PT) com a versão e a data e `docs/release-notes/v0.4.0.md`. Depois, conferir os [critérios de release](#critérios-de-release), levar o `dev` para o `master` por PR com merge commit e criar a tag no `master` só depois do merge.

---

## Avaliado e fora do plano

Pontos das revisões em `docs/TOCHECK/` (feitas para a v0.1.0) que já estão resolvidos ou que não seguem os princípios do projeto:

| Ponto | Por que fica fora |
| ----- | ----------------- |
| LICENSE, licença dos modelos, CI, binário pronto, versionamento | entregues na v0.0.0 (GPLv2, fases 9 e 10) |
| Avaliação de recuperação com recall e MRR | existe (`go tool mage evalRetrieval`, conjunto de teste, curva de escala); a fase 17 a usa |
| Busca híbrida com filtros de fonte, período e pessoa | entregue (fases 3 e 6); o reranking foi medido na fase 17 e voltou para "A definir" |
| Validação determinística do plano, regras para perguntas simples | existe (`queryplan/guard.go`, `rules.go`, gramática GBNF); casos novos entram na suíte de plano a cada fase |
| Modelo e dimensão do embedding no banco | existe (`embedding_model`, `embedding_dimensions`), e os limiares com o modelo para o qual valem (fase 17) |
| Estado real do PR pela API do GitHub | exige rede em tempo de execução; a fase 15 torna o nome honesto |
| Índice vetorial aproximado (FAISS, Annoy) | a busca exata leva ~106 ms em 100 mil eventos; reavaliar perto de 1 milhão (ver "A definir") |
| Interface comum de fontes | existe (`internal/ingest/sources.go`); uma fonte nova não mexe no núcleo |
| "Local-first com modelo pesado" | requisitos de hardware documentados na fase 8; perguntas simples já nem carregam modelo |

---

## A definir

Outras ideias entram aqui antes de virar fase: problema, mudança proposta e critério de aceite, como nas fases acima.

### Contexto temporal e relações entre eventos

- **Problema:** perguntas como "o que aconteceu antes desse commit?" ou "como essa decisão evoluiu?" dependem de ordem e vizinhança, não de semelhança.
- **Começo barato (feito na #21):** `cade timeline --around UID [--window 2h]` e, no `ask`, os vizinhos no tempo do resultado mais próximo de uma pergunta sobre o momento de outra coisa. Sem tabela nova.
- **Depois:** ligações explícitas entre eventos (mesmo id de tarefa, mesmo arquivo citado num commit e numa mensagem, mesmo repositório), guardadas numa tabela com migração. Medir com casos novos na suíte de recuperação antes de decidir. É a [fase 27](#fase-27--relacionamentos) ([#21](https://github.com/Chipskein/cade/issues/21)).

### Contexto de projeto

Ligar commits, visitas e mensagens ao repositório e à branch em que se trabalhava (a branch não é guardada hoje). A verificar: de onde tirá-la sem rede (reflog, `HEAD` no momento do commit) e se melhora as respostas medidas.

### Nomes compostos no filtro de pessoa

Nomes com partícula ("de Souza"), sobrenomes compostos e a ignorância de acentos ("Sá" e "Sa") podem gerar falsos positivos ou negativos. Começar com casos na suíte de plano e em `event_people` para medir antes de mudar a regra.

### `cade ingest --watch`

Modo contínuo com intervalo configurável. A fase 20 (timer do systemd) resolve o essencial até lá.

### Reranking dos candidatos

- **Medido na fase 17** ([BENCHMARKS](BENCHMARKS.pt-BR.md#reranking-fase-17-reprovado), `go tool mage evalRerank`): reordenar 30 candidatos com o `bge-reranker-v2-m3` antes do corte subiu o MRR de 0,83 para 0,91 com 1 mil e 10 mil eventos, mas o recall no teste caiu de 1,00 para 0,94 e o custo foi de 0,57 s por pergunta em CPU, mais 418 MB de modelo.
- **A verificar:** um reranker menor ou só em GPU; reordenar sem descartar (o reranker só troca a ordem dos `top_k` já escolhidos, o que não pode perder recall); casos novos na suíte em que a ordem mude a resposta.

### Índice vetorial aproximado

Reavaliar quando a curva de escala passar de 1 milhão de eventos ou a busca passar de ~500 ms em CPU. A quantização no próprio sqlite-vec foi medida na [fase 24](#fase-24--plano-de-espaço): o `int8` ([fase 24b](#fase-24b--vetores-em-int8), já em uso) guarda 1/4 do espaço e deixou a busca ~25% mais rápida, o que não muda a escala linear; o `bit` busca 16× mais rápido e perde um quarto do top-10, então pode servir de primeira passada com os vetores guardados reordenando os candidatos, se a latência apertar antes de outra biblioteca.

### Binário para arm64

`go tool mage dist` em `linux-arm64`, se houver quem use. Exige runner arm64 no workflow e conferir o llama.cpp com `LLAMA_NATIVE=OFF` lá.

---

## Critérios de release

Os da [v0.2.0](https://github.com/Chipskein/cade/blob/v0.2.0/docs/ROADMAP.md#critérios-de-release) foram cumpridos. Os da v0.3.0, também cumpridos:

- [x] a CI está verde no commit da tag, nos jobs de Linux, macOS e Windows;
- [x] `go tool mage check` e `go tool mage eval` passam, com as métricas reportadas no conjunto de **teste**;
- [x] recall, MRR e rejeição no teste ficam iguais ou melhores que o baseline da v0.2.0, em todos os tamanhos da curva de escala, e os casos novos de PDF, áudio e vídeo passam (recall 0,98 e 0,95 e MRR 0,84 e 0,83 com mil e 10 mil eventos, contra 0,97 e 0,94 e MRR 0,80; [BENCHMARKS](BENCHMARKS.pt-BR.md#busca-à-medida-que-o-histórico-cresce));
- [x] a decisão sobre a criptografia do banco está no PRIVACY (fase 33);
- [x] o `cade encrypt` (fase 33a) faz backup antes, tem teste de que o banco, o WAL e as cópias novas não têm texto legível, e o `doctor` avisa das cópias antigas em texto puro;
- [x] cada fonte nova (PDFs, áudios, vídeos, rostos) vem desligada por padrão, e o PRIVACY diz o que ela extrai e onde fica;
- [x] `forget` (por fonte, por evento e por pessoa) apaga as representações novas: texto de PDF, transcrições, quadros e rostos (teste de privacidade);
- [x] os rostos seguem as regras para dados biométricos do PRIVACY, com um comando que apaga todos;
- [x] cada runtime, modelo e biblioteca nova tem a licença compatível com a GPLv3 registrada no LICENSING, em EN e PT;
- [x] o custo por página, por minuto de áudio e por minuto de vídeo está no BENCHMARKS, em CPU e GPU, com o comando que o reproduz;
- [x] README, PRIVACY e CHANGELOG estão atualizados, em inglês e português;
- [x] as notas de versão avisam das migrações com cópia e de qualquer mudança no `ask --json` (a página e o instante na citação);
- [x] nenhum nome real de pessoa, cliente ou empresa em código, testes, corpus ou documentação.
