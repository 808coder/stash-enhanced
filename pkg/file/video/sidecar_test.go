package video

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/pkg/models"
)

// trackedFiles is the set of paths that Stash tracks.
type trackedFiles map[string]bool

func (t trackedFiles) FindByPath(_ context.Context, path string, _ bool) (models.File, error) {
	if t[path] {
		return &models.ImageFile{BaseFile: &models.BaseFile{Path: path}}, nil
	}
	return nil, nil
}

func newSidecarFinder(extensions ...string) SidecarFinder {
	return SidecarFinder{
		Files:             trackedFiles{},
		Extensions:        extensions,
		VideoExtensions:   []string{"mp4", "mkv"},
		GalleryExtensions: []string{"zip"},
	}
}

// createFiles creates empty files in a new folder and returns its path.
func createFiles(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, n := range names {
		require.NoError(t, os.WriteFile(filepath.Join(dir, n), nil, 0600))
	}
	return dir
}

func videoFile(path string) *models.VideoFile {
	return &models.VideoFile{BaseFile: &models.BaseFile{Path: path, Basename: filepath.Base(path)}}
}

func TestSidecarFinder_matching(t *testing.T) {
	tests := []struct {
		name       string
		extensions []string
		file       string
		want       bool
	}{
		{"same name", []string{"srt"}, "film.srt", true},
		{"extension not in the list", []string{"srt"}, "film.nfo", false},
		{"file extension case is ignored", []string{"srt"}, "film.SRT", true},
		{"list extension case is ignored", []string{"SRT"}, "film.srt", true},
		{"empty list", nil, "film.srt", false},

		{"compound extension", []string{"info.json"}, "film.info.json", true},
		{"compound extension, other case", []string{"info.json"}, "film.Info.JSON", true},
		{"simple extension", []string{"json"}, "film.json", true},
		{"simple extension does not match a compound one", []string{"json"}, "film.info.json", false},
		{"compound extension does not match a simple one", []string{"info.json"}, "film.json", false},

		{"two-letter language code", []string{"srt"}, "film.en.srt", true},
		{"three-letter language code", []string{"srt"}, "film.ger.srt", true},
		{"language code case is ignored", []string{"srt"}, "film.EN.srt", true},
		{"language code and forced", []string{"srt"}, "film.en.forced.srt", true},
		{"language code and sdh", []string{"srt"}, "film.en.sdh.srt", true},
		{"language code and cc", []string{"srt"}, "film.en.CC.srt", true},
		{"language code and another word", []string{"srt"}, "film.en.signs.srt", false},
		{"forced without a language code", []string{"srt"}, "film.forced.srt", false},
		{"not a language code", []string{"srt"}, "film.part2.srt", false},

		{"poster", []string{"jpg"}, "film-poster.jpg", true},
		{"fanart", []string{"jpg"}, "film-fanart.jpg", true},
		{"thumb", []string{"jpg"}, "film-thumb.jpg", true},
		{"artwork suffix case is ignored", []string{"jpg"}, "film-Poster.jpg", true},
		{"artwork suffix, extension not in the list", []string{"png"}, "film-poster.jpg", false},
		{"not an artwork suffix", []string{"jpg"}, "film-2.jpg", false},

		{"folder-wide nfo", []string{"nfo"}, "movie.nfo", false},
		{"folder-wide poster", []string{"jpg"}, "poster.jpg", false},
		{"longer name", []string{"srt"}, "film2.srt", false},
		{"name case differs", []string{"srt"}, "Film.srt", false},
		{"no name", []string{"srt"}, ".srt", false},

		{"video extension in the list", []string{"mkv"}, "film.mkv", false},
		{"gallery extension in the list", []string{"zip"}, "film.zip", false},
		{"funscript is not found by extension", []string{"funscript"}, "film.funscript", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := createFiles(t, "film.mp4", tt.file)

			got, err := newSidecarFinder(tt.extensions...).Find(context.Background(), []*models.VideoFile{videoFile(filepath.Join(dir, "film.mp4"))}, nil)
			require.NoError(t, err)

			var want []string
			if tt.want {
				want = []string{filepath.Join(dir, tt.file)}
			}
			assert.Equal(t, want, got.Delete)
			assert.Empty(t, got.Keep)
		})
	}
}

