package objects

import (
	"context"
	"strings"

	"github.com/minio/minio-go/v7"
)

type Listed struct {
	Size int64
	ETag string
}

func (store *Store) List(ctx context.Context, prefix string) (map[string]Listed, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	listed := map[string]Listed{}
	for object := range store.client.ListObjects(ctx, store.bucket, minio.ListObjectsOptions{Prefix: prefix, Recursive: true}) {
		if object.Err != nil {
			return nil, object.Err
		}
		listed[object.Key] = Listed{Size: object.Size, ETag: strings.Trim(object.ETag, `"`)}
	}
	return listed, ctx.Err()
}
