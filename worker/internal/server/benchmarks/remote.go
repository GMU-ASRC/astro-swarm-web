package benchmarks

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"astroswarm/worker/internal/server/objects"
)

const (
	remotePrefix   = "replays/"
	remoteTimeout  = 2 * time.Minute
	publishWorkers = 16
)

func remoteContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), remoteTimeout)
}

func (files *Files) readRemote(relative string) ([]byte, bool) {
	ctx, cancel := remoteContext()
	defer cancel()
	object, _, err := files.remote.Open(ctx, remotePrefix+relative)
	if err != nil {
		return nil, false
	}
	defer object.Close()
	data, err := io.ReadAll(object)
	return data, err == nil
}

func (files *Files) statRemote(relative string) (int64, bool) {
	ctx, cancel := remoteContext()
	defer cancel()
	info, found, err := files.remote.Stat(ctx, remotePrefix+relative)
	return info.Size, err == nil && found
}

func (files *Files) putRemote(relative string, data []byte) error {
	ctx, cancel := remoteContext()
	defer cancel()
	return files.remote.PutBytes(ctx, remotePrefix+relative, data, "application/octet-stream")
}

func (files *Files) removeRemote(relative string) error {
	ctx, cancel := remoteContext()
	defer cancel()
	return files.remote.Remove(ctx, remotePrefix+relative)
}

func (files *Files) listRemote(folder string) (map[string]objects.Listed, error) {
	ctx, cancel := remoteContext()
	defer cancel()
	listed, err := files.remote.List(ctx, remotePrefix+folder+"/")
	if err != nil {
		return nil, err
	}
	relative := make(map[string]objects.Listed, len(listed))
	for key, object := range listed {
		relative[strings.TrimPrefix(key, remotePrefix)] = object
	}
	return relative, nil
}

func (files *Files) removeRemotePrefix(folder string) {
	listed, err := files.listRemote(folder)
	if err != nil {
		return
	}
	for relative := range listed {
		files.removeRemote(relative)
	}
}

func (files *Files) localReplays(evaluationID string) ([]string, error) {
	folder := filepath.Join(files.root, evaluationID)
	relatives := []string{}
	err := filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil || entry.IsDir() {
			return err
		}
		relative, err := filepath.Rel(files.root, path)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		if _, err := files.absolute(relative); err == nil {
			relatives = append(relatives, relative)
		}
		return nil
	})
	return relatives, err
}

func matches(data []byte, object objects.Listed) bool {
	sum := md5.Sum(data)
	return object.Size == int64(len(data)) && object.ETag == hex.EncodeToString(sum[:])
}

func (files *Files) publishFile(ctx context.Context, relative string) error {
	path, err := files.absolute(relative)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	key := remotePrefix + relative
	if err := files.remote.PutBytes(ctx, key, data, "application/octet-stream"); err != nil {
		return err
	}
	listed, err := files.remote.List(ctx, key)
	if err != nil {
		return err
	}
	if copied, found := listed[key]; !found || !matches(data, copied) {
		return errors.New("its copy in object storage is missing or different")
	}
	return os.Remove(path)
}

func (files *Files) PublishEvaluation(ctx context.Context, evaluationID string) ([]string, error) {
	if files.remote == nil {
		return nil, nil
	}
	if err := checkName(evaluationID); err != nil {
		return nil, err
	}
	relatives, err := files.localReplays(evaluationID)
	if err != nil {
		return nil, err
	}
	problems := []string{}
	var lock sync.Mutex
	var group sync.WaitGroup
	queue := make(chan string)
	for range publishWorkers {
		group.Add(1)
		go func() {
			defer group.Done()
			for relative := range queue {
				if err := files.publishFile(ctx, relative); err != nil {
					lock.Lock()
					problems = append(problems, fmt.Sprintf("%s stays on disk: %v", relative, err))
					lock.Unlock()
				}
			}
		}()
	}
	for _, relative := range relatives {
		queue <- relative
	}
	close(queue)
	group.Wait()
	folder := filepath.Join(files.root, evaluationID)
	uploads, _ := os.ReadDir(folder)
	for _, upload := range uploads {
		os.Remove(filepath.Join(folder, upload.Name()))
	}
	os.Remove(folder)
	return problems, ctx.Err()
}
