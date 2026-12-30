package video

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stashapp/stash/pkg/fsutil"
	"github.com/stashapp/stash/pkg/models"
)

const funscriptExt = "funscript"

// sidecarFlags may follow the language code in the name of a Sidecar file,
// for example film.en.forced.srt.
var sidecarFlags = []string{"forced", "sdh", "cc"}

// sidecarArtworkSuffixes are the artwork types that Kodi, Jellyfin and similar
// media servers append to the video name, for example film-poster.jpg.
var sidecarArtworkSuffixes = []string{
	"backdrop",
	"background",
	"banner",
	"characterart",
	"clearart",
	"clearlogo",
	"cover",
	"disc",
	"discart",
	"fanart",
	"keyart",
	"landscape",
	"logo",
	"poster",
	"thumb",
}

// PathFinder finds the file that Stash tracks at a path. It returns nil if
// there is none.
type PathFinder interface {
	FindByPath(ctx context.Context, path string, caseSensitive bool) (models.File, error)
}

// SidecarFinder finds the Sidecar files of videos on disk.
type SidecarFinder struct {
	Files PathFinder

	// Extensions are the extensions of Sidecar files, without a leading dot.
	// They may be compound, for example info.json. No files are found if empty.
	Extensions []string
	// VideoExtensions and GalleryExtensions are the extensions of media files,
	// which are never Sidecar files.
	VideoExtensions   []string
	GalleryExtensions []string

	// Funscripts includes the funscripts of the videos, under the same rules.
	Funscripts bool
}

// Find returns the Sidecar files of videos. deleted must have all videos that
// are deleted in the same operation, because a file that is shared by several
// videos is only deleted with the last of them. kept has the videos that are
// part of the operation but stay, so their files are reported as kept. Find
// must be called before any file is removed from disk or from the database.
//
// Videos in zip archives have no Sidecar files.
func (f SidecarFinder) Find(ctx context.Context, deleted, kept []*models.VideoFile) (*models.SidecarFiles, error) {
	ret := &models.SidecarFiles{}
	if len(f.Extensions) == 0 {
		return ret, nil
	}

	for _, folder := range groupByFolder(deleted, kept) {
		if err := f.findInFolder(ctx, folder, ret); err != nil {
			return nil, fmt.Errorf("finding sidecar files in %q: %w", folder.path, err)
		}
	}

	return ret, nil
}

// videoFolder has the videos of an operation that are in the same folder. All
// names are without their folder; a stem is a name without its extension.
type videoFolder struct {
	path string
	// stems has the stems of all videos of the operation
	stems map[string]struct{}
	// deleted has the names of the videos that are deleted
	deleted map[string]struct{}
	// remaining maps the stems of the videos that are not deleted to their name
	remaining map[string]string
}

func groupByFolder(deleted, kept []*models.VideoFile) []*videoFolder {
	var ret []*videoFolder
	byPath := make(map[string]*videoFolder)

	add := func(v *models.VideoFile) *videoFolder {
		path := filepath.Dir(v.Path)
		folder := byPath[path]
		if folder == nil {
			folder = &videoFolder{
				path:      path,
				stems:     make(map[string]struct{}),
				deleted:   make(map[string]struct{}),
				remaining: make(map[string]string),
			}
			byPath[path] = folder
			ret = append(ret, folder)
		}
		folder.stems[videoStem(v.Path)] = struct{}{}
		return folder
	}

	for _, v := range deleted {
		if v.ZipFileID == nil {
			add(v).deleted[filepath.Base(v.Path)] = struct{}{}
		}
	}
	for _, v := range kept {
		if v.ZipFileID == nil {
			add(v).remaining[videoStem(v.Path)] = filepath.Base(v.Path)
		}
	}

	return ret
}

