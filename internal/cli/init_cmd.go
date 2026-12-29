package cli

import (
	"context"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/chipskein/cade/internal/config"
	"github.com/chipskein/cade/internal/discovery"
	"github.com/chipskein/cade/internal/homepath"
	"github.com/chipskein/cade/internal/rootfs"
)

// runInit finds the browser histories, Teams caches and git repositories
// on this machine, asks which to include and writes the config: `cade
// init`. It reads names only, never content.
func runInit(_ context.Context, env commandEnv, args []string) error {
	language := env.language
	if len(args) != 0 {
		return fmt.Errorf(language.pick("cade init não recebe argumentos, recebido %q", "cade init takes no arguments, got %q"), args)
	}
	if _, err := fs.Stat(env.toolkit.RootFS, rootfs.Name(env.configPath)); err == nil {
		return fmt.Errorf(language.pick("a configuração %q já existe; edite-a ou rode `cade doctor`", "config %q already exists; edit it or run `cade doctor`"), env.configPath)
	}
	home, err := env.toolkit.HomeDir()
	if err != nil {
		return fmt.Errorf("locate home directory: %w", err)
	}
	// Written with "/" like every path init finds, so ContractHome
	// recognizes them under it on Windows too (#54).
	home = resolvePath(home, home)
	cfg := config.Defaults()
	cfg.Sources = env.askSources(newInitPrompt(env.toolkit.Stdin, env.stdout, language), home, cfg.Sources)
	if err := env.toolkit.WriteConfig(env.configPath, cfg); err != nil {
		return err
	}
	env.printInitSummary(cfg.Sources)
	return nil
}

// askSources fills the source lists from the user's choices, written as
// "~/..." like the defaults.
func (env commandEnv) askSources(prompt *initPrompt, home string, sources config.SourcesConfig) config.SourcesConfig {
	fsys, language := env.toolkit.RootFS, env.language
	browsers := contractAll(discovery.BrowserHistories(fsys, home, discovery.RootsFor(env.toolkit.OS)), home)
	sources.BrowserHistories = chooseFound(prompt, language.pick("Históricos de navegador", "Browser histories"), browsers, true)
	sources.TeamsIndexedDBDirs = chooseTeams(prompt, contractAll(discovery.TeamsCaches(fsys, home, discovery.RootsFor(env.toolkit.OS)), home))
	sources.GitRepositories = env.askRepositories(prompt, home, sources.IgnoredDirNames)
	folders := prompt.lines(language.pick("\nPastas de notas ou documentos a indexar, uma por linha (linha vazia termina):",
		"\nNote or document folders to index, one per line (an empty line ends):"))
	sources.Directories = contractAll(resolveAll(folders, home), home)
	sources.Images = len(sources.Directories) > 0 && prompt.confirm(language.pick(
		"\nDescrever as imagens (png, jpg, webp) dessas pastas com o modelo local, para achá-las pelo que mostram?\n"+
			"Leva ~2 s por imagem com GPU e ~20 s em CPU, até 50 por `cade ingest`. [s/N]: ",
		"\nDescribe the images (png, jpg, webp) in these folders with the local model, to find them by what they show?\n"+
			"Takes ~2 s per image on a GPU and ~20 s on a CPU, up to 50 per `cade ingest`. [y/N]: "))
	sources.PDFs = len(sources.Directories) > 0 && prompt.confirm(language.pick(
		"\nLer o texto dos PDFs dessas pastas, para achá-los por uma frase? [s/N]: ",
		"\nRead the text of the PDFs in these folders, to find them by a sentence? [y/N]: "))
	sources.Audio = len(sources.Directories) > 0 && prompt.confirm(language.pick(
		"\nTranscrever os áudios (wav, mp3, flac, ogg, m4a) dessas pastas com um modelo local, para achá-los pelo que foi dito?\n"+
			"A fala de outras pessoas também vai para o banco. Leva ~2 s por minuto de áudio com GPU e ~26 s em CPU,\n"+
			"e pede um modelo de 2,5 GB (`go tool mage speechModels`). [s/N]: ",
		"\nTranscribe the audios (wav, mp3, flac, ogg, m4a) in these folders with a local model, to find them by what was said?\n"+
			"What other people say goes into the database too. Takes ~2 s per minute of audio on a GPU and ~26 s on a CPU,\n"+
			"and needs a 2.5 GB model (`go tool mage speechModels`). [y/N]: "))
	sources.Video = askVideo(prompt, sources)
	sources.Faces = sources.Images && askFaces(prompt)
	return sources
}

// askVideo asks only with images or audio on: without either, nothing would be
// read from a video (#60).
func askVideo(prompt *initPrompt, sources config.SourcesConfig) bool {
	if !sources.Images && !sources.Audio {
		return false
	}
	return prompt.confirm(prompt.language.pick(
		"\nLer também os vídeos (mp4, mov, mkv, webm) dessas pastas: os quadros, com imagens ligadas, e a fala, com áudios ligados?\n"+
			"O que aparece e o que outras pessoas dizem na gravação vão para o banco. Uma hora de vídeo leva até ~4 min com GPU\n"+
			"e ~45 min em CPU, até 5 vídeos por `cade ingest`. [s/N]: ",
		"\nRead the videos (mp4, mov, mkv, webm) in these folders too: the pictures, with images on, and the speech, with audios on?\n"+
			"What is on screen and what other people say in a recording go into the database. An hour of video takes up to ~4 min\n"+
			"on a GPU and ~45 min on a CPU, up to 5 videos per `cade ingest`. [y/N]: "))
}

