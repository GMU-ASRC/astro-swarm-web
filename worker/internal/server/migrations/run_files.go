package migrations

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"astroswarm/worker/internal/server/objects"
)

const runFilesProgressStep = 200

type localRunFile struct {
	path string
	key  string
	size int64
}

func localRunsFolder(uploadDir string) string {
	return filepath.Join(uploadDir, "runs")
}

func listLocalRunFiles(uploadDir string) ([]localRunFile, error) {
	folder := localRunsFolder(uploadDir)
	files := []localRunFile{}
	err := filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) && path == folder {
				return filepath.SkipDir
			}
			return err
		}
		if entry.IsDir() || strings.HasSuffix(entry.Name(), ".tmp") {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(folder, path)
		if err != nil {
			return err
		}
		files = append(files, localRunFile{path: path, key: objects.RunKey(filepath.ToSlash(relative)), size: info.Size()})
		return nil
	})
	return files, err
}

func localFileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	return objects.HashReader(file)
}

func runFileContentType(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp4":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".zip":
		return "application/zip"
	}
	return "application/octet-stream"
}

func requireObjects(run *Context) error {
	if run.Objects == nil {
		return fmt.Errorf("migration %03d %s needs object storage: %w", run.Migration.Version(), run.Migration.Name(), objects.ErrNotConfigured)
	}
	return nil
}

func compareWithObject(ctx context.Context, store *objects.Store, file localRunFile) (string, error) {
	info, found, err := store.Stat(ctx, file.key)
	if err != nil {
		return "", err
	}
	if !found {
		return fmt.Sprintf("%s is missing from object storage", file.key), nil
	}
	if info.Size != file.size {
		return fmt.Sprintf("%s has %d bytes in object storage but %d bytes on disk", file.key, info.Size, file.size), nil
	}
	localHash, err := localFileSHA256(file.path)
	if err != nil {
		return "", err
	}
	remoteHash, err := store.SHA256(ctx, file.key)
	if err != nil {
		return "", err
	}
	if localHash != remoteHash {
		return fmt.Sprintf("%s does not match its copy in object storage", file.key), nil
	}
	return "", nil
}

func compareAllWithObjects(ctx context.Context, run *Context, files []localRunFile) ([]string, error) {
	problems := []string{}
	for index, file := range files {
		problem, err := compareWithObject(ctx, run.Objects, file)
		if err != nil {
			return problems, err
		}
		if problem != "" {
			problems = append(problems, problem)
		}
		if (index+1)%runFilesProgressStep == 0 {
			run.Log("Compared %d of %d run files", index+1, len(files))
		}
	}
	return problems, nil
}
