package objects

import (
	"context"
	"errors"
	"io"
	"log"
)

type Object interface {
	io.Reader
	io.ReaderAt
	io.Seeker
	io.Closer
}

type Backend interface {
	PutBytes(ctx context.Context, key string, content []byte, contentType string) error
	DownloadToFile(ctx context.Context, key string, path string) error
	Open(ctx context.Context, key string) (Object, Info, error)
	Exists(ctx context.Context, key string) bool
	Remove(ctx context.Context, key string) error
}

func OpenBackend(ctx context.Context, settings Settings, uploadDir string, logger *log.Logger) (Backend, error) {
	store, err := Open(ctx, settings)
	if errors.Is(err, ErrNotConfigured) {
		logger.Printf("[INFO] S3_ENDPOINT is not set, storing simulator run files in %s", uploadDir)
		return NewLocalStore(uploadDir), nil
	}
	if err != nil {
		return nil, err
	}
	logger.Printf("[INFO] Storing simulator run files in object storage bucket %s", settings.Bucket)
	return store, nil
}
