package simulator

import (
	"archive/zip"
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"

	"astroswarm/worker/internal/server/objects"
)

func (api *API) putRunFile(ctx context.Context, storedFilename string, content []byte, contentType string) error {
	return api.deps.Objects.PutBytes(ctx, objects.RunKey(storedFilename), content, contentType)
}

func (api *API) removeRunFile(ctx context.Context, storedFilename string) error {
	err := api.deps.Objects.Remove(ctx, objects.RunKey(storedFilename))
	if err != nil && objects.IsNotFound(err) {
		return nil
	}
	return err
}

func (api *API) removeRunFiles(ctx context.Context, storedFilenames []string) {
	for _, name := range storedFilenames {
		if err := api.removeRunFile(context.WithoutCancel(ctx), name); err != nil {
			api.deps.Logger.Printf("[WARNING] Could not remove run file %s: %v", name, err)
		}
	}
}

func (api *API) runFileExists(ctx context.Context, storedFilename string) bool {
	return storedFilename != "" && api.deps.Objects.Exists(ctx, objects.RunKey(storedFilename))
}

func (api *API) serveRunFile(w http.ResponseWriter, r *http.Request, storedFilename string, contentType string,
	downloadName string) (bool, error) {
	object, info, err := api.deps.Objects.Open(r.Context(), objects.RunKey(storedFilename))
	if err != nil {
		if objects.IsNotFound(err) {
			return false, nil
		}
		return false, err
	}
	defer object.Close()
	w.Header().Set("Content-Type", contentType)
	if downloadName != "" {
		w.Header().Set("Content-Disposition", "attachment; filename="+strconv.Quote(downloadName))
	}
	http.ServeContent(w, r, "", info.LastModified, object)
	return true, nil
}

func (api *API) readArchiveEntry(ctx context.Context, storedFilename string, matches func(name string) bool) ([]byte, bool, error) {
	object, info, err := api.deps.Objects.Open(ctx, objects.RunKey(storedFilename))
	if err != nil {
		return nil, false, err
	}
	defer object.Close()
	archive, err := zip.NewReader(object, info.Size)
	if err != nil {
		return nil, false, err
	}
	for _, file := range archive.File {
		if !matches(file.Name) {
			continue
		}
		reader, err := file.Open()
		if err != nil {
			return nil, false, err
		}
		defer reader.Close()
		content, err := io.ReadAll(reader)
		return content, true, err
	}
	return nil, false, nil
}

func isConfigName(name string) bool {
	return strings.HasSuffix(name, ".cfg") || strings.HasSuffix(name, ".json")
}

func isVideoName(name string) bool {
	return strings.HasSuffix(name, ".mp4") || strings.HasSuffix(name, ".webm")
}
