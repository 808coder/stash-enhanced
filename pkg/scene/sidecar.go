package scene

import (
	"context"

	"github.com/stashapp/stash/pkg/file/video"
	"github.com/stashapp/stash/pkg/models"
)

// FindSidecarFiles returns the Sidecar files that are deleted, and those that
// are kept, when the given scenes are destroyed together with their files.
func (s *Service) FindSidecarFiles(ctx context.Context, scenes []*models.Scene, finder video.SidecarFinder) (*models.SidecarFiles, error) {
	selected := make(map[int]struct{}, len(scenes))
	for _, scene := range scenes {
		selected[scene.ID] = struct{}{}
	}

	var deleted, kept []*models.VideoFile
	for _, scene := range scenes {
		if err := scene.LoadFiles(ctx, s.Repository); err != nil {
			return nil, err
		}

		for _, f := range scene.Files.List() {
			// a file is deleted with the last scene that uses it
			users, err := s.Repository.FindByFileID(ctx, f.ID)
			if err != nil {
				return nil, err
			}

			if allSelected(users, selected) {
				deleted = append(deleted, f)
			} else {
				kept = append(kept, f)
			}
		}
	}

	return finder.Find(ctx, deleted, kept)
}

func allSelected(scenes []*models.Scene, selected map[int]struct{}) bool {
	for _, scene := range scenes {
		if _, found := selected[scene.ID]; !found {
			return false
		}
	}
	return true
}
