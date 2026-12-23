package benchmarks

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"astroswarm/worker/internal/server/objects"
)

const (
	MaxChunkBytes   = 8 * 1024 * 1024
	maxReplayBytes  = 256 * 1024 * 1024
	InlineUploadID  = "inline"
	replayExtension = ".zlib"
	binaryExtension = ".asr"
)

var (
	safeName          = regexp.MustCompile(`^[A-Za-z0-9_-]{1,80}$`)
	ErrInvalidName    = errors.New("invalid replay name")
	ErrInvalidPath    = errors.New("invalid replay path")
	ErrChunkTooLarge  = errors.New("chunk too large")
	ErrReplayTooLarge = errors.New("replay too large")
)

type Files struct {
	root   string
	remote *objects.Store
}

func NewFiles(uploadDir string) *Files {
	return &Files{root: filepath.Join(uploadDir, "replays")}
}

func (files *Files) WithObjects(remote *objects.Store) *Files {
	files.remote = remote
	return files
}

func checkName(name string) error {
	if !safeName.MatchString(name) {
		return ErrInvalidName
	}
	return nil
}

func RelativePath(evaluationID string, uploadID string, key string) (string, error) {
	for _, name := range []string{evaluationID, uploadID, key} {
		if err := checkName(name); err != nil {
			return "", err
		}
	}
	return fmt.Sprintf("%s/%s/%s%s", evaluationID, uploadID, key, replayExtension), nil
}

func BinaryKeyFor(framesKey string) string {
	return strings.TrimSuffix(framesKey, replayExtension) + binaryExtension
}

func fileStem(name string) (string, bool) {
	for _, extension := range []string{replayExtension, binaryExtension} {
		if strings.HasSuffix(name, extension) {
			return strings.TrimSuffix(name, extension), true
		}
	}
	return "", false
}

func (files *Files) absolute(relative string) (string, error) {
	parts := strings.Split(relative, "/")
	if len(parts) != 3 {
		return "", ErrInvalidPath
	}
	stem, known := fileStem(parts[2])
	if !known {
		return "", ErrInvalidPath
	}
	for _, name := range []string{parts[0], parts[1], stem} {
		if err := checkName(name); err != nil {
			return "", err
		}
	}
	return filepath.Join(files.root, parts[0], parts[1], parts[2]), nil
}

func (files *Files) WriteChunk(evaluationID string, uploadID string, key string, offset int64, data []byte) (string, int64, error) {
	if len(data) > MaxChunkBytes {
		return "", 0, ErrChunkTooLarge
	}
	relative, err := RelativePath(evaluationID, uploadID, key)
	if err != nil {
		return "", 0, err
	}
	path, _ := files.absolute(relative)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", 0, err
	}
	size := int64(0)
	if info, err := os.Stat(path); err == nil {
		size = info.Size()
	}
	if offset > size {
		return relative, size, nil
	}
	if offset+int64(len(data)) > maxReplayBytes {
		return "", 0, ErrReplayTooLarge
	}
	handle, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return "", 0, err
	}
	defer handle.Close()
	if err := handle.Truncate(offset); err != nil {
		return "", 0, err
	}
	if _, err := handle.WriteAt(data, offset); err != nil {
		return "", 0, err
	}
	return relative, offset + int64(len(data)), nil
}

func (files *Files) Read(relative string) ([]byte, bool) {
	path, err := files.absolute(relative)
	if err != nil {
		return nil, false
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) && files.remote != nil {
		return files.readRemote(relative)
	}
	if err != nil {
		return nil, false
	}
	return data, true
}

func (files *Files) Exists(relative string) bool {
	path, err := files.absolute(relative)
	if err != nil {
		return false
	}
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) && files.remote != nil {
		_, found := files.statRemote(relative)
		return found
	}
	return err == nil && info.Mode().IsRegular()
}

func (files *Files) Size(relative string) *int64 {
	path, err := files.absolute(relative)
	if err != nil {
		return nil
	}
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) && files.remote != nil {
		if size, found := files.statRemote(relative); found {
			return &size
		}
	}
	if err != nil {
		return nil
	}
	size := info.Size()
	return &size
}

func (files *Files) WriteFile(evaluationID string, uploadID string, key string, data []byte) (string, error) {
	relative, err := RelativePath(evaluationID, uploadID, key)
	if err != nil {
		return "", err
	}
	return relative, files.WriteRelative(relative, data)
}

func (files *Files) WriteRelative(relative string, data []byte) error {
	path, err := files.absolute(relative)
	if err != nil {
		return err
	}
	if files.remote != nil {
		if err := files.putRemote(relative, data); err != nil {
			return err
		}
		return removeIfPresent(path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	temporaryPath := path + ".tmp"
	handle, err := os.Create(temporaryPath)
	if err != nil {
		return err
	}
	_, writeErr := handle.Write(data)
	syncErr := handle.Sync()
	closeErr := handle.Close()
	for _, err := range []error{writeErr, syncErr, closeErr} {
		if err != nil {
			os.Remove(temporaryPath)
			return err
		}
	}
	return os.Rename(temporaryPath, path)
}

func (files *Files) Remove(relative string) error {
	path, err := files.absolute(relative)
	if err != nil {
		return err
	}
	if err := removeIfPresent(path); err != nil {
		return err
	}
	if files.remote != nil {
		return files.removeRemote(relative)
	}
	return nil
}

func (files *Files) UploadIDs(evaluationID string) ([]string, error) {
	if err := checkName(evaluationID); err != nil {
		return nil, err
	}
	found := map[string]bool{}
	entries, err := os.ReadDir(filepath.Join(files.root, evaluationID))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, entry := range entries {
		found[entry.Name()] = true
	}
	if files.remote != nil {
		remote, err := files.listRemote(evaluationID)
		if err != nil {
			return nil, err
		}
		for relative := range remote {
			if parts := strings.Split(relative, "/"); len(parts) == 3 {
				found[parts[1]] = true
			}
		}
	}
	uploadIDs := []string{}
	for uploadID := range found {
		if safeName.MatchString(uploadID) {
			uploadIDs = append(uploadIDs, uploadID)
		}
	}
	return uploadIDs, nil
}

func (files *Files) RemoveUpload(evaluationID string, uploadID string) {
	if checkName(evaluationID) != nil || checkName(uploadID) != nil {
		return
	}
	folder := filepath.Join(files.root, evaluationID)
	os.RemoveAll(filepath.Join(folder, uploadID))
	os.Remove(folder)
	if files.remote != nil {
		files.removeRemotePrefix(evaluationID + "/" + uploadID)
	}
}

func removeIfPresent(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
