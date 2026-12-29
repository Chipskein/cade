package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/chipskein/cade/internal/config"
	"github.com/chipskein/cade/internal/listing"
	"github.com/chipskein/cade/internal/rootfs"
	"github.com/chipskein/cade/internal/storage"
)

// faceNumberMark separates a photo from the number of a face in it, as in
// "party.jpg#2".
const faceNumberMark = "#"

// photoTarget is a photo typed by the user; Number is 0 when they named no
// face.
type photoTarget struct {
	Path   string
	Number int
}

// photoTargetOf reads "party.jpg" or "party.jpg#2". A file whose own name ends
// like that is taken whole.
func (env commandEnv) photoTargetOf(typed string) (photoTarget, error) {
	path, err := filepath.Abs(config.ExpandHome(typed))
	if err != nil {
		return photoTarget{}, fmt.Errorf("locate photo %q: %w", typed, err)
	}
	if _, err := fs.Stat(env.toolkit.RootFS, rootfs.Name(path)); err == nil {
		return photoTarget{Path: path}, nil
	}
	mark := strings.LastIndex(path, faceNumberMark)
	if mark < 0 {
		return photoTarget{Path: path}, nil
	}
	number, err := strconv.Atoi(path[mark+len(faceNumberMark):])
	if err != nil || number < 1 {
		return photoTarget{Path: path}, nil
	}
	return photoTarget{Path: path[:mark], Number: number}, nil
}

// facesOfPhoto finds the photo by its content, so a copy anywhere names the
// same faces.
func (env commandEnv) facesOfPhoto(ctx context.Context, cfg config.Config, index storage.FaceIndex, target photoTarget) ([]storage.StoredFace, error) {
	hash, err := hashOfFile(env.toolkit.RootFS, target.Path)
	if err != nil {
		return nil, err
	}
	faces, searched, err := index.FacesOfImage(ctx, hash)
	if err != nil {
		return nil, err
	}
	if !searched {
		return nil, fmt.Errorf(env.language.pick("a foto %q ainda não foi examinada", "photo %q was not searched yet"), target.Path+env.howToSearch(cfg))
	}
	return faces, nil
}

func hashOfFile(files fs.FS, path string) (string, error) {
	file, err := files.Open(rootfs.Name(path))
	if err != nil {
		return "", fmt.Errorf("open photo %q: %w", path, err)
	}
	defer file.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, file); err != nil {
		return "", fmt.Errorf("read photo %q: %w", path, err)
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

// chosenFace is the face target names; without a number the photo must have
// just one, so a guess never names the wrong person.
func (env commandEnv) chosenFace(ctx context.Context, cfg config.Config, index storage.FaceIndex, target photoTarget) (storage.StoredFace, error) {
	faces, err := env.facesOfPhoto(ctx, cfg, index, target)
	if err != nil {
		return storage.StoredFace{}, err
	}
	switch {
	case len(faces) == 0:
		return storage.StoredFace{}, fmt.Errorf(env.language.pick("nenhum rosto em %q", "no face in %q"), target.Path)
	case target.Number == 0 && len(faces) == 1:
		return faces[0], nil
	case target.Number == 0:
		return storage.StoredFace{}, env.whichFace(faces, target)
	}
	chosen := slices.IndexFunc(faces, func(stored storage.StoredFace) bool { return stored.Number == target.Number })
	if chosen < 0 {
		return storage.StoredFace{}, fmt.Errorf(env.language.pick("não há rosto %d em %q; veja com `cade faces show`", "there is no face %d in %q; see them with `cade faces show`"), target.Number, target.Path)
	}
	return faces[chosen], nil
}

func (env commandEnv) whichFace(faces []storage.StoredFace, target photoTarget) error {
	lines := make([]string, len(faces))
	for i, stored := range faces {
		lines[i] = faceLine(stored, env.language)
	}
	example := fmt.Sprintf("%s%s%d", target.Path, faceNumberMark, faces[0].Number)
	return fmt.Errorf(env.language.pick("a foto tem %s; diga qual, como em %q:\n%s", "the photo has %s; say which, as in %q:\n%s"),
		env.language.count(len(faces), faceNoun), example, strings.Join(lines, "\n"))
}

// personToName is who a typed name means: someone already known, once the user
// agrees, or a new person. Several people stop it, as in `forget --person`.
func (env commandEnv) personToName(ctx context.Context, store storage.EventStore, index storage.FaceIndex, name string, samePerson bool) (string, error) {
	typed := listing.NameKey(name)
	if typed == "" {
		return "", fmt.Errorf(env.language.pick("nome %q sem letras", "name %q has no letters"), name)
	}
	known, err := knownPeople(ctx, store, index, name)
	if err != nil {
		return "", err
	}
	switch {
	case len(known) == 0 || slices.Contains(known, typed):
		return name, nil
	case len(known) > 1:
		return "", env.severalPeople(name, known)
	}
	same, err := env.confirm(samePerson, fmt.Sprintf(env.language.pick("Já existe %s. É a mesma pessoa? [s/N] ", "There already is %s. Is it the same person? [y/N] "), known[0]))
	if err != nil {
		return "", err
	}
	if same {
		return known[0], nil
	}
	return name, nil
}

// knownPeople are the name keys name matches among people of the events and
// people only photos know.
func knownPeople(ctx context.Context, store storage.EventStore, index storage.FaceIndex, name string) ([]string, error) {
	inEvents, err := store.PeopleNamed(ctx, name)
	if err != nil {
		return nil, err
	}
	inPhotos, err := index.PeopleWithFaces(ctx, name)
	if err != nil {
		return nil, err
	}
	known := append(slices.Clone(inEvents), inPhotos...)
	slices.Sort(known)
	return slices.Compact(known), nil
}

func (env commandEnv) severalPeople(name string, keys []string) error {
	return errors.New(env.language.pick(
		fmt.Sprintf("%q pode ser %s; use o nome completo", name, strings.Join(keys, ", ")),
		fmt.Sprintf("%q may be %s; use the full name", name, strings.Join(keys, ", "))))
}

// faceLine is "#2  no centro, embaixo  confiança 91%  Ana Prado".
func faceLine(stored storage.StoredFace, language Language) string {
	return fmt.Sprintf("#%d  %s  %s %.0f%%%s", stored.Number, facePlace(stored, language), language.pick("confiança", "confidence"),
		percentOf(stored.Confidence), nameSuffix(stored.Person))
}

func nameSuffix(person string) string {
	if person == "" {
		return ""
	}
	return "  " + person
}

// percentOf shows a similarity below 0, of unrelated faces, as 0.
func percentOf(share float64) float64 { return 100 * max(share, 0) }

// pictureThirds divides a photo to say where a face is in words.
const pictureThirds = 3

// facePlace says in which third of the photo, across and down, the middle of
// the face is.
func facePlace(stored storage.StoredFace, language Language) string {
	across := []string{language.pick("à esquerda", "left"), language.pick("no centro", "center"), language.pick("à direita", "right")}
	down := []string{language.pick("no alto", "top"), language.pick("no meio", "middle"), language.pick("embaixo", "bottom")}
	return across[thirdOf(stored.Box.X+stored.Box.Width/2)] + ", " + down[thirdOf(stored.Box.Y+stored.Box.Height/2)]
}

// thirdOf keeps a face that passes the border in the last third it touches.
func thirdOf(position float64) int {
	return min(max(int(position*pictureThirds), 0), pictureThirds-1)
}
