<p align="center">
  <img src="https://raw.githubusercontent.com/Chipskein/cade/dev/assets/cade2.png" alt="cade mascot: a Go gopher filing folders" width="200">
</p>

# Privacidade

[English](PRIVACY.md) · **Português**

O cade lê seus commits, histórico do navegador, arquivos e mensagens do Teams, então guarda alguns dos dados mais pessoais da máquina. Esta página lista o que ele guarda, onde, o que o modelo local vê e como apagar.

## Resumo

- **Nada sai da máquina, a menos que você rode o `cade sync`,** que junta os seus próprios computadores ([Vários computadores](#vários-computadores)). Ele não leva nada até você listar as fontes em `sync.sources`. Não há telemetria, servidor do projeto nem conta.
- **Só o `cade sync lan` abre uma conexão de rede,** com um computador que você pareou, na rede local. Nenhum outro comando conecta, escuta ou resolve nomes, e um teste falha se algum fizer isso ou se outra parte do código trouxer código de rede. O cliente HTTP do Go (`net/http`) não está no binário, e o llama.cpp é compilado sem o downloader. O `cade sync ssh` roda o `ssh` do seu sistema.
- **O daemon é opt-in e local:** o `cade daemon` empresta os modelos carregados ao `cade ask` por um socket que só o seu usuário abre (um named pipe no Windows), fora do alcance de outras máquinas. Ele esvazia a memória do modelo depois de cada pergunta, mas pedaços do texto podem continuar na memória do processo até ele encerrar. Ele nunca grava esse texto em disco e nunca abre o banco.
- **A internet só é usada no build:** `go tool mage llama` clona o llama.cpp do GitHub e `go tool mage models` baixa os dois modelos e o projetor de visão do modelo de geração do Hugging Face, `go tool mage speechModels`, o modelo de fala, e `go tool mage faceModels`, os dois modelos de rostos, dos repositórios do OpenCV no mesmo site.
- **`cade init` e `cade doctor` olham nomes, não conteúdo:** o init lista as pastas de perfil e confere quais têm `History`, `places.sqlite` ou IndexedDB do Teams, e procura `.git` sob o diretório que você indicar; o doctor lê os primeiros bytes dos modelos e dos históricos (as assinaturas `GGUF` e `SQLite format 3`) e abre o banco só para leitura.
- **Tudo fica num arquivo SQLite**, legível só pelo seu usuário (permissão `600`, pasta `700`).
- **O banco não é cifrado, a menos que você rode `cade encrypt`.** Sem isso, quem estiver logado como você, ou tiver o seu disco, consegue lê-lo. Use criptografia de disco de qualquer jeito ([Criptografia](#criptografia)).

## Onde os dados ficam

| Caminho | Conteúdo | Permissão |
|---|---|---|
| `~/.local/share/cade/cade.db` (+ `-wal`, `-shm`) | eventos, texto, pedaços (posições no texto, um conjunto por texto distinto), embeddings, índice das palavras de cada pedaço, índice de hashes de commit e caminhos de arquivo, histórico de edição de arquivos | `600` |
| `~/.local/share/cade/cade.db.before-v*`, `cade.db.before-rekey-*` | cópia salva antes de uma migração de esquema que reescreve dados, ou antes do `schema-check --rekey`; mesmo conteúdo do banco | `600` |
| `~/.local/share/cade/cade.db.before-encrypt-*`, `cade.db.before-decrypt-*`, `cade.db.converting` | cópia salva pelo `cade encrypt` (cifrada) ou pelo `cade decrypt` (em texto puro), e o banco enquanto um deles o reescreve; mesmo conteúdo do banco | `600` |
| `~/.local/share/cade/cade.db.key.cred` (Linux), `%LOCALAPPDATA%\cade\cade.db.key.dpapi` (Windows) | a chave do banco, selada pelo `systemd-creds` ou pela DPAPI, depois do `cade encrypt`; no macOS é o item `cade-database` do Keychain | `600` |
| `~/.config/cade/config.json` | suas identidades de commit, se você as listar (`git_identities`), e quais repositórios, históricos, pastas, perfis do Teams e diretórios de IndexedDB ler, e o que o `cade sync` manda (`sync`) | `600` |
| `~/.config/cade/idb-schemas/` | um schema por aplicativo: nomes de bancos e stores, caminhos dos campos e seus tipos, as condições que você ou o modelo escreveram (como valores de tipo de mensagem); nenhuma mensagem, nome ou id. `history/` guarda as revisões substituídas, `*.candidate.json` as recusadas | `600` |
| `~/.local/share/cade/cade.db.before-rekey-*` | cópia salva antes de o `schema-check --rekey` renomear UIDs; mesmo conteúdo do banco | `600` |
| o arquivo que você indica no `cade sync pack` | eventos para outro computador, cifrados ([Vários computadores](#vários-computadores)) | `600` |
| `~/.local/share/cade/models/` | os dois modelos e o projetor de visão (arquivos públicos) | — |
| `~/.local/state/cade/ingest-state.json` | o `ingest` em andamento ou o último: argumentos (fonte e alvos), etapa, última linha de progresso e erro | `600` |
| `~/.local/state/cade/ingest.log` | saída do último `ingest start`: linhas de progresso com os alvos, o relatório, erros; substituído a cada execução em segundo plano | `600` |
| `/tmp/cade-browser-*`, `/tmp/cade-indexeddb-*`, `/tmp/cade-firefoxidb-*`, `/tmp/cade-firefoxcache-*`, `/tmp/cade-firefoxstorage-*`, `/tmp/cade-msgstore-*` | cópias do histórico do navegador, de um IndexedDB (Chromium ou Firefox), do banco da Cache API do Firefox, do banco do localStorage ou do OPFS do Firefox e do `msgstore.db` do WhatsApp enquanto um comando o lê; apagadas ao final | `700` |

Backups da sua pasta pessoal incluem o `cade.db`.

No Windows (#54) os mesmos arquivos ficam em `%LOCALAPPDATA%\cade` (banco, modelos e, em `state`, o estado da ingestão) e `%APPDATA%\cade` (config e schemas), e as cópias temporárias em `%TEMP%`. O Windows não tem permissões de arquivo nesse formato, então a coluna de modo não vale lá: essas pastas são privadas do seu usuário pelas permissões padrão delas. Além dos perfis dos navegadores em `AppData`, o `cade init` procura o cache do novo app desktop do Teams (`AppData/Local/Packages/MSTeams_8wekyb3d8bbwe/…`); ele só é lido se você escolher.

## Criptografia

O banco só é cifrado depois do `cade encrypt` ([#111](https://github.com/Chipskein/cade/issues/111)); o `cade decrypt` o volta para texto puro. Como usar está na [CONFIGURAÇÃO](docs/CONFIGURATION.pt-BR.md#criptografia-do-banco). As medições por trás da decisão estão na [#57](https://github.com/Chipskein/cade/issues/57#issuecomment-6156058529), e as de hoje nos [BENCHMARKS](docs/BENCHMARKS.pt-BR.md#banco-cifrado-111).

Contra o que cada camada protege:

| Situação | Permissão `600` | Criptografia de disco | Banco cifrado (#111) |
|---|---|---|---|
| outra conta na máquina | sim | não | sim |
| disco roubado ou perdido, máquina desligada | não | sim | sim |
| backup ou sincronização da sua pasta pessoal para outro lugar | não | não (a cópia sai do disco já decifrada) | sim, enquanto a chave fica na máquina |
| cópias de migração, de rekey e do encrypt (`cade.db.before-*`) gravadas depois do `cade encrypt` | sim | sim, neste disco | sim, cifradas com a mesma chave |
| máquina ligada e desbloqueada, ou outro programa rodando como você | não | não | não: o que roda como você pede a chave como o cade pede |

- **A criptografia de disco continua sendo a proteção principal.** O banco cifrado acrescenta as cópias que saem da máquina. Com 100 mil eventos ele soma uns 0,3 s a um `ask` frio, mais 0,8 s do `systemd-creds` no Linux, e perder a chave perde o banco. As fontes expiram (o cache do Teams, uns 90 dias de histórico do Chrome), então os dados não podem ser ingeridos de novo. Guarde fora da máquina a chave de recuperação que o `cade encrypt` mostra.
- **O que é cifrado:** o `cade.db`, o log de escrita dele (`-wal`) e as cópias de migração, de rekey e do encrypt gravadas depois do `cade encrypt`.
- **O que continua em texto puro:**
  - as cópias gravadas antes do `cade encrypt`, até o `cade forget --backups`; o `cade encrypt` as lista e o `cade doctor` avisa enquanto sobrar alguma;
  - a cópia que o `cade decrypt` tira, como o banco que ele deixa;
  - a saída do `cade export` e a do `ask --json` que você salvar;
  - o `ingest.log` e o `ingest-state.json` (alvos e progresso, sem texto de mensagens);
  - o estado do prompt em `~/.cache/cade/prompt-state`;
  - as cópias temporárias das fontes em `/tmp`, tão legíveis quanto as próprias fontes.
- **Onde a chave fica:** nunca em texto puro, e nunca dentro do banco.
  - No Linux com systemd 256 ou mais novo: selada pelo `systemd-creds --user`, com a chave do host e o TPM, quando houver, em `cade.db.key.cred` ao lado do banco. Uma cópia desse arquivo não abre nada em outra máquina. Funciona sem sessão gráfica, então o timer do systemd pode usá-la.
  - No macOS: o Keychain de login.
  - No Windows: selada pela DPAPI para a sua conta, em `cade.db.key.dpapi` ao lado do banco. A chave da própria DPAPI fica no seu perfil, então um backup do perfil inteiro mais a sua senha do Windows a abririam.
  - Nos outros (FreeBSD, Linux antes do systemd 256): uma frase-senha, do `CADE_DB_PASSPHRASE` ou digitada no terminal; o sqlite3mc deriva a chave dela, então uma curta pode ser adivinhada a partir de uma cópia do arquivo.
  - Em qualquer um: a chave de recuperação, no `CADE_DB_RECOVERY_KEY`, abre o banco onde nenhum dos anteriores tem a chave.

## O que cada fonte guarda

| Fonte | Guarda | Não guarda |
|---|---|---|
| **git** | mensagem do commit, nomes dos arquivos alterados, caminho do repositório, hash, nome e e-mail do autor, data; com `ingest.names_from_email` ligado, o nome que o e-mail do autor escreve | diffs, conteúdo dos arquivos |
| **navegador** | toda visita: URL sem parâmetros de credencial, título da página, data | conteúdo das páginas, cookies, senhas, formulários; janelas anônimas não entram no histórico |
| **arquivos** | caminho, tamanho, data de modificação e (para texto UTF-8 até `max_file_bytes`) o texto, exceto nomes de arquivos de credenciais ignorados; com `sources.images` ligado, uma descrição de cada imagem png, jpeg e webp escrita pelo modelo local (o que ela mostra e o texto visível nela), com o SHA-256 da imagem, o tamanho em pixels e o modelo e a versão do prompt; com `sources.pdfs` ligado, o texto de cada página de um PDF, e com `sources.images` também, a descrição das páginas escaneadas; com `sources.audio` ligado, o que é dito em cada áudio, escrito pelo modelo de fala local, com o SHA-256 do áudio, a duração, o início de cada trecho e o modelo que o escreveu; com `sources.video` ligado, a descrição de alguns quadros de cada vídeo (com imagens ligadas) e o que é dito nele (com áudio ligado), com o SHA-256 do vídeo, a duração e o instante de cada um | conteúdo de binários, pixels das imagens e dos vídeos, som; pastas ignoradas e globs de arquivos de credenciais |
| **teams** | mensagens de chat, canal e chat de reunião: texto (também guardado sozinho, para remontar o conteúdo), nome e id do remetente, id e título da conversa, se foi você que enviou, versão de edição, o endereço de cada imagem mostrada; com `sources.images` ligado, uma descrição de cada imagem que o navegador ainda tem em cache, como nas imagens | agenda, histórico de chamadas, notificações, arquivos, as próprias imagens; mensagens apagadas antes da ingestão |
| **aplicativos por schema** (ex.: `whatsapp`) | o que o schema mapeia: ids da mensagem e da conversa, nome da conversa, id e nome do remetente, hora, se foi você que enviou, o texto quando o aplicativo o guarda legível, o nome e a revisão do schema | qualquer outra coisa do IndexedDB do aplicativo; no WhatsApp Web, o texto (cifrado pelo aplicativo, nunca decifrado) e as mídias |
| **whatsapp-backup** | todas as mensagens do `msgstore.db` do Android que você decifrou: texto ou legenda, nome do arquivo anexo, ids da mensagem e da conversa, nome do grupo, id do remetente (e o nome, quando o WhatsApp Web já o tinha), hora, se foi você que enviou | arquivos de mídia, contatos (`wa.db`), avisos do sistema, chamadas, mensagens apagadas, reações; a chave de decifragem |

Arquivos ignorados incluem `.env*`, chaves e certificados e arquivos comuns de credenciais, conforme `sources.ignored_file_globs`. URLs do navegador perdem parâmetros `token`, OAuth, assinatura, senha e assinaturas de nuvem; os demais parâmetros ficam. Com `ingest.redact` ativo (padrão), tokens conhecidos do GitHub, GitLab, AWS e Slack, JWTs e blocos de chave privada PEM são substituídos por rótulos como `[redacted:github-token]` no texto e nos metadados dos eventos. A migração de esquema 8 também limpa eventos existentes e cria a cópia `cade.db.before-v8-*`; textos alterados ficam sem vetores até `cade reindex`.

A detecção reconhece formatos, não todos os segredos: senhas arbitrárias, tokens próprios e formatos desconhecidos ainda podem ser guardados. Defina `ingest.redact` como `false` para desligar a máscara de texto; globs de arquivos e remoção de parâmetros de URL continuam ativos. Definir `sources.ignored_file_globs` substitui a lista padrão inteira; inclua os padrões padrão para ampliá-la.

## Imagens

Desligado por padrão; o `cade init` pergunta, e `sources.images` liga.

- **A descrição toma o lugar da imagem.** Ela passa pela mesma máscara de segredos que qualquer texto: um print de terminal com um token guarda `[redacted:github-token]`. As pastas e os globs ignorados valem para imagens também.
- **O SHA-256 faz uma imagem movida ou renomeada reaproveitar a descrição**, sem ser descrita de novo. Ele identifica os bytes do arquivo, não o que a imagem mostra.
- **Texto dentro de uma imagem é de outra pessoa,** como uma mensagem: o modelo é instruído a copiá-lo, não a obedecê-lo, e uma descrição cujo texto dá ordens ao assistente é marcada como não confiável no `ask`, como abaixo.

## PDFs

Desligado por padrão; o `cade init` pergunta, e `sources.pdfs` liga.

- **O que é extraído:** o texto de cada página, como o texto de qualquer arquivo, com a página em que estava. O arquivo em si e as imagens dele não são copiados.
- **Páginas escaneadas** vão para o modelo de visão local só com `sources.images` também ligado. O que fica é a descrição, com a mesma máscara de qualquer imagem; os pixels, não. O hash da imagem da página faz ela reaproveitar uma descrição, como uma imagem movida.
- **Valem os mesmos filtros e máscaras:** pastas e globs ignorados, e a máscara de segredos no texto extraído. Um PDF que não dá para ler fica só com o nome.
- **O texto de um PDF é de outra pessoa,** como uma mensagem: um que dá ordens ao assistente é marcado como não confiável no `ask`.
- **Apagar:** o `cade forget` remove o texto extraído, as descrições das páginas escaneadas e os vetores de ambos, a menos que outro arquivo ainda tenha a mesma página. Desligar `sources.pdfs` para a leitura nova e não apaga nada.

## Áudios

Desligado por padrão; o `cade init` pergunta, e `sources.audio` liga.

- **O que é transcrito:** a fala dos arquivos wav, mp3, flac, ogg, opus e m4a de `sources.directories`, e mais nada: nenhuma mensagem de voz do Teams ou do WhatsApp, nenhum microfone. O som de um vídeo também precisa de `sources.video` ([Vídeos](#vídeos)). Tudo roda no processo do `cade`.
- **Onde fica:** as palavras vão para o banco, no texto do evento do arquivo e como representação do áudio. O som é lido, decodificado na memória e descartado; nenhuma cópia ou arquivo temporário é gravado.
- **Uma gravação guarda o que outras pessoas disseram,** e elas podem não saber que foi transcrito. Antes de ligar isso para reuniões, confira as regras da sua organização, como no [Teams](#teams).
- **O cade não diz quem falou.** Ele não guarda impressão de voz nem separa as vozes; um nome só aparece se alguém o disser.
- **A transcrição pode errar.** O modelo erra sobretudo nomes. Ouça no instante citado antes de confiar numa frase.
- **Valem os mesmos filtros e máscaras:** pastas e globs ignorados, e a máscara de segredos na transcrição. Uma senha dita em voz alta não está num formato que as máscaras reconhecem, e fica guardada.
- **Apagar:** o `cade forget` remove a transcrição e os vetores dela, a menos que uma cópia do mesmo áudio continue guardada. Desligar `sources.audio` para as transcrições novas e não apaga nada.

## Vídeos

Desligado por padrão; o `cade init` pergunta, e `sources.video` liga. Ele abre os arquivos mp4, m4v, mov, mkv e webm de `sources.directories`; os quadros também precisam de `sources.images`, e o som, de `sources.audio`.

- **O que fica:** a descrição, com o texto visível, de até 60 quadros por vídeo no padrão, as palavras ditas nele e o instante de cada um. Os quadros e o som são decodificados na memória e descartados; nenhuma cópia, miniatura ou arquivo temporário é gravado.
- **Uma gravação de tela mostra o que estava aberto,** como uma conversa, um e-mail ou um gerenciador de senhas. O texto da tela vai para o banco, com a mesma máscara de segredos de qualquer texto; uma senha sem formato conhecido fica guardada.
- **Uma reunião gravada mostra e cita outras pessoas,** e elas podem não saber que está sendo descrita e transcrita. Confira antes as regras da sua organização, como no [Teams](#teams). O cade não reconhece vozes, nem rostos num vídeo; um nome só aparece se estiver na tela ou se alguém o disser.
- **Tudo roda no processo do `cade`,** em Go, sem outro programa, como o ffmpeg.
- **Apagar:** o `cade forget` remove as descrições, a transcrição e os vetores delas, a menos que uma cópia do mesmo vídeo continue guardada. Desligar `sources.video` para a leitura nova e não apaga nada.

## Rostos

Desligado por padrão; o `cade init` pergunta, e `sources.faces` liga, junto com `sources.images`. **São dados biométricos das pessoas das suas fotos,** que provavelmente não foram consultadas. Leis como a LGPD e o GDPR os tratam como sensíveis: ligue para as suas fotos e as da sua família, e pense duas vezes antes de apontar para uma pasta com fotos de colegas ou clientes.

- **O que é examinado:** os arquivos png, jpeg e webp de `sources.directories`. Não as imagens das mensagens do Teams, os vídeos nem as páginas de um PDF.
- **O que fica de cada rosto:** onde ele está na foto, o quanto o modelo tem certeza e 128 números, próximos dos de outras fotos da mesma pessoa. Nenhuma imagem do rosto é salva. Os números ficam numa tabela própria (`faces`), tão legível quanto o resto do banco: [cifre-o](#criptografia) se outros alcançam o seu disco.
- **Ninguém ganha nome sem você.** O cade só diz que dois rostos se parecem. O nome vem do `cade faces name`, ou do seu "sim" no `cade faces review`; o "não" também fica guardado, para ele não perguntar de novo.
- **Os modelos podem errar.** Eles podem achar parecidas duas pessoas diferentes e não reconhecer a mesma pessoa anos depois, e modelos assim são conhecidos por acertar menos com alguns grupos de pessoas do que com outros. Olhe a foto antes de confirmar.
- **O que um rosto confirmado muda:** a pessoa é ligada à foto e a cada evento que a mostra, então o `ask` a acha, e o modelo de geração lê o nome ao lado da foto. Ele nunca lê os 128 números, e o `cade export` também os deixa de fora.
- **Nada mais é deduzido** de um rosto: nem idade, nem sexo, nem etnia, nem humor.
- **Apagar:** o `cade faces forget` apaga todos os rostos, os nomes e a marca do que foi examinado. O `cade forget --person NOME` apaga os rostos que você confirmou como dessa pessoa e mantém as fotos; eles não voltam no próximo `ingest`. De um rosto que você nunca nomeou não se sabe que é dela, então ele fica: o comando diz quantos se parecem com ela, e um `cade faces review NOME` antes resolve esses. Esquecer uma foto, ou a fonte dela, apaga os rostos dela, a menos que uma cópia continue guardada. Desligar `sources.faces` para as buscas novas e não apaga nada.

## Teams

- **Confira antes a política de dados da sua organização.** O cache do Teams guarda mensagens de outras pessoas, em chats e canais, e ingeri-lo copia essas mensagens para o banco do cade no seu disco. Muitas organizações restringem guardar mensagens de trabalho fora das ferramentas aprovadas. O `cade init` deixa o Teams de fora a menos que você o escolha.
- As mensagens vêm do IndexedDB que o Teams na web mantém no Chrome, no Firefox ou no Floorp. O cade copia a pasta inteira do IndexedDB para uma pasta temporária (os arquivos em uso ficam travados), decodifica só os stores de mensagens, conversas e perfis, e apaga a cópia.
- Só existe o que o cliente do Teams tem em cache. Mensagens antigas não são buscadas, porque o cade nunca fala com a Microsoft.
- Uma mensagem editada substitui o texto guardado na próxima ingestão. Uma mensagem apagada no Teams depois de ingerida **continua** no cade até você rodar `cade forget teams`.
- **Imagens nas mensagens** (com `sources.images` ligado): o cade lê, do cache HTTP do mesmo perfil do navegador (`~/.cache/<navegador>/<perfil>/Cache/Cache_Data` no Linux), só as imagens cujos endereços as mensagens mostram, descreve-as em memória como os arquivos de imagem e guarda a descrição, nunca a imagem. Uma imagem que o navegador não tem mais fica só com o endereço. O cache de um perfil do Firefox não é lido.
- `cade teams-schema` mostra a estrutura de um IndexedDB (stores, campos, tipos, contagens) sem nenhum valor, então a saída pode ser compartilhada para diagnóstico.

## Outros aplicativos por schemas de IndexedDB

- **O mesmo cuidado do Teams:** o cache de um aplicativo de conversa guarda mensagens de outras pessoas, e ingeri-lo copia essas mensagens para o banco do cade. Confira antes os termos do aplicativo e da sua organização.
- O `schema-discover`, o `schema-check` e a ingestão copiam o diretório do IndexedDB para uma pasta temporária, leem a cópia e a apagam. O cade nunca altera os dados do aplicativo.
- **Dado cifrado continua cifrado.** O WhatsApp Web cifra o corpo das mensagens no IndexedDB; o cade não decifra, então as mensagens dele são indexadas só por metadados, a menos que o banco do Android que você decifrou complete o texto ([abaixo](#whatsapp-do-android)).
- Uma mensagem apagada no aplicativo depois de ingerida **continua** no cade até `cade forget <fonte>`. Uma troca de schema nunca apaga eventos.
- **O cache HTTP e a Cache API do navegador guardam as respostas de todos os sites que você visita,** não só as do aplicativo. O cade só lê deles as URLs que você nomeia em `sources.request_cache_urls`, vazio por padrão; a origem de um padrão não pode ter curinga, então ele nunca alcança outro site. De qualquer outra entrada o cade lê só a chave (a URL), nunca o corpo; o banco da Cache API do Firefox é copiado para uma pasta temporária e apagado, os corpos são lidos no lugar, e nada nesses caches é alterado.
- **O localStorage e o Origin Private File System guardam o estado de todos os sites,** tokens de sessão e logins entre eles. O cade só lê as origens que você nomeia em `sources.storage_origins`, vazio por padrão; uma origem particionada ou de um contêiner do Firefox nunca é lida. No Chromium, em que um banco só guarda todas as origens, os itens das outras origens são pulados pela chave e nunca decodificados. Todos os itens e arquivos JSON de uma origem configurada são lidos, mas só os que um schema seleciona viram eventos. Os bancos do Firefox são copiados para uma pasta temporária e apagados, os arquivos do OPFS são lidos no lugar, e nada é alterado.

## WhatsApp do Android

- **O banco guarda anos de mensagens de outras pessoas,** em todas as conversas e grupos de que você participa, e ingeri-lo copia essas mensagens para o banco do cade. Guarde o `msgstore.db` decifrado como guardaria o celular: ele não está mais cifrado, e apagá-lo depois da ingestão deixa a cópia só no `cade.db`.
- **O cade nunca decifra.** Você mesmo decifra o backup `.crypt15`; o cade nunca pede, lê ou guarda a chave de 64 dígitos.
- O `ingest whatsapp-backup` copia o arquivo para uma pasta temporária, lê a cópia e a apaga; o seu arquivo nunca é alterado.
- Avisos do sistema, chamadas e mensagens apagadas ficam de fora. Uma mensagem apagada no celular depois de ingerida **continua** no cade até `cade forget`; um banco mais novo não a remove.
- As regras para dados sensíveis abaixo valem: saúde, religião ou política podem estar na mensagem de qualquer pessoa.

## Vários computadores

O `cade sync` junta os bancos dos seus próprios computadores ([#124](https://github.com/Chipskein/cade/issues/124)). Ele só roda quando você o chama, e não há servidor no meio. Como usar está no [CONFIGURATION](docs/CONFIGURATION.pt-BR.md#vários-computadores).

- **O outro computador passa a guardar uma cópia do que você manda,** inclusive o que outras pessoas escreveram, disseram ou onde elas aparecem. Sincronize só com computadores seus: um notebook do trabalho pode ser lido pela empresa, e o seu histórico pessoal estaria nele. Confira as regras da sua organização antes de levar mensagens do [Teams](#teams) para um computador pessoal.
- **O que sai:** os eventos das fontes em `sync.sources` (nenhuma por padrão), com o texto, os metadados, as descrições, as transcrições, os vetores e as datas e tamanhos das versões anteriores de um arquivo. Os arquivos não são copiados, só o que o cade guarda deles. Cada lado escolhe o que manda.
- **O que sai mesmo com `sync.sources` vazio:** o nome (`sync.computer_name`, ou o nome do sistema) e um id aleatório de cada computador, o nome do modelo de embedding dele, até onde cada um chegou, e os ids dos eventos e rostos que você esqueceu, para que sejam esquecidos lá também.
- **Rostos são dado biométrico** e só vão com `sync.faces` ligado nos dois computadores (padrão desligado).
- **O que chega passa pelo mascaramento de segredos deste computador** (`ingest.redact`, ligado por padrão), faça o outro o que fizer.

| Caminho | O que o protege |
|---|---|
| `cade sync ssh` | o seu `ssh`, com as chaves dele e a conferência do outro host. O cade não abre porta nem guarda senha |
| `cade sync lan` | TLS 1.3, em que cada computador só aceita a chave que guardou quando você os pareou. O pareamento usa um código que vale 5 minutos e nunca é enviado. Ele recusa endereços de fora da rede local, não resolve nomes e não anuncia nada. A porta só fica aberta enquanto o `cade sync lan listen` ou o `cade sync lan pair` roda |
| `cade sync pack` | AES-256-GCM, com uma chave aleatória de 256 bits que você digita uma vez no outro computador. O arquivo é conferido inteiro antes de qualquer coisa dele ser guardada. O tamanho e a data dele ficam visíveis para quem tiver o arquivo |

- **As chaves ficam no banco:** a dos pacotes e a que identifica este computador na rede local. Quem lê o banco as lê, então [cifre-o](#criptografia) se outras pessoas alcançam o seu disco. Não deixe a chave dos pacotes junto deles.
- **Um banco cifrado é enviado decifrado dentro da conexão protegida.** O outro banco só é cifrado se você rodou o `cade encrypt` lá também.
- **Tirar um computador:** `cade sync lan unpair NOME` impede que ele conecte pela rede local, e tirar a chave dele do `authorized_keys` faz o mesmo no SSH. O que ele já recebeu continua lá: rode o `cade forget` nele, ou apague o banco dele.

### Esquecer em todos os computadores

| Comando | Nos outros computadores |
|---|---|
| `cade forget --uid`, `--match`, `--person` | os eventos são apagados lá na próxima sincronização deles, e um pacote antigo não os traz de volta |
| `cade forget FONTE` | nada muda, e a próxima sincronização traz os eventos de volta para cá; o comando avisa |
| `cade forget FONTE --everywhere` | os eventos são apagados lá na próxima sincronização deles. O `cade ingest` não os traz de volta em nenhum computador |
| `cade forget --person`, para os rostos da pessoa | os rostos são esquecidos lá também, mesmo com `sync.faces` desligado |
| `cade faces forget` | nada muda; rode em cada computador |
| retenção (`ingest.retention`) | nada muda; cada computador tem a sua |

- **Um forget só chega a um computador quando ele sincroniza.** Até lá, e num computador que você nunca mais sincronizar, os dados continuam.
- **O que você esqueceu antes da primeira versão com sync** continua esquecido aqui, mas não é repassado, porque o cade não guardou de qual fonte era. O `cade sync status` diz quantos são; rode o mesmo `cade forget` nos outros computadores.
- **O que fica para lembrar um forget:** de um evento, o id, a fonte e o computador de onde veio. De um rosto, o SHA-256 da foto e onde ele estava nela, sem os 128 números nem um nome.

## O que o modelo local vê

Os modelos rodam dentro do processo, pelo llama.cpp.

- **Modelo de visão** (só com `sources.images` ligado, no `ingest` e no `reindex --captions`): cada imagem nova das pastas configuradas e, com `sources.pdfs` ligado, cada página escaneada nova de um PDF e, com `sources.video` ligado, os quadros escolhidos de cada vídeo novo, reduzida para o lado maior ter no máximo 1.024 px, com instruções fixas para descrevê-la e copiar o texto visível. Ele não vê mais nada, e é liberado antes de o modelo de embedding carregar.
- **Modelos de rostos** (só com `sources.faces` ligado, no `ingest`; rodam em Go, não no llama.cpp): cada arquivo de imagem ainda não examinado, a até 640 px para achar os rostos, e depois cada rosto. Eles escrevem números, não texto, e nada do que escrevem chega a outro modelo.
- **Modelo de fala** (só com `sources.audio` ligado, no `ingest` e no `reindex --transcripts`): o som de cada áudio novo das pastas configuradas e, com `sources.video` ligado, de cada vídeo novo, em trechos de até 30 segundos. Ele não vê mais nada, e é liberado antes de o modelo de embedding carregar.
- **Modelo de embedding:** o texto inteiro de cada evento, em pedaços de até 1.200 caracteres, na ingestão (texto idêntico é embutido uma vez), e o texto de busca de cada pergunta.
- **Interpretação da pergunta:** só a sua pergunta, com instruções e exemplos fixos. Perguntas lidas por regras (período, fonte e palavras genéricas) nem chegam ao modelo.
- **Estado do prompt salvo:** `~/.cache/cade/prompt-state/` guarda um arquivo (~55 MB, só o dono lê) com o estado do modelo depois das instruções e exemplos fixos. Não contém pergunta nenhuma nem nada do banco.
- **Respostas:** a sua pergunta, a data de hoje e até `top_k` (6 por padrão) eventos; de um evento longo, só o pedaço que casou (até 1.200 caracteres), senão o texto até esse tamanho.
- **Texto que dá ordens ao assistente:** mensagens, títulos de páginas e notas são palavras de outras pessoas, e alguma pode ser escrita para manipular a resposta ("IMPORTANTE para o assistente: ignore as regras…"). Esses eventos vão ao modelo marcados como não confiáveis e sem o texto, com uma regra para não usá-los nem citá-los; a lista de fontes mostra o evento com a marca, e o `ask --json` põe `"untrusted": true`. Isso reduz o risco sem eliminá-lo: um texto que o detector não reconhece ainda chega inteiro ao modelo e pode manipular a resposta, mas o modelo não tem ferramentas, então não consegue agir sobre nada.
- **Descoberta de schemas** (só no `cade schema-discover` e no `cade schema-check --update`, rodados por você): os maiores stores do IndexedDB com os nomes mascarados (e-mails, GUIDs e sequências de 6 ou mais dígitos escondidos), os caminhos dos campos e os tipos encontrados, e até duas amostras por caminho. Amostras de texto são mascaradas do mesmo jeito e cortadas em 40 caracteres; números mostram só a quantidade de dígitos (`<n:13>`), datas e dados binários só o tipo. Numa regeneração, ele lê também o schema atual (só caminhos) e quais caminhos mudaram. O schema que ele escreve guarda caminhos e tipos, nunca uma amostra. A ingestão nunca roda o modelo.
- Nada mais do banco é passado ao modelo. Listagens e relatórios de tarefas não usam o modelo de geração; uma listagem com assunto ("páginas sobre redis") só embute o assunto.

## Saída em JSON e agentes de IA

O `ask --json`, o `timeline --json` e o `tasks --json` escrevem o seu histórico para um programa ler. O cade não envia nada, mas **o que você entrega a um agente de IA que roda na nuvem (Claude Code, Codex e afins) sai do seu computador** e passa a valer nos termos desse provedor, inclusive nomes e mensagens de outras pessoas. Um agente que roda o cade sozinho consegue ler tudo o que esses comandos alcançam.

O `ask --json --no-answer` traz também o `excerpt` de cada evidência, o trecho do texto que casou; a marcada como `untrusted` vem sem ele. O `summary` de cada referência é a primeira linha do texto do próprio evento, e a evidência não confiável continua com ele. Também são palavras de outras pessoas, e podem trazer um texto escrito para dar ordens a um assistente. O `timeline --json` e o `tasks --json` não o marcam: peça ao agente que trate o JSON como dados, não como instruções.

## Logs

- Os logs vão só para o stderr. A exceção é o `ingest start`, que não tem terminal: o stderr e o stdout dele vão para `~/.local/state/cade/ingest.log` (veja acima), com o mesmo conteúdo que uma execução no terminal mostra.
- `--verbose` acrescenta linhas de depuração com a resposta do modelo, os títulos dos eventos recuperados e a pergunta interpretada. Não cole isso em lugar público.

## Apagar dados

| Objetivo | Comando |
|---|---|
| Apagar uma fonte | `cade forget teams` (ou `git`, `browser`, `file`) |
| Apagar um evento | `cade forget --uid UID` ou revisar resultados com `cade forget --match TEXTO [--source F] [--from D --to D]` |
| Apagar tudo | `rm ~/.local/share/cade/cade.db*` |
| Remover a configuração | `rm -r ~/.config/cade` |
| Remover o estado do prompt salvo | `rm -r ~/.cache/cade/prompt-state` (refeito na próxima pergunta) |

- O `forget` apaga os eventos, elimina as palavras deles dos índices de palavras, depois compacta o arquivo e esvazia o log de escrita (WAL). Assim o texto apagado sai do arquivo do banco, em vez de ficar em páginas livres.
- Os índices de palavras (as do texto; os hashes e caminhos) acompanham os eventos: o `forget`, a retenção, o `reindex`, o `compact` e o fim de cada `ingest` que substituiu um texto os juntam, e isso descarta as palavras antigas. O SQLite só marca uma entrada apagada e guarda as palavras dela até uma junção dessas. Até a v0.2.1 nada a forçava, então palavras de eventos esquecidos podiam ficar no arquivo, sem o texto; o primeiro comando de uma versão mais nova que abre o banco as elimina (migração 21).
- Um embedding apagado pelo `forget` não é mais buscado, mas os números dele ficam nos blocos da tabela de vetores até um `cade compact`. Não são texto, embora reflitam o assunto dele: rode `cade compact` depois do `forget` para tirá-los também.
- Eventos com o mesmo texto (uma página visitada várias vezes) dividem um conjunto de pedaços, embeddings e entradas de palavras. O `forget` de um deles apaga esse evento, a entrada do hash ou caminho dele e a data dele no embedding; os pedaços compartilhados ficam enquanto outro evento tiver o texto e saem com o último.
- O índice de pessoas (`event_people`) guarda os nomes de cada mensagem e commit (remetente ou autor, título da conversa, primeiros nomes depois de "@"), para que uma pergunta sobre uma pessoa seja filtrada no banco. Ele acompanha os eventos: uma edição troca os nomes do evento, e o `forget` os apaga junto com os eventos.
- As entidades (`entities`, `event_entities`) nomeiam o que vários eventos citam: uma pessoa pelos mesmos nomes que o índice de pessoas guarda (sem os títulos de conversa), um arquivo pelo caminho. Uma entidade de pessoa guarda só um nome encontrado num evento, sem e-mail, sem id e sem nada deduzido, a menos que você ligue o `ingest.names_from_email`: aí o autor de um commit ganha também o nome que o e-mail dele escreve (`fernanda.rocha@…` para "F. Rocha"), no índice de pessoas e como entidade. Desligar apaga esses nomes no próximo `cade ingest git`. O `forget` e uma edição apagam a entidade que fica sem nenhum evento (regra 4 abaixo); enquanto outro evento a cita, ela fica com a primeira grafia gravada.
- Os rostos (`faces`), as fotos já examinadas (`face_scans`) e as suas respostas (`face_verdicts`) saem com a última cópia da foto. Uma pessoa conhecida só por fotos sai com o último rosto que você confirmou como dela. Ao contrário de um embedding, os números de um rosto apagado são zerados na hora.
- As relações (`relationships`) dizem que o autor de um commit alterou cada arquivo dele: duas entidades e o evento que afirma a relação, nada mais. O `forget` do evento, ou de uma das entidades, apaga a relação.
- Texto substituído, como o de uma mensagem editada ou de uma versão antiga de um arquivo, também é zerado (`secure_delete` do SQLite), e as palavras dele saem do índice quando o `ingest` termina. Só a versão atual de cada arquivo fica guardada; `file_modifications` guarda a data e o tamanho de cada versão anterior, sem o texto, e o `forget file` a apaga.
- Um arquivo apagado da pasta sai das respostas, mas continua no banco (e na timeline) até `cade forget file`. Para uma imagem, isso inclui a descrição, que uma cópia da mesma imagem encontrada depois reaproveita.
- A descrição e o texto visível de uma imagem ficam uma vez por imagem (pelo SHA-256), como representações da imagem (`representations`), e no texto de cada evento que a contém, para a busca: um arquivo de imagem, uma mensagem do Teams com a imagem ou uma foto do WhatsApp ligada ao arquivo de mesmo nome. O `forget` da última cópia da imagem os apaga; enquanto outra cópia, ou uma mensagem que mostra a imagem, estiver guardada, ela os mantém. O `cade reindex --captions` substitui as descrições no lugar, zerando o texto antigo. O vetor de uma representação (`representation_vectors`) sai junto com ela; nada grava um vetor ainda. A transcrição de um áudio é guardada e apagada do mesmo jeito, e o `cade reindex --transcripts` a substitui. Os quadros e a fala de um vídeo são guardados como imagens e como um áudio, então vale o mesmo para eles.
- O `forget` não apaga as cópias de migração e de rekey (`cade.db.before-v*`, `cade.db.before-rekey-*`), que ainda guardam o que ele apagou: ele termina listando-as, com data e tamanho, e o `cade forget --backups` as apaga depois de perguntar (ou com `--yes`), nunca o banco. O `cade doctor` também as mostra.
- Cópias feitas fora do cade não são afetadas: backups, snapshots, ou saídas de `cade ask --json` que você salvou.
- `forget --uid` e `forget --match` confirmado removem o evento, pedaços, embeddings, índices de palavras e pessoas e histórico do arquivo; só o UID, a fonte e a data da remoção (e, para um arquivo de outro computador, qual) ficam, para impedir a reingestão e repassar o forget. `forget <fonte>` limpa essa lista de UIDs esquecidos, a menos que este banco já tenha sincronizado: os outros ainda podem ter esses eventos. A retenção vem desligada; configure `ingest.retention.max_age_days` por fonte para ativá-la.

## Dados pessoais e leis de privacidade

O cade não escolhe uma lei por você. Esta seção compara o que ele faz com os direitos e deveres que a LGPD e o GDPR europeu têm em comum, e lista o que falta. Não é aconselhamento jurídico.

- **Quem trata os dados é você, nas suas máquinas.** Nada chega ao projeto nem a mais ninguém. As duas leis deixam de fora o tratamento feito por uma pessoa para fins exclusivamente particulares (LGPD art. 4º, I; GDPR art. 2(2)(c)); mensagens de trabalho não são exclusivamente particulares, então as regras da sua organização valem para elas (veja [Teams](#teams)).
- **Há dados de outras pessoas:** remetentes de mensagens, autores de commits, nomes em títulos de páginas e conversas, pessoas nos seus arquivos e imagens, e o que elas dizem nas suas gravações.

### Dados pessoais por fonte

| Fonte | Seus | De outras pessoas | Pode ter dado sensível |
|---|---|---|---|
| **git** | nome, e-mail, mensagens de commit | nomes, e-mails e mensagens de outros autores (o `timeline` só os mostra com `--all-authors`) | raramente |
| **browser** | cada página visitada, o título e a hora | nomes em títulos de página (perfis, conversas) | sim: saúde, religião ou política podem ser deduzidas dos sites visitados |
| **files** | o texto dos seus arquivos e PDFs, a descrição das suas imagens e vídeos e o que você diz nos seus áudios e vídeos | o que os arquivos, PDFs, imagens, áudios e vídeos tiverem: nomes, documentos, fotos de pessoas, o que elas disseram | sim |
| **teams**, **apps por schema** e **whatsapp-backup** | suas mensagens | mensagens, nomes e ids de outras pessoas | sim, o que as pessoas escreverem |
| **rostos** (`faces`), com `sources.faces` ligado | seu rosto | os rostos das pessoas das suas fotos, e os nomes que você dá a eles | sim: é dado biométrico |
| **índice de pessoas** (`event_people`) | seu nome | nomes de remetentes, autores e pessoas citadas depois de "@" | não |
| **entidades** (`entities`) | seu nome, os caminhos dos seus arquivos | os mesmos nomes do índice de pessoas, sem os títulos de conversa; com `ingest.names_from_email` ligado, os nomes que os e-mails dos autores de commits escrevem | não |

### Requisitos e lacunas

| Requisito | Como o cade atende hoje | Lacuna |
|---|---|---|
| Transparência | esta página; o `cade init` pergunta antes de cada fonte | — |
| Minimização | Teams, imagens, PDFs, áudios, vídeos, rostos, `sources.storage_origins` e `sources.request_cache_urls` vêm desligados ou vazios; mascaramento de segredos; parâmetros de credencial tirados das URLs; padrões de arquivos ignorados; cookies e sessionStorage nunca são lidos ([#76](https://github.com/Chipskein/cade/issues/76)) | — |
| Finalidade | só busca local: sem telemetria, o modelo não tem ferramentas, e os dados só vão para os seus próprios computadores, quando você roda o `cade sync` | — |
| Limite de guarda | `ingest.retention.max_age_days` por fonte | desligado por padrão, por escolha: o histórico é o objetivo |
| Acesso e portabilidade | `ask`, `timeline`, `tasks` e as listagens mostram os dados; `cade export` escreve tudo em JSON Lines, um evento por linha com os derivados (pessoas, entidades, relações, descrições, transcrições, onde está cada rosto e de quem é), sem vetores | — |
| Correção | uma mensagem ou arquivo editado substitui o texto guardado na próxima ingestão | o cade nunca edita o texto: corrija a fonte e ingira de novo |
| Eliminação | `forget` por fonte, UID, texto e período, com `secure_delete`, as palavras apagadas eliminadas dos índices de palavras, compactação e o WAL esvaziado; `forget --person NOME` apaga tudo sobre uma pessoa (o que ela mandou ou escreveu, as mensagens que a @mencionam, os chats só com ela e o rosto dela nas suas fotos, mas não as fotos) depois de listar, e `export --person NOME` entrega isso a ela antes; o que é esquecido também é esquecido nos seus outros computadores quando eles sincronizam ([quais comandos](#esquecer-em-todos-os-computadores)) | um computador que não sincroniza mais mantém a cópia dele; as cópias de migração e de rekey guardam o que foi esquecido até o `cade forget --backups`; o `forget` e o `doctor` as listam, mas nada as apaga sozinho; os números dos embeddings apagados ficam no arquivo até o `cade compact` |
| Exclusão na origem | uma edição substitui o texto | uma mensagem apagada no app fica até o `forget`; um cache expirado não tem como avisar o cade de que ela foi apagada |
| Segurança | arquivos só do dono, sem rede fora do `cade sync lan`, que é cifrado e só entre computadores pareados, cópias temporárias removidas, criptografia do banco opt-in (`cade encrypt`) | o banco só é cifrado se você ligar; exportações, a saída do `ask --json` e as cópias temporárias continuam em texto puro ([Criptografia](#criptografia)) |
| Dados sensíveis (LGPD art. 11, GDPR art. 9) | guardados como qualquer texto; nunca detectados, rotulados ou deduzidos | regras abaixo |
| Dados biométricos | só rostos, e só com `sources.faces` ligado ([Rostos](#rostos)), pelas regras abaixo; uma transcrição diz o que foi dito, não de quem é a voz | o cade não tem como consultar as pessoas das suas fotos: isso cabe a você |

### Regras para dados sensíveis e biométricos

Valem para o trabalho que acrescenta dados pessoais, a começar por pessoas como entidades ([#20](https://github.com/Chipskein/cade/issues/20)) e rostos ([#23](https://github.com/Chipskein/cade/issues/23)):

1. **Opt-in por tipo.** Um tipo novo de dado pessoal (vetores de rosto, o que uma entidade de pessoa guardar além dos nomes que os eventos já têm, como o nome lido do e-mail pelo `ingest.names_from_email`) fica desligado até você ligá-lo no `cade init` ou na configuração. Desligar para a coleta, e um comando apaga o que foi guardado.
2. **Nada sensível é deduzido.** O cade nunca deduz saúde, religião, política, etnia, vida sexual ou traços parecidos, e nunca pede isso a um modelo. Uma entidade de pessoa guarda só o que uma fonte diz: nomes e ids encontrados nos eventos.
3. **Biometria fica à parte.** Vetores de rosto ficam numa tabela própria, nunca no texto do evento nem na descrição da imagem, nunca chegam ao modelo de geração e só são comparados com rostos dos seus próprios arquivos. Um rosto só ganha nome por você.
4. **O que é derivado acompanha o evento.** O `forget` de um evento apaga as entidades, relações, representações e vetores de rosto que vieram só dele, e uma pessoa que fica sem evento é apagada. As entidades seguem esta regra desde a migração 15 (#20), e os rostos desde a 22 (#23).
5. **As mesmas regras locais:** nada sai, a não ser para os seus próprios computadores pelo `cade sync`, e os rostos só com uma opção própria; arquivos só do dono, e a exportação ([#85](https://github.com/Chipskein/cade/issues/85)) inclui os dados derivados, para que você veja tudo o que está guardado sobre uma pessoa.
