# Licenciamento

[English](LICENSING.md) · **Português**

Revisão da licença do cade e do que entra no binário `cade`, feita para a [#10](https://github.com/Chipskein/cade/issues/10) em 2026-09-28. É uma revisão de engenharia, não uma consultoria jurídica.

## Decisão

O cade passa da **GPLv2** para a **GPLv3 ou posterior** (SPDX `GPL-3.0-or-later`), a partir da v0.1.0. A v0.0.0 continua sob a GPLv2 para quem a recebeu.

- **Nada obriga a troca:** todos os componentes do binário têm licença permissiva e funcionam com qualquer uma das versões.
- **A GPLv2 fecha portas de que o roteiro precisa:** ela é incompatível com a Apache-2.0 e com código (A)GPLv3. A busca em PDFs do roteiro precisava escolher uma biblioteca de extração, e boas candidatas eram Apache-2.0 (pdfium) ou AGPL-3.0 (MuPDF); a #108 acabou escrevendo a sua, [spfdtextextractor](https://github.com/chipskein/spfdtextextractor), sob a GPLv3 ou posterior. Muitas bibliotecas Go também são Apache-2.0.
- **A troca é possível agora:** todos os commits são do dono do projeto (inclusive os do agente Copilot nos PRs do próprio dono). Não há contribuidores externos a consultar; se houvesse, a troca dependeria do consentimento de cada um.
- **"ou posterior"** segue o aviso que a FSF recomenda. O `LICENSE` antigo trazia o texto da GPLv2 sem aviso de versão, o que deixava em aberto se era "only" ou "or later"; o identificador SPDX tira essa dúvida.

## Estado antes da troca

- O `LICENSE` tinha o texto da GPLv2 (junho de 1991), sem aviso nos fontes, e o `THIRD_PARTY_NOTICES.md` e o CHANGELOG diziam "GPLv2".
- O arquivo de release (`go tool mage dist`) leva o `LICENSE` e o `THIRD_PARTY_NOTICES.md` junto do binário.

## O que está no binário

Levantado com `go version -m bin/cade`, pelo `go.mod` e pelos `LDFLAGS` do cgo em `internal/llm/llamacpp`.

| Componente | Licença | GPLv2 | GPLv3 |
|---|---|---|---|
| Biblioteca padrão e runtime do Go | BSD-3-Clause | sim | sim |
| llama.cpp e ggml (`b11195`) | MIT | sim | sim |
| Bibliotecas que o llama.cpp embute em `mtmd` e `vendor-hash` (stb_image, miniaudio, xxHash, rotate-bits, sha1, sha256, sheredom/subprocess) | MIT, MIT-0, BSD-2-Clause, domínio público, Unlicense | sim | sim |
| mattn/go-sqlite3 v1.14.52 | MIT | sim | sim |
| SQLite 3.53.4, dentro do amalgamation do sqlite3mc | domínio público | sim | sim |
| SQLite3 Multiple Ciphers 2.5.1, no lugar da SQLite embutida no go-sqlite3 (#111) | MIT | sim | sim |
| Código compilado no sqlite3mc (AEGIS, SHA-2, Argon2, BLAKE2, fastpbkdf2, AES, ChaCha20-Poly1305, SHA-1, MD5) | MIT, BSD-3-Clause, CC0-1.0 ou Apache-2.0 (usado sob CC0), domínio público | sim | sim |
| sqlite-vec via sqlite-vec-go-bindings v0.1.6 | MIT ou Apache-2.0, usado sob MIT | sim, só sob MIT | sim, sob qualquer uma |
| klauspost/compress v1.20.2 (`snappy`, `s2`, `gzip`, `flate`, `zstd`) | BSD-3-Clause | sim | sim |
| andybalholm/brotli v1.2.6 | MIT | sim | sim |
| chipskein/spfdtextextractor v0.1.0, o leitor de PDF (#108) | GPL-3.0-or-later | não | sim |
| pion/opus v0.2.0, o decodificador de Opus (#59) | MIT, partes BSD-2-Clause e BSD-3-Clause | sim | sim |
| jfreymuth/oggvorbis v1.0.6 e jfreymuth/vorbis (#59) | MIT | sim | sim |
| gen2brain/aac v0.2.1, o decodificador de AAC do m4a (#59) | MIT | sim | sim |
| gen2brain/demux v0.1.2, o leitor de MP4 e Matroska dos vídeos (#60) | MIT | sim | sim |
| gen2brain/h264 v0.1.3 e gen2brain/h265 v0.3.4, decodificadores de vídeo (#60) | MIT | sim | sim |
| gen2brain/vpx v0.4.1, o decodificador de VP8 e VP9 (#60) | BSD-3-Clause | sim | sim |
| gen2brain/gav1d v0.4.1, o decodificador de AV1 (#60) | BSD-2-Clause | sim | sim |
| miniaudio, copiado no llama.cpp, para wav, mp3 e flac (#59) | domínio público ou MIT-0 | sim | sim |
| golang.org/x/image v0.46.0 (`webp`, `draw`, `ccitt`) | BSD-3-Clause | sim | sim |
| golang.org/x/term v0.46.0 | BSD-3-Clause | sim | sim |

As bibliotecas embutidas no llama.cpp não estavam no `THIRD_PARTY_NOTICES.md` antes desta revisão; agora estão, com os textos que exigem aviso.

O SQLite3 Multiple Ciphers entrou em 2026-10-13 para o banco cifrado (#111), depois que a #57 o comparou com o SQLCipher. Os dois são compatíveis; o sqlite3mc foi escolhido em parte porque o SQLCipher precisa do OpenSSL (Apache-2.0) no Linux e no Windows, que um binário GPLv2 não poderia linkar e que acrescenta mais uma biblioteca a cada build. O `go tool mage` o monta a partir do amalgamation da release, conferido pelo SHA-256 (`internal/devtasks/sqlite3mc.go`).

### Decodificar vídeos (#60)

Três caminhos foram comparados antes de escrever código. Todos são compatíveis com a GPLv3, então a licença não decidiu:

| | Go puro (escolhido) | O ffmpeg do sistema | libav* por cgo |
|---|---|---|---|
| Licença | MIT e BSD, ligadas | nenhuma sobre o cade: outro processo | LGPL-2.1 ou posterior, ou GPL, conforme a compilação, ligada |
| Formatos | mp4, mov, mkv, webm; H.264, H.265, VP8, VP9, AV1 | quase todos | os compilados |
| Linux, macOS, Windows | igual, sem instalar nada | o usuário instala; as versões variam | um build do FFmpeg por sistema |
| Código de rede | nenhum | tem, e precisa ficar desligado | dá para deixar de fora |

- **A conferência que decidiu:** cerca de 6.100 quadros de 23 vídeos nos cinco codecs, oito deles amostras públicas, saíram iguais byte a byte aos do ffmpeg; cerca de 2.400 arquivos danificados não causaram panic nem travamento.
- **Patentes:** H.264 e H.265 têm patentes em alguns países, e uma licença de direito autoral não as concede; os autores dos decodificadores avisam. O mesmo vale para o FFmpeg. VP8, VP9 e AV1 vêm com uma concessão de patentes dos seus autores.

## Fora do binário

| Item | Licença | Por que não afeta a licença do cade |
|---|---|---|
| Mage v1.17.2 | Apache-2.0 | dependência `tool`: compila o cade e nunca é ligado a ele (`internal/buildinfo` já o ignora) |
| Modelos (nomic-embed-text-v2-moe, Qwen3.5-2B e seu `mmproj`) | Apache-2.0 | dados baixados à parte por `go tool mage models`, nunca distribuídos com o cade |
| Modelo de fala (Qwen3-ASR-1.7B e seu `mmproj`, #59) | Apache-2.0 | dados baixados à parte por `go tool mage speechModels`, nunca distribuídos com o cade |
| Modelos de rostos (YuNet, MIT; SFace, Apache-2.0; os dois do OpenCV Zoo, #23) | MIT, Apache-2.0 | dados baixados à parte por `go tool mage faceModels`, nunca distribuídos com o cade |
| Fotos da NASA em `testdata/faces` (#23) | domínio público | dados de teste, com a origem de cada uma em `testdata/faces/cases.json`; fora do binário; a NASA não endossa o cade |
| Clipes do FLEURS em `testdata/audio` (#59) | CC BY 4.0 | dados de teste, com atribuição em `testdata/README.md`; fora do binário |
| Qwen2.5-3B-Instruct (padrão antigo) | Qwen Research License, não comercial | não é mais baixado; uma configuração que aponte para ele roda sob essa licença |
| Runtime CUDA e cuBLAS da NVIDIA | proprietária | só o build CUDA local os liga; veja as exceções |

## Restrições e exceções

- **Builds CUDA não são distribuídos.** As releases são só para CPU. Nem a GPLv2 nem a GPLv3 tratam com clareza as bibliotecas CUDA como bibliotecas de sistema, então distribuir um binário CUDA exigiria antes uma exceção de ligação explícita do detentor dos direitos. Compilar localmente não tem problema: a GPL só impõe condições à distribuição.
- **Código GPL-2.0-only não pode mais entrar.** Ele não pode ser combinado com a GPLv3. Código "GPL-2.0-or-later" continua podendo.
- **sqlite-vec** continua sob MIT; a opção Apache-2.0 agora também serviria, mas não muda nada.
- **Os modelos são obras separadas** e mantêm suas licenças; um novo modelo padrão precisa ser conferido no card e no `general.license` do GGUF, como na fase 18.
- **A página do SFace não diz com quais fotos ele foi treinado.** O artigo cita CASIA-WebFace, VGGFace2 e MS-Celeb-1M, conjuntos de fotos de pessoas públicas coletadas da web, alguns retirados depois pelos próprios autores. A licença Apache-2.0 do arquivo não fala deles. O cade não distribui nem o arquivo nem as fotos; quem o baixa deve saber disso.

## Conferindo uma dependência nova

Um módulo ou biblioteca ligado ao cade precisa ser compatível com `GPL-3.0-or-later`:

- **Sim:** MIT, MIT-0, BSD, ISC, zlib, Apache-2.0, MPL-2.0, domínio público / Unlicense / CC0, LGPL (2.1 ou posterior, 3), GPL-2.0-or-later, GPL-3.0. AGPL-3.0 também é permitida (GPLv3 §13), mas essa parte mantém sua cláusula de rede.
- **Não:** GPL-2.0-only, EPL-1.0, CDDL, SSPL, proprietária, termos não comerciais ou "Commons Clause".

Depois, acrescente-a ao `THIRD_PARTY_NOTICES.md` com o texto da licença; o `internal/buildinfo` falha quando o `go.mod` ganha um módulo que o arquivo não nomeia.
