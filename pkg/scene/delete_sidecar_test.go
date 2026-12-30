package scene

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/pkg/file"
	"github.com/stashapp/stash/pkg/file/video"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/mocks"
	"github.com/stashapp/stash/pkg/models/paths"
)

// sidecarLibrary is a folder with files and the scenes that use its videos.
type sidecarLibrary struct {
	t   *testing.T
	dir string
	db  *mocks.Database
	svc *Service

	fileIDs map[string]models.FileID
	// scenes has the ids of the scenes that use a file
	scenes map[models.FileID][]*models.Scene
}

func newSidecarLibrary(t *testing.T, names ...string) *sidecarLibrary {
	t.Helper()

	db := mocks.NewDatabase()
	l := &sidecarLibrary{
		t:       t,
		dir:     t.TempDir(),
		db:      db,
		svc:     newDestroyService(db, false),
		fileIDs: make(map[string]models.FileID),
		scenes:  make(map[models.FileID][]*models.Scene),
	}
	for _, n := range names {
		require.NoError(t, os.WriteFile(filepath.Join(l.dir, n), nil, 0600))
	}

	db.SceneMarker.On("FindBySceneID", testCtx, mock.Anything).Return(nil, nil)
	db.Scene.On("Destroy", testCtx, mock.Anything).Run(func(args mock.Arguments) {
		l.removeScene(args.Int(1))
	}).Return(nil)
	db.Scene.On("FindByFileID", testCtx, mock.Anything).Return(func(_ context.Context, id models.FileID) []*models.Scene {
		return l.scenes[id]
	}, nil)
	db.File.On("Destroy", testCtx, mock.Anything).Return(nil)
	db.File.On("FindByPath", testCtx, mock.Anything, true).Return(nil, nil)

	return l
}

// scene adds a scene with the videos of the given names.
func (l *sidecarLibrary) scene(id int, names ...string) *models.Scene {
	ret := &models.Scene{ID: id}

	var files []*models.VideoFile
	for _, n := range names {
		fileID, found := l.fileIDs[n]
		if !found {
			fileID = models.FileID(len(l.fileIDs) + 1)
			l.fileIDs[n] = fileID
		}
		l.scenes[fileID] = append(l.scenes[fileID], ret)
		files = append(files, &models.VideoFile{BaseFile: &models.BaseFile{
			ID:       fileID,
			Path:     filepath.Join(l.dir, n),
			Basename: filepath.Base(n),
		}})
	}

	ret.Files = models.NewRelatedVideoFiles(files)
	return ret
}

func (l *sidecarLibrary) removeScene(id int) {
	for fileID, scenes := range l.scenes {
		var remaining []*models.Scene
		for _, s := range scenes {
			if s.ID != id {
				remaining = append(remaining, s)
			}
		}
		l.scenes[fileID] = remaining
	}
}

func (l *sidecarLibrary) finder() *video.SidecarFinder {
	return &video.SidecarFinder{
		Files:             l.db.File,
		Extensions:        []string{"srt", "nfo"},
		VideoExtensions:   []string{"mp4", "mkv"},
		GalleryExtensions: []string{"zip"},
	}
}

// onDisk returns the names of the files in dir.
func onDisk(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	ret := []string{}
	for _, e := range entries {
		ret = append(ret, e.Name())
	}
	return ret
}

