package sqlite

import (
	"context"
	"fmt"

	"github.com/stashapp/stash/pkg/models"
)

// StorageReportStore aggregates disk usage for the storage report. It only
// reads upstream tables.
type StorageReportStore struct{}

func NewStorageReportStore() *StorageReportStore {
	return &StorageReportStore{}
}

// sceneSizesCTE sums the size of all files per scene, so joining a scene to
// several performers or tags doesn't multiply its files.
const sceneSizesCTE = `WITH scene_sizes AS (
	SELECT scenes_files.scene_id AS scene_id, SUM(files.size) AS size
	FROM scenes_files
	INNER JOIN files ON files.id = scenes_files.file_id
	GROUP BY scenes_files.scene_id
)
`

type storageGroupQuery struct {
	// from joins the group table "g" to rows that carry the scene id in
	// "scene_id".
	from  string
	where string
}

func storageGroupQueryFor(options models.StorageGroupOptions) (*storageGroupQuery, error) {
	switch options.GroupBy {
	case models.StorageGroupByStudio:
		return &storageGroupQuery{
			from: "(SELECT id AS scene_id, studio_id AS group_id FROM scenes WHERE studio_id IS NOT NULL) AS j " +
				"INNER JOIN studios AS g ON g.id = j.group_id",
		}, nil
	case models.StorageGroupByPerformer:
		q := &storageGroupQuery{
			from: "(SELECT scene_id, performer_id AS group_id FROM performers_scenes) AS j " +
				"INNER JOIN performers AS g ON g.id = j.group_id",
		}
		if options.ExcludeMalePerformers {
			q.where = "WHERE g.gender IS NULL OR g.gender != 'MALE'"
		}
		return q, nil
	case models.StorageGroupByTag:
		return &storageGroupQuery{
			from: "(SELECT scene_id, tag_id AS group_id FROM scenes_tags) AS j " +
				"INNER JOIN tags AS g ON g.id = j.group_id",
		}, nil
	}

	return nil, fmt.Errorf("invalid storage group: %q", options.GroupBy)
}

func (qb *StorageReportStore) SizeByGroup(ctx context.Context, options models.StorageGroupOptions) (*models.StorageGroupResult, error) {
	q, err := storageGroupQueryFor(options)
	if err != nil {
		return nil, err
	}

	ret := &models.StorageGroupResult{Items: []*models.StorageGroup{}}

	countQuery := fmt.Sprintf("SELECT COUNT(DISTINCT g.id) FROM %s %s", q.from, q.where)
	if err := dbWrapper.Get(ctx, &ret.Count, countQuery); err != nil {
		return nil, fmt.Errorf("counting storage groups: %w", err)
	}

	query := sceneSizesCTE + fmt.Sprintf(`SELECT g.id AS id, g.name AS name, COUNT(DISTINCT j.scene_id) AS scene_count,
	COALESCE(SUM(scene_sizes.size), 0) AS size
FROM %s
LEFT JOIN scene_sizes ON scene_sizes.scene_id = j.scene_id
%s
GROUP BY g.id
ORDER BY size DESC, g.name COLLATE NOCASE ASC, g.id ASC`, q.from, q.where)

	var args []interface{}
	if options.Limit > 0 {
		query += " LIMIT ?"
		args = append(args, options.Limit)
	}

	if err := dbWrapper.Select(ctx, &ret.Items, query, args...); err != nil {
		return nil, fmt.Errorf("querying storage groups: %w", err)
	}

	return ret, nil
}

func (qb *StorageReportStore) SceneVideoCodecs(ctx context.Context) ([]string, error) {
	const query = `SELECT DISTINCT video_files.video_codec
FROM video_files
INNER JOIN scenes_files ON scenes_files.file_id = video_files.file_id
WHERE video_files.video_codec != ''
ORDER BY video_files.video_codec`

	ret := []string{}
	if err := dbWrapper.Select(ctx, &ret, query); err != nil {
		return nil, fmt.Errorf("querying video codecs: %w", err)
	}
	return ret, nil
}