// askFaces says first that this keeps biometric data of other people, who did
// not agree to it, so nobody turns it on without knowing (PRIVACY; #23).
func askFaces(prompt *initPrompt) bool {
	return prompt.confirm(prompt.language.pick(
		"\nAchar os rostos nas fotos dessas pastas, para você dizer de quem são e achar as fotos de cada pessoa?\n"+
			"Isso guarda dados biométricos: números que reconhecem o rosto de outras pessoas, que não foram consultadas.\n"+
			"Eles ficam só neste computador, ninguém recebe nome sem você confirmar, e `cade faces forget` apaga tudo.\n"+
			"Pede dois modelos, 39 MB no total (`go tool mage faceModels`) e leva menos de 1 s por foto em CPU. [s/N]: ",
		"\nFind the faces in the photos of these folders, so you can say who they are and find each person's photos?\n"+
			"This keeps biometric data: numbers that recognize the faces of other people, who were not asked.\n"+
			"They stay on this computer, nobody is named without your word, and `cade faces forget` deletes it all.\n"+
			"Needs two models, 39 MB in all (`go tool mage faceModels`) and takes under 1 s per photo on a CPU. [y/N]: "))
}

// chooseFound asks about candidates, or says none were found.
func chooseFound(prompt *initPrompt, title string, candidates []string, includeAll bool) []string {
	if len(candidates) == 0 {
		fmt.Fprintf(prompt.out, "\n%s: %s\n", title, prompt.language.pick("nenhum encontrado", "none found"))
		return []string{}
	}
	return prompt.choose(title, candidates, includeAll)
}

// chooseTeams defaults to none: the cache holds other people's messages,
// which the user should include knowingly.
func chooseTeams(prompt *initPrompt, caches []string) []string {
	language := prompt.language
	if len(caches) != 0 {
		fmt.Fprintf(prompt.out, "\n%s\n", language.pick(
			"O Teams guarda mensagens de outras pessoas: confira a política de dados da sua organização antes de incluí-lo.",
			"Teams keeps other people's messages: check your organization's data policy before including it."))
	}
	return chooseFound(prompt, language.pick("Caches do Teams (web, no Chrome)", "Teams caches (web, in Chrome)"), caches, false)
}

func (env commandEnv) askRepositories(prompt *initPrompt, home string, skipped []string) []string {
	language := prompt.language
	root := prompt.line(language.pick("\nDiretório onde procurar repositórios git (ex.: ~/src; vazio pula): ",
		"\nDirectory to search for git repositories (e.g. ~/src; empty skips): "))
	if root == "" {
		return []string{}
	}
	found := discovery.GitRepositories(env.toolkit.RootFS, resolvePath(root, home), skipped)
	title := fmt.Sprintf(language.pick("Repositórios git em %s", "Git repositories in %s"), root)
	return chooseFound(prompt, title, contractAll(found, home), true)
}

var (
	historyNoun    = nounForms{"histórico", "históricos", "history", "histories"}
	teamsCacheNoun = nounForms{"cache do Teams", "caches do Teams", "Teams cache", "Teams caches"}
	repositoryNoun = nounForms{"repositório", "repositórios", "repository", "repositories"}
	folderNoun     = nounForms{"pasta", "pastas", "folder", "folders"}
)

// initSourcesLine counts what init configured: "Fontes: 1 histórico, …".
func initSourcesLine(sources config.SourcesConfig, language Language) string {
	return fmt.Sprintf(language.pick("Fontes: %s, %s, %s, %s.\n", "Sources: %s, %s, %s, %s.\n"),
		language.count(len(sources.BrowserHistories), historyNoun), language.count(len(sources.TeamsIndexedDBDirs), teamsCacheNoun),
		language.count(len(sources.GitRepositories), repositoryNoun), language.count(len(sources.Directories), folderNoun))
}

func (env commandEnv) printInitSummary(sources config.SourcesConfig) {
	language := env.language
	fmt.Fprintf(env.stdout, language.pick("\nConfiguração criada em %s (só o seu usuário lê).\n", "\nConfig written to %s (readable by your user only).\n"), env.configPath)
	fmt.Fprint(env.stdout, initSourcesLine(sources, language))
	fmt.Fprint(env.stdout, language.pick(
		"Próximos passos:\n  cade doctor        confere modelos, banco e caminhos\n  cade ingest all    importa as fontes\n",
		"Next steps:\n  cade doctor        checks models, database and paths\n  cade ingest all    imports the sources\n"))
}

// resolvePath makes a typed path absolute: "~" is home, a relative path
// is under the working directory. It writes "/", as the config and the
// database keep paths on every system (#54).
func resolvePath(path, home string) string {
	absolute, err := filepath.Abs(homepath.ExpandIn(path, home))
	if err != nil {
		return path
	}
	return filepath.ToSlash(absolute)
}

func resolveAll(paths []string, home string) []string {
	resolved := make([]string, len(paths))
	for i, path := range paths {
		resolved[i] = resolvePath(path, home)
	}
	return resolved
}

func contractAll(paths []string, home string) []string {
	contracted := make([]string, len(paths))
	for i, path := range paths {
		contracted[i] = config.ContractHome(path, home)
	}
	return contracted
}
