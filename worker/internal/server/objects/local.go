package objects

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type LocalStore struct {
	root string
}

func NewLocalStore(root string) *LocalStore {
	return &LocalStore{root: root}
}

func (store *LocalStore) path(key string) (string, error) {
	if key == "" || strings.Contains(key, "..") {
		return "", fmt.Errorf("invalid storage key %q", key)
	}
	return filepath.Join(store.root, filepath.FromSlash(key)), nil
}

func (store *LocalStore) PutBytes(ctx context.Context, key string, content []byte, contentType string) error {
	path, err := store.path(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	temporaryPath := path + ".tmp"
	if err := os.WriteFile(temporaryPath, content, 0o644); err != nil {
		os.Remove(temporaryPath)
		return err
	}
	return os.Rename(temporaryPath, path)
}

func (store *LocalStore) DownloadToFile(ctx context.Context, key string, targetPath string) error {
	source, _, err := store.Open(ctx, key)
	if err != nil {
		return err
	}
	defer source.Close()
	target, err := os.Create(targetPath)
	if err != nil {
		return err
	}
	if _, err := io.Copy(target, source); err != nil {
		target.Close()
		return err
	}
	return target.Close()
}

func (store *LocalStore) Open(ctx context.Context, key string) (Object, Info, error) {
	path, err := store.path(key)
	if err != nil {
		return nil, Info{}, err
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, Info{}, err
	}
	stat, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, Info{}, err
	}
	if stat.IsDir() {
		file.Close()
		return nil, Info{}, os.ErrNotExist
	}
	return file, Info{Size: stat.Size(), LastModified: stat.ModTime()}, nil
}

func (store *LocalStore) Exists(ctx context.Context, key string) bool {
	path, err := store.path(key)
	if err != nil {
		return false
	}
	stat, err := os.Stat(path)
	return err == nil && !stat.IsDir()
}

func (store *LocalStore) Remove(ctx context.Context, key string) error {
	path, err := store.path(key)
	if err != nil {
		return err
	}
	return os.Remove(path)
}
