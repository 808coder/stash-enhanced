//go:build integration
// +build integration

package sqlite_test

import (
	"context"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/pkg/models"
)

func createStorageVideoFile(t *testing.T, ctx context.Context, basename string, size int64, codec string) models.FileID {
	t.Helper()
	f := &models.VideoFile{
		BaseFile: &models.BaseFile{
			Path:           getFilePath(folderIdxWithFiles, basename),
			ParentFolderID: folderIDs[folderIdxWithFiles],
			Basename:       basename,
			Size:           size,
		},
		VideoCodec: codec,
		Width:      1920,
		Height:     1080,
		BitRate:    1000000,
	}
	require.NoError(t, db.File.Create(ctx, f))
	return f.ID
}

func storageGroupsByID(t *testing.T, ctx context.Context, options models.StorageGroupOptions) map[int]*models.StorageGroup {
	t.Helper()
	got, err := db.StorageReport.SizeByGroup(ctx, options)
	require.NoError(t, err)
	assert.Len(t, got.Items, got.Count, "limit 0 returns every group")

	ret := make(map[int]*models.StorageGroup)
	for _, g := range got.Items {
		ret[g.ID] = g
	}
	return ret
}

func TestStorageReportStore_SizeByGroup(t *testing.T) {
	runWithRollbackTxn(t, "size by group", func(t *testing.T, ctx context.Context) {
		female := models.GenderEnumFemale
		male := models.GenderEnumMale

		studio := &models.CreateStudioInput{Studio: &models.Studio{Name: "Storage studio"}}
		require.NoError(t, db.Studio.Create(ctx, studio))
		smallStudio := &models.CreateStudioInput{Studio: &models.Studio{Name: "Storage small studio"}}
		require.NoError(t, db.Studio.Create(ctx, smallStudio))

		performerA := &models.CreatePerformerInput{Performer: &models.Performer{Name: "Storage performer A", Gender: &female}}
		require.NoError(t, db.Performer.Create(ctx, performerA))
		performerB := &models.CreatePerformerInput{Performer: &models.Performer{Name: "Storage performer B"}}
		require.NoError(t, db.Performer.Create(ctx, performerB))
		performerM := &models.CreatePerformerInput{Performer: &models.Performer{Name: "Storage performer M", Gender: &male}}
		require.NoError(t, db.Performer.Create(ctx, performerM))

		parentTag := &models.CreateTagInput{Tag: &models.Tag{Name: "Storage parent tag"}}
		require.NoError(t, db.Tag.Create(ctx, parentTag))
		childTag := &models.CreateTagInput{Tag: &models.Tag{
			Name:      "Storage child tag",
			ParentIDs: models.NewRelatedIDs([]int{parentTag.ID}),
		}}
		require.NoError(t, db.Tag.Create(ctx, childTag))

		// two files: the scene's size is the sum of both
		multiFile := &models.Scene{
			Title:        "Storage multi file",
			StudioID:     &studio.ID,
			PerformerIDs: models.NewRelatedIDs([]int{performerA.ID, performerB.ID, performerM.ID}),
			TagIDs:       models.NewRelatedIDs([]int{childTag.ID}),
		}
		require.NoError(t, db.Scene.Create(ctx, multiFile, []models.FileID{
			createStorageVideoFile(t, ctx, "storage_a.mp4", 1000, "h264"),
			createStorageVideoFile(t, ctx, "storage_b.mp4", 500, "h264"),
		}))

		single := &models.Scene{
			Title:        "Storage single file",
			StudioID:     &studio.ID,
			PerformerIDs: models.NewRelatedIDs([]int{performerA.ID}),
		}
		require.NoError(t, db.Scene.Create(ctx, single, []models.FileID{
			createStorageVideoFile(t, ctx, "storage_c.mp4", 300, "h264"),
		}))

		// no file: counted as a scene, adds no size
		noFile := &models.Scene{Title: "Storage no file", StudioID: &smallStudio.ID}
		require.NoError(t, db.Scene.Create(ctx, noFile, nil))

		studios := storageGroupsByID(t, ctx, models.StorageGroupOptions{GroupBy: models.StorageGroupByStudio})
		assert.Equal(t, &models.StorageGroup{ID: studio.ID, Name: "Storage studio", SceneCount: 2, Size: 1800}, studios[studio.ID])
		assert.Equal(t, &models.StorageGroup{ID: smallStudio.ID, Name: "Storage small studio", SceneCount: 1, Size: 0}, studios[smallStudio.ID])

		// a scene counts fully for each of its performers
		performers := storageGroupsByID(t, ctx, models.StorageGroupOptions{GroupBy: models.StorageGroupByPerformer})
		assert.Equal(t, &models.StorageGroup{ID: performerA.ID, Name: "Storage performer A", SceneCount: 2, Size: 1800}, performers[performerA.ID])
		assert.Equal(t, &models.StorageGroup{ID: performerB.ID, Name: "Storage performer B", SceneCount: 1, Size: 1500}, performers[performerB.ID])
		assert.Contains(t, performers, performerM.ID)

		// only MALE is dropped; no gender stays
		withoutMale := storageGroupsByID(t, ctx, models.StorageGroupOptions{GroupBy: models.StorageGroupByPerformer, ExcludeMalePerformers: true})
		assert.NotContains(t, withoutMale, performerM.ID)
		assert.Contains(t, withoutMale, performerA.ID)
		assert.Contains(t, withoutMale, performerB.ID)

		// only direct assignments: the parent tag gets nothing from its child
		tags := storageGroupsByID(t, ctx, models.StorageGroupOptions{GroupBy: models.StorageGroupByTag})
		assert.Equal(t, &models.StorageGroup{ID: childTag.ID, Name: "Storage child tag", SceneCount: 1, Size: 1500}, tags[childTag.ID])
		assert.NotContains(t, tags, parentTag.ID)

		// the report matches the scene list it links to (depth 0)
		for _, c := range []struct {
			name   string
			filter *models.SceneFilterType
			want   *models.StorageGroup
		}{
			{"studio", &models.SceneFilterType{Studios: &models.HierarchicalMultiCriterionInput{
				Value: []string{strconv.Itoa(studio.ID)}, Modifier: models.CriterionModifierIncludes,
			}}, studios[studio.ID]},
			{"studio without files", &models.SceneFilterType{Studios: &models.HierarchicalMultiCriterionInput{
				Value: []string{strconv.Itoa(smallStudio.ID)}, Modifier: models.CriterionModifierIncludes,
			}}, studios[smallStudio.ID]},
			{"performer", &models.SceneFilterType{Performers: &models.MultiCriterionInput{
				Value: []string{strconv.Itoa(performerA.ID)}, Modifier: models.CriterionModifierIncludes,
			}}, performers[performerA.ID]},
			{"tag", &models.SceneFilterType{Tags: &models.HierarchicalMultiCriterionInput{
				Value: []string{strconv.Itoa(childTag.ID)}, Modifier: models.CriterionModifierIncludes,
			}}, tags[childTag.ID]},
		} {
			list, err := db.Scene.Query(ctx, models.SceneQueryOptions{
				QueryOptions: models.QueryOptions{Count: true},
				SceneFilter:  c.filter,
				TotalSize:    true,
			})
			require.NoError(t, err, c.name)
			assert.Equal(t, c.want.SceneCount, list.Count, c.name)
			assert.Equal(t, c.want.Size, list.TotalSize, c.name)
		}
	})
}

