package api

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/mocks"
)

const primaryFileID = models.FileID(100)

// newFilesResolver returns a resolver for a scene with a primary file and the
// files of the given names, which get the ids 1, 2, ... in order.
func newFilesResolver(dir string, videos ...string) *Resolver {
	db := mocks.NewDatabase()
	r := newResolver(db)

	for i, n := range videos {
		id := models.FileID(i + 1)
		f := &models.VideoFile{BaseFile: &models.BaseFile{ID: id, Path: filepath.Join(dir, n), Basename: n}}
		db.File.On("Find", mock.Anything, id).Return([]models.File{f}, nil)
	}
	db.File.On("IsPrimary", mock.Anything, primaryFileID).Return(true, nil)
	db.File.On("IsPrimary", mock.Anything, mock.Anything).Return(false, nil)
	db.File.On("FindByZipFileID", mock.Anything, mock.Anything).Return(nil, nil)
	db.File.On("FindByPath", mock.Anything, mock.Anything, true).Return(nil, nil)
	db.File.On("Destroy", mock.Anything, mock.Anything).Return(nil)
	db.Folder.On("FindByZipFileID", mock.Anything, mock.Anything).Return(nil, nil)

	return r
}

func createFiles(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, n := range names {
		require.NoError(t, os.WriteFile(filepath.Join(dir, n), nil, 0600))
	}
	return dir
}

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

func boolPtr(v bool) *bool { return &v }

func TestDeleteFiles_sidecarFiles(t *testing.T) {
	files := []string{"film.funscript", "film.mp4", "film.srt"}

	tests := []struct {
		name  string
		files []string
		// videos are the names of the deleted files
		videos        []string
		deleteSidecar *bool
		want          []string
	}{
		{"argument not set", files, []string{"film.mp4"}, nil, []string{"film.funscript", "film.srt"}},
		{"option off", files, []string{"film.mp4"}, boolPtr(false), []string{"film.funscript", "film.srt"}},
		{"option on", files, []string{"film.mp4"}, boolPtr(true), []string{}},
		{
			"shared with another video",
			append([]string{"film.mkv"}, files...), []string{"film.mp4"}, boolPtr(true),
			[]string{"film.funscript", "film.mkv", "film.srt"},
		},
		{
			"all sharing videos deleted",
			append([]string{"film.mkv"}, files...), []string{"film.mp4", "film.mkv"}, boolPtr(true),
			[]string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config.InitializeEmpty()
			dir := createFiles(t, tt.files...)
			r := newFilesResolver(dir, tt.videos...)

			var ids []string
			for i := range tt.videos {
				ids = append(ids, strconv.Itoa(i+1))
			}
			ok, err := r.Mutation().DeleteFiles(testCtx, ids, tt.deleteSidecar)

			require.NoError(t, err)
			assert.True(t, ok)
			assert.Equal(t, tt.want, onDisk(t, dir))
		})
	}
}

func TestDeleteFiles_sidecarFilesOfImage(t *testing.T) {
	config.InitializeEmpty()
	dir := createFiles(t, "photo.gif", "photo.txt")
	r := newFilesResolver(dir)
	f := &models.ImageFile{BaseFile: &models.BaseFile{ID: 1, Path: filepath.Join(dir, "photo.gif")}}
	r.repository.File.(*mocks.FileReaderWriter).On("Find", mock.Anything, models.FileID(1)).Return([]models.File{f}, nil)

	_, err := r.Mutation().DeleteFiles(testCtx, []string{"1"}, boolPtr(true))

	require.NoError(t, err)
	assert.Equal(t, []string{"photo.txt"}, onDisk(t, dir))
}

func TestDeleteFiles_sidecarFilesRestoredOnFailure(t *testing.T) {
	config.InitializeEmpty()
	files := []string{"film.mp4", "film.srt", "primary.mp4"}
	dir := createFiles(t, files...)
	r := newFilesResolver(dir, "film.mp4")
	primary := &models.VideoFile{BaseFile: &models.BaseFile{ID: primaryFileID, Path: filepath.Join(dir, "primary.mp4")}}
	r.repository.File.(*mocks.FileReaderWriter).On("Find", mock.Anything, primaryFileID).Return([]models.File{primary}, nil)

	_, err := r.Mutation().DeleteFiles(testCtx, []string{"1", primaryFileID.String()}, boolPtr(true))

	require.Error(t, err)
	assert.Equal(t, files, onDisk(t, dir))
}

func TestFindSidecarFiles_files(t *testing.T) {
	config.InitializeEmpty()
	dir := createFiles(t, "film.funscript", "film.mp4", "film.srt", "other.mkv", "other.mp4", "other.srt")
	r := newFilesResolver(dir, "film.mp4", "other.mp4")

	got, err := r.Query().FindSidecarFiles(testCtx, FindSidecarFilesInput{FileIds: []string{"1", "2"}})
	require.NoError(t, err)

	other := filepath.Join(dir, "other.mkv")
	assert.Equal(t, &models.SidecarFiles{
		Delete: []string{filepath.Join(dir, "film.funscript"), filepath.Join(dir, "film.srt")},
		Keep: []*models.KeptSidecarFile{{
			Path:   filepath.Join(dir, "other.srt"),
			Reason: models.SidecarKeepReasonUsedByVideo,
			UsedBy: &other,
		}},
	}, got)
}

func TestFindSidecarFiles_requiresOneSelection(t *testing.T) {
	config.InitializeEmpty()
	r := newFilesResolver(t.TempDir())

	for _, input := range []FindSidecarFilesInput{
		{},
		{SceneIds: []string{"1"}, FileIds: []string{"1"}},
	} {
		_, err := r.Query().FindSidecarFiles(testCtx, input)
		assert.Error(t, err)
	}
}

func TestConfigureGeneral_rejectsSidecarFileExtensions(t *testing.T) {
	tests := []struct {
		name  string
		input ConfigGeneralInput
	}{
		{"configured video extension", ConfigGeneralInput{SidecarFileExtensions: []string{"mp4"}}},
		{"configured gallery extension", ConfigGeneralInput{SidecarFileExtensions: []string{"zip"}}},
		{
			"video extension of the same request",
			ConfigGeneralInput{SidecarFileExtensions: []string{"ogv"}, VideoExtensions: []string{"ogv"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := config.InitializeEmpty()
			sidecarExtensions, videoExtensions := c.GetSidecarFileExtensions(), c.GetVideoExtensions()

			_, err := newResolver(mocks.NewDatabase()).Mutation().ConfigureGeneral(testCtx, tt.input)

			assert.Error(t, err)
			assert.Equal(t, sidecarExtensions, c.GetSidecarFileExtensions())
			assert.Equal(t, videoExtensions, c.GetVideoExtensions())
		})
	}
}