func TestService_DestroyMany_sidecarFiles(t *testing.T) {
	tests := []struct {
		name   string
		files  []string
		scenes func(l *sidecarLibrary) []*models.Scene
		opts   func(l *sidecarLibrary) DestroyOptions
		want   []string
	}{
		{
			name:   "option off",
			files:  []string{"film.mp4", "film.srt", "film.funscript"},
			scenes: func(l *sidecarLibrary) []*models.Scene { return []*models.Scene{l.scene(1, "film.mp4")} },
			opts:   func(l *sidecarLibrary) DestroyOptions { return DestroyOptions{DeleteFile: true} },
			want:   []string{"film.srt"},
		},
		{
			name:   "option on without deleting the file",
			files:  []string{"film.mp4", "film.srt"},
			scenes: func(l *sidecarLibrary) []*models.Scene { return []*models.Scene{l.scene(1, "film.mp4")} },
			opts:   func(l *sidecarLibrary) DestroyOptions { return DestroyOptions{SidecarFinder: l.finder()} },
			want:   []string{"film.mp4", "film.srt"},
		},
		{
			name:   "option on",
			files:  []string{"film.mp4", "film.srt", "film.funscript", "other.srt"},
			scenes: func(l *sidecarLibrary) []*models.Scene { return []*models.Scene{l.scene(1, "film.mp4")} },
			want:   []string{"other.srt"},
		},
		{
			name:   "several files per scene",
			files:  []string{"film.mp4", "film.srt", "film-4k.mkv", "film-4k.nfo"},
			scenes: func(l *sidecarLibrary) []*models.Scene { return []*models.Scene{l.scene(1, "film.mp4", "film-4k.mkv")} },
			want:   []string{},
		},
		{
			name:  "scenes with videos of the same name",
			files: []string{"film.mp4", "film.mkv", "film.srt"},
			scenes: func(l *sidecarLibrary) []*models.Scene {
				return []*models.Scene{l.scene(1, "film.mp4"), l.scene(2, "film.mkv")}
			},
			want: []string{},
		},
		{
			name:  "video of the same name is not selected",
			files: []string{"film.mp4", "film.mkv", "film.srt"},
			scenes: func(l *sidecarLibrary) []*models.Scene {
				l.scene(2, "film.mkv")
				return []*models.Scene{l.scene(1, "film.mp4")}
			},
			want: []string{"film.mkv", "film.srt"},
		},
		{
			name:  "video used by another scene",
			files: []string{"film.mp4", "film.srt", "extra.mp4", "extra.srt"},
			scenes: func(l *sidecarLibrary) []*models.Scene {
				l.scene(2, "film.mp4")
				return []*models.Scene{l.scene(1, "film.mp4", "extra.mp4")}
			},
			want: []string{"film.mp4", "film.srt"},
		},
		{
			name:  "all scenes that use the video are selected",
			files: []string{"film.mp4", "film.srt"},
			scenes: func(l *sidecarLibrary) []*models.Scene {
				return []*models.Scene{l.scene(1, "film.mp4"), l.scene(2, "film.mp4")}
			},
			want: []string{},
		},
		{
			name:  "video in a zip archive",
			files: []string{"archive.zip", "film.srt"},
			scenes: func(l *sidecarLibrary) []*models.Scene {
				zipID := models.FileID(99)
				s := l.scene(1, "archive.zip/film.mp4")
				s.Files.List()[0].ZipFileID = &zipID
				return []*models.Scene{s}
			},
			want: []string{"archive.zip", "film.srt"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newSidecarLibrary(t, tt.files...)
			opts := DestroyOptions{DeleteFile: true, SidecarFinder: l.finder()}
			if tt.opts != nil {
				opts = tt.opts(l)
			}
			fileDeleter := newTestFileDeleter()

			require.NoError(t, l.svc.DestroyMany(testCtx, tt.scenes(l), fileDeleter, opts))
			fileDeleter.Commit()

			assert.Equal(t, tt.want, onDisk(t, l.dir))
		})
	}
}

func TestService_Destroy_sidecarFiles(t *testing.T) {
	l := newSidecarLibrary(t, "film.mp4", "film.srt", "other.srt")
	fileDeleter := newTestFileDeleter()

	require.NoError(t, l.svc.Destroy(testCtx, l.scene(1, "film.mp4"), fileDeleter, DestroyOptions{DeleteFile: true, SidecarFinder: l.finder()}))
	fileDeleter.Commit()

	assert.Equal(t, []string{"other.srt"}, onDisk(t, l.dir))
}

func TestService_DestroyMany_sidecarFilesTrash(t *testing.T) {
	files := []string{"film.mp4", "film.srt"}

	t.Run("commit", func(t *testing.T) {
		l := newSidecarLibrary(t, files...)
		trash := t.TempDir()
		fileDeleter := &FileDeleter{Deleter: file.NewDeleterWithTrash(trash)}

		require.NoError(t, l.svc.DestroyMany(testCtx, []*models.Scene{l.scene(1, "film.mp4")}, fileDeleter, DestroyOptions{DeleteFile: true, SidecarFinder: l.finder()}))
		fileDeleter.Commit()

		assert.Empty(t, onDisk(t, l.dir))
		assert.Equal(t, files, onDisk(t, trash))
	})

	t.Run("rollback", func(t *testing.T) {
		l := newSidecarLibrary(t, files...)
		trash := t.TempDir()
		fileDeleter := &FileDeleter{Deleter: file.NewDeleterWithTrash(trash)}

		require.NoError(t, l.svc.DestroyMany(testCtx, []*models.Scene{l.scene(1, "film.mp4")}, fileDeleter, DestroyOptions{DeleteFile: true, SidecarFinder: l.finder()}))
		fileDeleter.Rollback()

		assert.Equal(t, files, onDisk(t, l.dir))
		assert.Empty(t, onDisk(t, trash))
	})
}

