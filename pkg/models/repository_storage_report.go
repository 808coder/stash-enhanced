package models

import (
	"context"
	"fmt"
	"io"
	"strconv"
)

// StorageGroupBy is the entity the storage report groups scenes by.
type StorageGroupBy string

const (
	StorageGroupByStudio    StorageGroupBy = "STUDIO"
	StorageGroupByPerformer StorageGroupBy = "PERFORMER"
	StorageGroupByTag       StorageGroupBy = "TAG"
)

func (e StorageGroupBy) IsValid() bool {
	switch e {
	case StorageGroupByStudio, StorageGroupByPerformer, StorageGroupByTag:
		return true
	}
	return false
}

func (e StorageGroupBy) String() string {
	return string(e)
}

func (e *StorageGroupBy) UnmarshalGQL(v interface{}) error {
	str, ok := v.(string)
	if !ok {
		return fmt.Errorf("enums must be strings")
	}

	*e = StorageGroupBy(str)
	if !e.IsValid() {
		return fmt.Errorf("%s is not a valid StorageGroupBy", str)
	}
	return nil
}

func (e StorageGroupBy) MarshalGQL(w io.Writer) {
	fmt.Fprint(w, strconv.Quote(e.String()))
}

// StorageGroup is the disk space used by the scenes of one studio, performer
// or tag.
type StorageGroup struct {
	ID         int     `json:"group_id" db:"id" gqlgen:"group_id"`
	Name       string  `json:"name" db:"name"`
	SceneCount int     `json:"scene_count" db:"scene_count"`
	Size       float64 `json:"size" db:"size"`
}

// StorageGroupResult is one page of StorageGroups, largest first.
type StorageGroupResult struct {
	// Count is the number of groups with at least one scene.
	Count int             `json:"count"`
	Items []*StorageGroup `json:"items"`
}

// StorageGroupOptions selects the groups of a storage report.
type StorageGroupOptions struct {
	GroupBy StorageGroupBy
	// Limit is the number of groups returned. Zero or less returns all.
	Limit int
	// ExcludeMalePerformers drops performers with gender MALE. Only used when
	// grouping by performer.
	ExcludeMalePerformers bool
}

type StorageReportReader interface {
	// SizeByGroup returns the studios, performers or tags with the most disk
	// space in their scenes, largest first. A scene counts fully for every
	// group it belongs to, only direct assignments count (no hierarchy), and
	// its size is the sum of all its files.
	SizeByGroup(ctx context.Context, options StorageGroupOptions) (*StorageGroupResult, error)
	// SceneVideoCodecs returns the distinct, non-empty video codecs of scene
	// files, sorted.
	SceneVideoCodecs(ctx context.Context) ([]string, error)
}
