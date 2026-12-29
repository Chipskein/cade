<p align="center">
  <img src="../assets/cade2.png" alt="cade mascot: a Go gopher filing folders" width="200">
</p>

# Desenvolvimento

[English](DEVELOPMENT.md) · **Português**

## Compilando a partir do código-fonte (Linux)

Requisitos: Go 1.27+, `gcc`, `cmake`, `ninja`, `git`.

```sh
go tool mage build      # build padrão: NVIDIA (requer CUDA Toolkit); o mesmo que `cuda`
go tool mage cpu        # build CPU, para máquinas sem CUDA
go tool mage models     # baixa os modelos em ~/.local/share/cade/models
go tool mage install    # instala o bin/cade (compilando o padrão se faltar) em ~/.local/bin (altere com PREFIX=...)
```

O `models` baixa o modelo de embedding, o de geração e o projetor de visão dele (`mmproj`), que descreve as imagens quando `sources.images` está ligado. O modelo de fala, para `sources.audio`, vem à parte com `go tool mage speechModels` (2,5 GB), e os dois de rostos, para `sources.faces`, com `go tool mage faceModels` (39 MB).

Opcional em tempo de execução: [`chafa`](https://github.com/hpjansson/chafa) (ex.: `pacman -S chafa`, `apt install chafa`, `brew install chafa`). O `cade ask` o procura no `PATH` e desenha cada png, jpeg ou webp citado logo abaixo da citação, só quando a saída padrão é um terminal. Sem ele, ou se ele falhar, a citação sai como antes. Ele não é ligado ao binário: compilá-lo exige meson e glib, um conjunto de ferramentas mais pesado que o do llama.cpp para um recurso só visual.

## Compilando a partir do código-fonte (FreeBSD)

FreeBSD amd64, só do código-fonte: não há CI nem arquivo de release para FreeBSD (#101).

```sh
pkg install go cmake ninja git sqlite3
go tool mage cpu        # build CPU
go tool mage models
go tool mage install
```

As tarefas passam `CGO_CFLAGS="-I/usr/local/include -D__COSMOPOLITAN__"` e `CGO_LDFLAGS=-L/usr/local/lib`: o `pkg` põe o `sqlite3.h` em `/usr/local`, e o macro pula typedefs do sqlite-vec que dependem de um header que o FreeBSD não inclui por ele (`internal/devtasks/cgo_env.go`). Defina-as você mesmo para rodar `go build` ou `go test` direto. O llama.cpp é compilado com o clang do sistema e ligado à libc++.

**GPU:** a NVIDIA não distribui o CUDA Toolkit para FreeBSD, então a GPU é usada pelo Vulkan, que também roda GPUs AMD e Intel:

```sh
pkg install vulkan-loader vulkan-headers spirv-headers shaderc   # mais o nvidia-driver, ou o drm-kmod para AMD e Intel
go tool mage vulkan     # build Vulkan; o `cade version` diz Vulkan
```

O driver da NVIDIA precisa suportar a GPU: placas Pascal como a MX250 ou as GTX 10xx precisam do ramo legado 580 (`pkg install nvidia-driver-580 nvidia-kmod-580`), que o driver atual ignora, e o driver e o módulo do kernel precisam ter a mesma versão (`sysctl hw.nvidia.version`, `nvidia-smi`). Numa GPU com pouca memória, diminua `embedding.gpu_layers` e `generation.gpu_layers` para os modelos caberem.

## Compilando a partir do código-fonte (macOS, Apple Silicon)

Experimental: ninguém no projeto tem Mac, então isto é compilado e testado só nos runners de macOS do GitHub (#53).

```sh
xcode-select --install   # as Command Line Tools: clang, o SDK com o sqlite3.h
brew install go cmake ninja git
go tool mage cpu         # no Apple Silicon este é o build Metal: o `cade version` diz Metal
go tool mage models
go tool mage install
```

Lá o llama.cpp liga Metal e Accelerate por padrão, com os shaders do Metal dentro do binário. Os modelos ainda rodam na CPU por padrão (`gpu_layers: 0` no macOS): nos Macs virtuais do GitHub o Metal gerou lixo, e ninguém conferiu num Mac de verdade. Para testar o Metal, ponha `embedding.gpu_layers` e `generation.gpu_layers` em `-1`, e conte como foi. A configuração fica em `~/Library/Application Support/cade/config.json`; o banco e os modelos continuam em `~/.local/share/cade`. O arquivo de release precisa do macOS 14 ou mais novo (`MACOSX_DEPLOYMENT_TARGET` nos workflows); um build local mira o macOS em que foi compilado. Um arquivo de release baixado não é assinado, então o macOS o bloqueia até você rodar `xattr -d com.apple.quarantine cade`.

## Compilando a partir do código-fonte (Windows, x86-64)

Experimental: ninguém no projeto tem uma máquina Windows, então ele é compilado e testado só nas máquinas Windows do GitHub e, como binário compilado de forma cruzada, no wine (#54). Só CPU: o cgo precisa do gcc, que o MinGW traz, e a CUDA não compila com o MinGW.

1. Instale o [Go](https://go.dev/dl/), o [Git for Windows](https://git-scm.com/download/win) (a fonte `git` chama o `git`) e o [MSYS2](https://www.msys2.org/).
2. No shell UCRT64 do MSYS2, com o Go no `PATH`:

```sh
pacman -S mingw-w64-ucrt-x86_64-gcc mingw-w64-ucrt-x86_64-cmake mingw-w64-ucrt-x86_64-ninja mingw-w64-ucrt-x86_64-sqlite3
go tool mage cpu      # bin/cade.exe, ligado de forma estática: não precisa de DLL do MinGW para rodar
go tool mage models   # em ~/AppData/Local/cade/models
```

A configuração é `%APPDATA%\cade\config.json`; o banco e os modelos ficam em `%LOCALAPPDATA%\cade`, e os caminhos são gravados com `/` (`C:/Users/eu/notas`), como no Linux. O zip do release não é assinado, então o SmartScreen pode avisar antes da primeira execução. A prévia de imagens precisa do `chafa` no `PATH` (`scoop install chafa`).

## Instalando o binário de release (Linux x86-64, CPU)

```sh
V=v0.3.0
curl -LO https://github.com/Chipskein/cade/releases/download/$V/cade-$V-linux-amd64-cpu.tar.gz
curl -LO https://github.com/Chipskein/cade/releases/download/$V/cade-$V-linux-amd64-cpu.tar.gz.sha256
sha256sum -c cade-$V-linux-amd64-cpu.tar.gz.sha256

tar xzf cade-$V-linux-amd64-cpu.tar.gz
install -Dm755 cade-$V-linux-amd64-cpu/cade ~/.local/bin/cade
```

Os modelos não vêm com o binário; baixe-os num clone deste repositório e confira a instalação:

```sh
go tool mage models
go tool mage speechModels   # opcional, para o sources.audio
go tool mage faceModels     # opcional, para o sources.faces
cade init
cade doctor
```

## Alvos do Mage

As tarefas de desenvolvimento são alvos do [Mage](https://magefile.org/) escritos em Go (`magefiles/`, lógica em `internal/devtasks/`). O Mage é uma dependência de ferramenta (`tool`) deste módulo, então não há o que instalar: `go tool mage` o executa, e ele nunca entra no binário do `cade`.

```sh
go tool mage -l     # lista os alvos
go tool mage test   # testes unitários
go tool mage check  # o que a CI roda: fmtCheck, vet, lint e test
```

| Alvo | O que faz |
| --- | --- |
| `build` (padrão) | binário NVIDIA em `bin/cade`, como o `cuda` |
| `cpu` | binário CPU em `bin/cade` |
| `cuda` | binário NVIDIA em `bin/cade` (requer CUDA Toolkit) |
| `vulkan` | binário Vulkan em `bin/cade`, para GPUs sem CUDA (requer os headers do Vulkan e do SPIR-V e o `glslc`) |
| `install` / `uninstall` | copia `bin/cade` para `$DESTDIR$PREFIX/bin` (padrão `~/.local/bin`) / remove |
| `dist` | arquivo de release e SHA-256 em `dist/` |
| `llama` / `llamaCuda` / `llamaVulkan` | clona o llama.cpp fixado e compila as bibliotecas (os outros alvos fazem isso quando preciso) |
| `models` | baixa os modelos em `$MODELS_DIR` (padrão `~/.local/share/cade/models`) |
| `speechModels` | baixa o modelo de fala e o projetor dele (2,5 GB), que transcrevem áudios com `sources.audio` ligado |
| `faceModels` | baixa os dois modelos (39 MB) que acham e comparam rostos com `sources.faces` ligado |
| `test` / `cover` | testes unitários / com a tabela de cobertura por função |
| `fuzz` | os alvos de fuzz dos leitores, `$FUZZTIME` cada (padrão `30s`) |
| `testModels` | todos os testes, inclusive o binding do llama.cpp com os modelos reais |
| `eval` | `evalPlan`, `evalCaptions`, `evalRetrieval` e `evalInjection` com os modelos reais |
| `evalCaptions` | descreve as imagens de teste (`testdata/images`) e confere as palavras que cada descrição precisa ter |
| `evalFaces` | acha e compara os rostos de `testdata/faces` e mede o tempo por foto; fora do `eval` |
| `evalScale` / `evalRerank` | curva de escala (`$SCALE`, relatório em `$SCALE_REPORT`) / experimento de reranking (fase 17) |
| `bench` | benchmarks de latência e memória |
| `fmt` / `fmtCheck` / `vet` / `lint` | gofmt, go vet, golangci-lint (`go tool mage print GOLANGCI_LINT_VERSION` é a versão fixada) |
| `clean` | remove `bin/`, `dist/`, `coverage.out` e os builds do llama.cpp |
| `print NOME` | imprime um valor fixado para chaves de cache da CI (`LLAMA_TAG`, `LLAMA_CMAKE_FLAGS`, …) |

## Testar o `cade sync` sem um segundo computador

Dois bancos com `HOME`s separados se comportam como dois computadores, e nenhum toca no seu:

```sh
export A=$(mktemp -d) B=$(mktemp -d)   # depois grave um config.json no .config/cade de cada um, com sync.sources e um computer_name
HOME=$A cade sync key                  # mostra a chave dos pacotes
HOME=$B cade sync key --enter
HOME=$A cade sync pack $A/mudancas.cade && HOME=$B cade sync unpack $A/mudancas.cade
HOME=$A cade sync lan pair             # atende também em 127.0.0.1; pareie a partir do B em outro terminal
```

`XDG_CONFIG_HOME`, `XDG_DATA_HOME` e `XDG_STATE_HOME` valem mais que o `HOME` quando definidas: tire-as antes.

## CI

O `ci.yml` roda em todo push e pull request; o `eval.yml` roda as suítes com os modelos reais uma vez por semana. Medido nas execuções deles no GitHub (#110):

| | Medido | Execução |
| --- | --- | --- |
| CI com o cache do llama.cpp quente, os três sistemas em paralelo | 5 min 24 s | `dev` em `ad8e75a`, 2026-12-29 |
| Um pull request com teste quebrado | vermelho | [38494011657](https://github.com/Chipskein/cade/actions/runs/38494011657), os testes no Windows da #113 |
| `eval.yml` na CPU do runner | de 49 min a 1 h 21 min | as execuções semanais de 2026-10-05 a 2026-12-28 |

## Variáveis de ambiente

`PREFIX`, `DESTDIR`, `MODELS_DIR`, `EMBEDDING_MODEL`, `GENERATION_MODEL`, `SPEECH_MODEL`, `SPEECH_PROJECTOR`, `FACE_DETECTOR`, `FACE_RECOGNIZER`, `LLAMA_NATIVE` (`OFF` para um build portátil), `CUDA_HOME`, `CUDA_ARCH`, `NVCC_CCBIN`, `EVAL_TIMEOUT` (padrão `1h`), `MODE`, `VERSION`.

As avaliações e o `bench` usam a GPU quando o CUDA Toolkit está instalado; `GO_TAGS` vazio força a CPU, por exemplo `GO_TAGS= go tool mage bench`.