func TestStorageReportStore_SizeByGroupOrderAndLimit(t *testing.T) {
	runWithRollbackTxn(t, "order and limit", func(t *testing.T, ctx context.Context) {
		got, err := db.StorageReport.SizeByGroup(ctx, models.StorageGroupOptions{GroupBy: models.StorageGroupByTag})
		require.NoError(t, err)
		require.Greater(t, len(got.Items), 1, "fixtures have tagged scenes")
		for i := 1; i < len(got.Items); i++ {
			assert.GreaterOrEqual(t, got.Items[i-1].Size, got.Items[i].Size, "largest first")
		}

		limited, err := db.StorageReport.SizeByGroup(ctx, models.StorageGroupOptions{GroupBy: models.StorageGroupByTag, Limit: 1})
		require.NoError(t, err)
		assert.Equal(t, got.Count, limited.Count, "count ignores the limit")
		assert.Equal(t, got.Items[:1], limited.Items)
	})
}

func TestStorageReportStore_SizeByGroupInvalid(t *testing.T) {
	runWithRollbackTxn(t, "invalid group", func(t *testing.T, ctx context.Context) {
		_, err := db.StorageReport.SizeByGroup(ctx, models.StorageGroupOptions{GroupBy: "GALLERY"})
		assert.Error(t, err)
	})
}

func TestStorageReportStore_SceneVideoCodecs(t *testing.T) {
	runWithRollbackTxn(t, "video codecs", func(t *testing.T, ctx context.Context) {
		s := &models.Scene{Title: "Storage codec scene"}
		require.NoError(t, db.Scene.Create(ctx, s, []models.FileID{
			createStorageVideoFile(t, ctx, "storage_codec.avi", 10, "storage-test-codec"),
			createStorageVideoFile(t, ctx, "storage_nocodec.avi", 10, ""),
		}))
		// a video file without a scene is not listed
		createStorageVideoFile(t, ctx, "storage_orphan.avi", 10, "storage-orphan-codec")

		got, err := db.StorageReport.SceneVideoCodecs(ctx)
		require.NoError(t, err)
		assert.Contains(t, got, "storage-test-codec")
		assert.NotContains(t, got, "storage-orphan-codec")
		assert.NotContains(t, got, "")
		assert.IsNonDecreasing(t, got)
	})
}

// The report's "no bitrate" row links to the scene list filtered on bitrate 0;
// files with an unknown bitrate must show up there.
func TestStorageReport_MissingBitrateFilter(t *testing.T) {
	runWithRollbackTxn(t, "missing bitrate", func(t *testing.T, ctx context.Context) {
		f := &models.VideoFile{
			BaseFile: &models.BaseFile{
				Path:           getFilePath(folderIdxWithFiles, "storage_nobitrate.mp4"),
				ParentFolderID: folderIDs[folderIdxWithFiles],
				Basename:       "storage_nobitrate.mp4",
				Size:           42,
			},
		}
		require.NoError(t, db.File.Create(ctx, f))
		s := &models.Scene{Title: "Storage no bitrate"}
		require.NoError(t, db.Scene.Create(ctx, s, []models.FileID{f.ID}))

		result, err := db.Scene.Query(ctx, models.SceneQueryOptions{
			QueryOptions: models.QueryOptions{FindFilter: &models.FindFilterType{PerPage: ptr(models.PerPageAll)}},
			SceneFilter: &models.SceneFilterType{Bitrate: &models.IntCriterionInput{
				Value: 0, Modifier: models.CriterionModifierEquals,
			}},
		})
		require.NoError(t, err)
		assert.Contains(t, result.IDs, s.ID)
	})
}
