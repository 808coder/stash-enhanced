package api

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/file/video"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/sliceutil/stringslice"
)

func (r *queryResolver) FindSidecarFiles(ctx context.Context, input FindSidecarFilesInput) (ret *models.SidecarFiles, err error) {
	if (input.SceneIds == nil) == (input.FileIds == nil) {
		return nil, errors.New("exactly one of scene_ids and file_ids must be set")
	}

	ids, err := stringslice.StringSliceToIntSlice(slices.Concat(input.SceneIds, input.FileIds))
	if err != nil {
		return nil, fmt.Errorf("converting ids: %w", err)
	}

	if err := r.withReadTxn(ctx, func(ctx context.Context) error {
		if input.FileIds != nil {
			ret, err = r.findSidecarFilesOfFiles(ctx, ids)
			return err
		}

		scenes, err := r.repository.Scene.FindMany(ctx, ids)
		if err != nil {
			return err
		}
		ret, err = r.sceneService.FindSidecarFiles(ctx, scenes, *r.newSidecarFinder())
		return err
	}); err != nil {
		return nil, err
	}

	return ret, nil
}

func (r *mutationResolver) DeleteFilesWithSidecars(ctx context.Context, ids []string) (bool, error) {
	const withSidecars = true
	return r.deleteFiles(ctx, ids, withSidecars)
}

// newSidecarFinder returns a finder that uses the configured extensions.
func (r *Resolver) newSidecarFinder() *video.SidecarFinder {
	c := config.GetInstance()
	return &video.SidecarFinder{
		Files:             r.repository.File,
		Extensions:        c.GetSidecarFileExtensions(),
		VideoExtensions:   c.GetVideoExtensions(),
		GalleryExtensions: c.GetGalleryExtensions(),
	}
}

// findSidecarFilesOfFiles returns the Sidecar files and funscripts of the video
// files among the given files, which must all be deleted in one operation.
func (r *Resolver) findSidecarFilesOfFiles(ctx context.Context, fileIDs []int) (*models.SidecarFiles, error) {
	var videos []*models.VideoFile
	for _, id := range fileIDs {
		files, err := r.repository.File.Find(ctx, models.FileID(id))
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			if v, ok := f.(*models.VideoFile); ok {
				videos = append(videos, v)
			}
		}
	}

	finder := r.newSidecarFinder()
	finder.Funscripts = true
	return finder.Find(ctx, videos, nil)
}

// normaliseSidecarFileExtensions returns the Sidecar file extensions of input,
// or an error if they conflict with the video and gallery extensions that apply
// after the request.
func normaliseSidecarFileExtensions(input ConfigGeneralInput) ([]string, error) {
	c := config.GetInstance()

	videoExtensions := input.VideoExtensions
	if len(videoExtensions) == 0 {
		videoExtensions = c.GetVideoExtensions()
	}
	galleryExtensions := input.GalleryExtensions
	if len(galleryExtensions) == 0 {
		galleryExtensions = c.GetGalleryExtensions()
	}

	return config.NormaliseSidecarFileExtensions(input.SidecarFileExtensions, slices.Concat(videoExtensions, galleryExtensions))
}