// findInFolder adds the Sidecar files in folder to ret.
func (f SidecarFinder) findInFolder(ctx context.Context, folder *videoFolder, ret *models.SidecarFiles) error {
	entries, err := os.ReadDir(folder.path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}

	// videos on disk count even if Stash doesn't track them
	for _, e := range entries {
		name := e.Name()
		if _, deleted := folder.deleted[name]; deleted || !fsutil.MatchExtension(name, f.VideoExtensions) {
			continue
		}
		if _, found := folder.remaining[videoStem(name)]; !found && isFile(folder.path, e) {
			folder.remaining[videoStem(name)] = name
		}
	}

	for _, e := range entries {
		stems := f.candidateStems(e.Name())
		matches := slices.ContainsFunc(stems, func(stem string) bool {
			_, found := folder.stems[stem]
			return found
		})
		if !matches || !isFile(folder.path, e) {
			continue
		}

		path := filepath.Join(folder.path, e.Name())
		tracked, err := f.Files.FindByPath(ctx, path, true)
		if err != nil {
			return err
		}
		if tracked != nil {
			ret.Keep = append(ret.Keep, &models.KeptSidecarFile{
				Path:   path,
				Reason: models.SidecarKeepReasonTracked,
			})
			continue
		}

		if video, found := folder.remainingVideo(stems); found {
			ret.Keep = append(ret.Keep, &models.KeptSidecarFile{
				Path:   path,
				Reason: models.SidecarKeepReasonUsedByVideo,
				UsedBy: &video,
			})
			continue
		}

		ret.Delete = append(ret.Delete, path)
	}

	return nil
}

// remainingVideo returns the path of the first video with one of the stems
// that is not deleted.
func (f *videoFolder) remainingVideo(stems []string) (string, bool) {
	for _, stem := range stems {
		if name, found := f.remaining[stem]; found {
			return filepath.Join(f.path, name), true
		}
	}
	return "", false
}

// isFile returns true if e is a regular file or a link to one.
func isFile(folder string, e fs.DirEntry) bool {
	if e.Type()&fs.ModeSymlink != 0 {
		exists, _ := fsutil.FileExists(filepath.Join(folder, e.Name()))
		return exists
	}
	return e.Type().IsRegular()
}

// candidateStems returns the stems of all videos that a file with the given name
// can be a Sidecar file of.
func (f SidecarFinder) candidateStems(name string) []string {
	// these extensions can be changed after the Sidecar extensions were saved
	if fsutil.MatchExtension(name, f.VideoExtensions) || fsutil.MatchExtension(name, f.GalleryExtensions) {
		return nil
	}

	var ret []string
	if f.Funscripts {
		if stem, found := strings.CutSuffix(name, "."+funscriptExt); found {
			ret = append(ret, stem)
		}
	}

	for _, ext := range f.Extensions {
		// only f.Funscripts decides about funscripts, because the scene
		// deletion handles them itself
		if strings.EqualFold(ext, funscriptExt) {
			continue
		}

		stem, found := cutSuffixFold(name, "."+ext)
		if !found || stem == "" {
			continue
		}

		ret = append(ret, stem)
		if s, found := cutLanguage(stem); found {
			ret = append(ret, s)
		}
		if s, found := cutArtworkSuffix(stem); found {
			ret = append(ret, s)
		}
	}

	return ret
}

// cutLanguage removes a language code, optionally followed by a flag.
func cutLanguage(s string) (string, bool) {
	for _, flag := range sidecarFlags {
		if before, found := cutSuffixFold(s, "."+flag); found && IsValidLanguage(extension(before)) {
			s = before
			break
		}
	}

	lang := extension(s)
	if !IsValidLanguage(lang) {
		return "", false
	}
	return strings.TrimSuffix(s, "."+lang), true
}

func cutArtworkSuffix(s string) (string, bool) {
	for _, suffix := range sidecarArtworkSuffixes {
		if before, found := cutSuffixFold(s, "-"+suffix); found {
			return before, true
		}
	}
	return "", false
}

// cutSuffixFold is strings.CutSuffix ignoring case.
func cutSuffixFold(s, suffix string) (string, bool) {
	i := len(s) - len(suffix)
	if i < 0 || !strings.EqualFold(s[i:], suffix) {
		return s, false
	}
	return s[:i], true
}

// extension returns the extension of name without the dot.
func extension(name string) string {
	return strings.TrimPrefix(filepath.Ext(name), ".")
}

func videoStem(path string) string {
	name := filepath.Base(path)
	return strings.TrimSuffix(name, filepath.Ext(name))
}