// findIn calls Find with videos given by name and returns the paths in the
// result relative to dir.
func findIn(t *testing.T, f SidecarFinder, dir string, deleted, kept []string) *models.SidecarFiles {
	t.Helper()

	toVideos := func(names []string) []*models.VideoFile {
		var ret []*models.VideoFile
		for _, n := range names {
			ret = append(ret, videoFile(filepath.Join(dir, n)))
		}
		return ret
	}
	rel := func(path string) string {
		ret, err := filepath.Rel(dir, path)
		require.NoError(t, err)
		return ret
	}

	got, err := f.Find(context.Background(), toVideos(deleted), toVideos(kept))
	require.NoError(t, err)

	ret := &models.SidecarFiles{}
	for _, p := range got.Delete {
		ret.Delete = append(ret.Delete, rel(p))
	}
	for _, k := range got.Keep {
		kk := *k
		kk.Path = rel(k.Path)
		if k.UsedBy != nil {
			usedBy := rel(*k.UsedBy)
			kk.UsedBy = &usedBy
		}
		ret.Keep = append(ret.Keep, &kk)
	}
	return ret
}

func usedBy(path, video string) *models.KeptSidecarFile {
	return &models.KeptSidecarFile{Path: path, Reason: models.SidecarKeepReasonUsedByVideo, UsedBy: &video}
}

func TestSidecarFinder_keepsTrackedFiles(t *testing.T) {
	dir := createFiles(t, "film.mp4", "film.nfo", "film-poster.jpg")
	f := newSidecarFinder("nfo", "jpg")
	f.Files = trackedFiles{filepath.Join(dir, "film-poster.jpg"): true}

	assert.Equal(t, &models.SidecarFiles{
		Delete: []string{"film.nfo"},
		Keep:   []*models.KeptSidecarFile{{Path: "film-poster.jpg", Reason: models.SidecarKeepReasonTracked}},
	}, findIn(t, f, dir, []string{"film.mp4"}, nil))
}

