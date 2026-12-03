package api

import (
	"context"

	"github.com/stashapp/stash/pkg/models"
)

const defaultStorageGroupLimit = 20

func (r *queryResolver) StorageByGroup(ctx context.Context, groupBy models.StorageGroupBy, limit *int, excludeMalePerformers *bool) (ret *models.StorageGroupResult, err error) {
	options := models.StorageGroupOptions{
		GroupBy: groupBy,
		Limit:   defaultStorageGroupLimit,
	}
	if limit != nil {
		options.Limit = *limit
	}
	if excludeMalePerformers != nil {
		options.ExcludeMalePerformers = *excludeMalePerformers
	}

	if err := r.withReadTxn(ctx, func(ctx context.Context) error {
		ret, err = r.repository.StorageReport.SizeByGroup(ctx, options)
		return err
	}); err != nil {
		return nil, err
	}
	return ret, nil
}

func (r *queryResolver) SceneVideoCodecs(ctx context.Context) (ret []string, err error) {
	if err := r.withReadTxn(ctx, func(ctx context.Context) error {
		ret, err = r.repository.StorageReport.SceneVideoCodecs(ctx)
		return err
	}); err != nil {
		return nil, err
	}
	return ret, nil
}