var errLocked = errors.New("file is locked")

// lockedFiles fails to rename files with the given suffix.
type lockedFiles struct {
	file.RenamerRemover
	suffix string
}

func (l lockedFiles) Rename(oldpath, newpath string) error {
	if strings.HasSuffix(oldpath, l.suffix) {
		return errLocked
	}
	return l.RenamerRemover.Rename(oldpath, newpath)
}

func TestService_DestroyMany_sidecarFileCannotBeDeleted(t *testing.T) {
	files := []string{"film.mp4", "film.nfo", "film.srt"}
	l := newSidecarLibrary(t, files...)
	fileDeleter := newTestFileDeleter()
	fileDeleter.RenamerRemover = lockedFiles{fileDeleter.RenamerRemover, ".srt"}

	err := l.svc.DestroyMany(testCtx, []*models.Scene{l.scene(1, "film.mp4")}, fileDeleter, DestroyOptions{DeleteFile: true, SidecarFinder: l.finder()})
	assert.ErrorIs(t, err, errLocked)
	fileDeleter.Rollback()

	assert.Equal(t, files, onDisk(t, l.dir))
}

// Nothing else may be touched if a Sidecar file cannot be moved to the trash.
func TestService_DestroyMany_sidecarFileCannotBeTrashed(t *testing.T) {
	// The trash has a file of the same name. Adding a timestamp to the name, to
	// make it unique, exceeds the maximum length of a filename.
	stem := strings.Repeat("a", 245)
	files := []string{stem + ".mp4", stem + ".srt"}
	l := newSidecarLibrary(t, files...)
	trash := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(trash, stem+".srt"), nil, 0600))

	s := l.scene(1, stem+".mp4")
	s.OSHash = "0123456789abcdef"
	p := paths.NewPaths(t.TempDir(), "")
	preview := p.Scene.GetVideoPreviewPath(s.OSHash)
	require.NoError(t, os.MkdirAll(filepath.Dir(preview), 0700))
	require.NoError(t, os.WriteFile(preview, nil, 0600))

	fileDeleter := &FileDeleter{
		Deleter:        file.NewDeleterWithTrash(trash),
		FileNamingAlgo: models.HashAlgorithmOshash,
		Paths:          &p,
	}

	require.Error(t, l.svc.DestroyMany(testCtx, []*models.Scene{s}, fileDeleter, DestroyOptions{
		DeleteFile:      true,
		DeleteGenerated: true,
		SidecarFinder:   l.finder(),
	}))
	fileDeleter.Rollback()

	assert.Equal(t, files, onDisk(t, l.dir))
	assert.Equal(t, []string{filepath.Base(preview)}, onDisk(t, filepath.Dir(preview)))
}

func TestService_FindSidecarFiles(t *testing.T) {
	l := newSidecarLibrary(t, "film.mp4", "film.srt", "extra.mp4", "extra.srt", "film.funscript")
	l.scene(2, "film.mp4")

	got, err := l.svc.FindSidecarFiles(testCtx, []*models.Scene{l.scene(1, "film.mp4", "extra.mp4")}, *l.finder())
	require.NoError(t, err)

	filmPath := filepath.Join(l.dir, "film.mp4")
	assert.Equal(t, &models.SidecarFiles{
		Delete: []string{filepath.Join(l.dir, "extra.srt")},
		Keep: []*models.KeptSidecarFile{{
			Path:   filepath.Join(l.dir, "film.srt"),
			Reason: models.SidecarKeepReasonUsedByVideo,
			UsedBy: &filmPath,
		}},
	}, got)
	assert.Len(t, onDisk(t, l.dir), 5)
}