func TestSidecarFinder_sharedFiles(t *testing.T) {
	tests := []struct {
		name    string
		files   []string
		deleted []string
		kept    []string
		want    *models.SidecarFiles
	}{
		{
			"video with the same name on disk",
			[]string{"film.mp4", "film.mkv", "film.srt"},
			[]string{"film.mp4"}, nil,
			&models.SidecarFiles{Keep: []*models.KeptSidecarFile{usedBy("film.srt", "film.mkv")}},
		},
		{
			"video extension case is ignored",
			[]string{"film.mp4", "film.MKV", "film.srt"},
			[]string{"film.mp4"}, nil,
			&models.SidecarFiles{Keep: []*models.KeptSidecarFile{usedBy("film.srt", "film.MKV")}},
		},
		{
			"all sharing videos deleted",
			[]string{"film.mp4", "film.mkv", "film.srt"},
			[]string{"film.mp4", "film.mkv"}, nil,
			&models.SidecarFiles{Delete: []string{"film.srt"}},
		},
		{
			"video is not deleted",
			[]string{"film.mp4", "film.srt", "other.mp4", "other.srt"},
			[]string{"other.mp4"}, []string{"film.mp4"},
			&models.SidecarFiles{
				Delete: []string{"other.srt"},
				Keep:   []*models.KeptSidecarFile{usedBy("film.srt", "film.mp4")},
			},
		},
		{
			"video is not deleted and missing from disk",
			[]string{"film.srt"},
			nil, []string{"film.mp4"},
			&models.SidecarFiles{Keep: []*models.KeptSidecarFile{usedBy("film.srt", "film.mp4")}},
		},
		{
			"deleted video is missing from disk",
			[]string{"film.srt"},
			[]string{"film.mp4"}, nil,
			&models.SidecarFiles{Delete: []string{"film.srt"}},
		},
		{
			"name of another video ends in a language code",
			[]string{"film.mp4", "film.en.mp4", "film.srt", "film.en.srt"},
			[]string{"film.mp4"}, nil,
			&models.SidecarFiles{
				Delete: []string{"film.srt"},
				Keep:   []*models.KeptSidecarFile{usedBy("film.en.srt", "film.en.mp4")},
			},
		},
		{
			"unrelated video",
			[]string{"film.mp4", "film2.mp4", "film.srt", "film2.srt"},
			[]string{"film.mp4"}, nil,
			&models.SidecarFiles{Delete: []string{"film.srt"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := createFiles(t, tt.files...)
			assert.Equal(t, tt.want, findIn(t, newSidecarFinder("srt"), dir, tt.deleted, tt.kept))
		})
	}
}

func TestSidecarFinder_folders(t *testing.T) {
	dir := createFiles(t)
	for _, n := range []string{"a/film.mp4", "a/film.srt", "b/film.mkv", "b/film.srt"} {
		require.NoError(t, os.MkdirAll(filepath.Join(dir, filepath.Dir(n)), 0700))
		require.NoError(t, os.WriteFile(filepath.Join(dir, n), nil, 0600))
	}
	require.NoError(t, os.Mkdir(filepath.Join(dir, "a", "film.nfo"), 0700))

	got := findIn(t, newSidecarFinder("srt", "nfo"), dir, []string{"a/film.mp4", "missing/film.mp4"}, nil)

	assert.Equal(t, &models.SidecarFiles{Delete: []string{"a/film.srt"}}, got)
}

func TestSidecarFinder_ignoresVideosInZip(t *testing.T) {
	dir := createFiles(t, "archive.zip")
	zipID := models.FileID(1)
	inZip := videoFile(filepath.Join(dir, "archive.zip", "film.mp4"))
	inZip.ZipFileID = &zipID

	got, err := newSidecarFinder("srt").Find(context.Background(), []*models.VideoFile{inZip}, []*models.VideoFile{inZip})

	require.NoError(t, err)
	assert.Equal(t, &models.SidecarFiles{}, got)
}

func TestSidecarFinder_links(t *testing.T) {
	dir := createFiles(t, "film.mp4", "subtitles")
	if err := os.Symlink(filepath.Join(dir, "subtitles"), filepath.Join(dir, "film.srt")); err != nil {
		t.Skipf("symbolic links are not supported: %v", err)
	}
	require.NoError(t, os.Symlink(filepath.Join(dir, "missing"), filepath.Join(dir, "film.en.srt")))

	assert.Equal(t, &models.SidecarFiles{Delete: []string{"film.srt"}},
		findIn(t, newSidecarFinder("srt"), dir, []string{"film.mp4"}, nil))
}

func TestSidecarFinder_funscripts(t *testing.T) {
	names := []string{"film.mp4", "film.funscript", "film.en.funscript", "film.srt", "other.mp4", "other.mkv", "other.funscript"}

	t.Run("included", func(t *testing.T) {
		dir := createFiles(t, names...)
		f := newSidecarFinder("srt")
		f.Funscripts = true

		assert.Equal(t, &models.SidecarFiles{
			Delete: []string{"film.funscript", "film.srt"},
			Keep:   []*models.KeptSidecarFile{usedBy("other.funscript", "other.mkv")},
		}, findIn(t, f, dir, []string{"film.mp4", "other.mp4"}, nil))
	})

	t.Run("not included", func(t *testing.T) {
		dir := createFiles(t, names...)

		assert.Equal(t, &models.SidecarFiles{Delete: []string{"film.srt"}},
			findIn(t, newSidecarFinder("srt"), dir, []string{"film.mp4", "other.mp4"}, nil))
	})

	t.Run("empty list", func(t *testing.T) {
		dir := createFiles(t, names...)
		f := newSidecarFinder()
		f.Funscripts = true

		assert.Equal(t, &models.SidecarFiles{}, findIn(t, f, dir, []string{"film.mp4"}, nil))
	})
}
