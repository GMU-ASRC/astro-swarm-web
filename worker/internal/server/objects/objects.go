package objects

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

var ErrNotConfigured = errors.New("object storage is not configured, set S3_ENDPOINT, S3_ACCESS_KEY, S3_SECRET_KEY and S3_BUCKET")

type Settings struct {
	Endpoint  string
	AccessKey string
	SecretKey string
	Bucket    string
	Region    string
	UseSSL    bool
}

type Store struct {
	client *minio.Client
	bucket string
	region string
}

type Info struct {
	Size         int64
	LastModified time.Time
	ContentType  string
}

func Open(ctx context.Context, settings Settings) (*Store, error) {
	if settings.Endpoint == "" || settings.AccessKey == "" || settings.SecretKey == "" || settings.Bucket == "" {
		return nil, ErrNotConfigured
	}
	client, err := minio.New(settings.Endpoint, &minio.Options{
		Creds:        credentials.NewStaticV4(settings.AccessKey, settings.SecretKey, ""),
		Secure:       settings.UseSSL,
		Region:       settings.Region,
		BucketLookup: minio.BucketLookupPath,
	})
	if err != nil {
		return nil, fmt.Errorf("connect to object storage: %w", err)
	}
	store := &Store{client: client, bucket: settings.Bucket, region: settings.Region}
	if err := store.ensureBucket(ctx); err != nil {
		return nil, err
	}
	return store, nil
}

func (store *Store) ensureBucket(ctx context.Context) error {
	exists, err := store.client.BucketExists(ctx, store.bucket)
	if err != nil {
		return fmt.Errorf("check bucket %s: %w", store.bucket, err)
	}
	if exists {
		return nil
	}
	if err := store.client.MakeBucket(ctx, store.bucket, minio.MakeBucketOptions{Region: store.region}); err != nil {
		return fmt.Errorf("create bucket %s: %w", store.bucket, err)
	}
	return nil
}

func (store *Store) PutBytes(ctx context.Context, key string, content []byte, contentType string) error {
	_, err := store.client.PutObject(ctx, store.bucket, key, bytes.NewReader(content), int64(len(content)),
		minio.PutObjectOptions{ContentType: contentType})
	return err
}

func (store *Store) PutFile(ctx context.Context, key string, path string, contentType string) error {
	_, err := store.client.FPutObject(ctx, store.bucket, key, path, minio.PutObjectOptions{ContentType: contentType})
	return err
}

func (store *Store) DownloadToFile(ctx context.Context, key string, path string) error {
	return store.client.FGetObject(ctx, store.bucket, key, path, minio.GetObjectOptions{})
}

func (store *Store) Open(ctx context.Context, key string) (Object, Info, error) {
	object, err := store.client.GetObject(ctx, store.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, Info{}, err
	}
	stat, err := object.Stat()
	if err != nil {
		object.Close()
		return nil, Info{}, err
	}
	return object, Info{Size: stat.Size, LastModified: stat.LastModified, ContentType: stat.ContentType}, nil
}

func (store *Store) Stat(ctx context.Context, key string) (Info, bool, error) {
	stat, err := store.client.StatObject(ctx, store.bucket, key, minio.StatObjectOptions{})
	if err != nil {
		if IsNotFound(err) {
			return Info{}, false, nil
		}
		return Info{}, false, err
	}
	return Info{Size: stat.Size, LastModified: stat.LastModified, ContentType: stat.ContentType}, true, nil
}

func (store *Store) Exists(ctx context.Context, key string) bool {
	_, found, err := store.Stat(ctx, key)
	return err == nil && found
}

func (store *Store) Remove(ctx context.Context, key string) error {
	return store.client.RemoveObject(ctx, store.bucket, key, minio.RemoveObjectOptions{})
}

func (store *Store) SHA256(ctx context.Context, key string) (string, error) {
	object, _, err := store.Open(ctx, key)
	if err != nil {
		return "", err
	}
	defer object.Close()
	return HashReader(object)
}

func HashReader(reader io.Reader) (string, error) {
	hasher := sha256.New()
	if _, err := io.Copy(hasher, reader); err != nil {
		return "", err
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

func IsNotFound(err error) bool {
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	code := minio.ToErrorResponse(err).Code
	return code == "NoSuchKey" || code == "NotFound"
}
