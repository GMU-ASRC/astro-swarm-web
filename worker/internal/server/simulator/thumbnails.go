package simulator

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"astroswarm/worker/internal/server/objects"
)

const thumbnailTimeout = 30 * time.Second

func (api *API) thumbnailFromVideo(ctx context.Context, video []byte) ([]byte, bool) {
	return api.thumbnailFromTemporaryVideo(ctx, func(videoPath string) error {
		return os.WriteFile(videoPath, video, 0o600)
	})
}

func (api *API) thumbnailFromStoredVideo(ctx context.Context, videoFilename string) ([]byte, bool) {
	return api.thumbnailFromTemporaryVideo(ctx, func(videoPath string) error {
		return api.deps.Objects.DownloadToFile(ctx, objects.RunKey(videoFilename), videoPath)
	})
}

func (api *API) thumbnailFromTemporaryVideo(ctx context.Context, writeVideo func(videoPath string) error) ([]byte, bool) {
	folder, err := os.MkdirTemp("", "astroswarm-thumbnail-")
	if err != nil {
		api.deps.Logger.Printf("[WARNING] Could not create thumbnail folder: %v", err)
		return nil, false
	}
	defer os.RemoveAll(folder)
	videoPath := filepath.Join(folder, "video.mp4")
	if err := writeVideo(videoPath); err != nil {
		api.deps.Logger.Printf("[WARNING] Could not prepare video for thumbnail: %v", err)
		return nil, false
	}
	return api.extractThumbnail(ctx, videoPath, filepath.Join(folder, "thumbnail.jpg"))
}

func (api *API) extractThumbnail(ctx context.Context, videoPath string, thumbnailPath string) ([]byte, bool) {
	extractContext, cancel := context.WithTimeout(ctx, thumbnailTimeout)
	defer cancel()
	command := exec.CommandContext(extractContext, "ffmpeg", "-y", "-i", videoPath, "-vframes", "1", "-f", "image2", thumbnailPath)
	if output, err := command.CombinedOutput(); err != nil {
		api.deps.Logger.Printf("[WARNING] Could not extract run thumbnail: %v %s", err, lastLine(output))
		return nil, false
	}
	thumbnail, err := os.ReadFile(thumbnailPath)
	if err != nil || len(thumbnail) == 0 {
		return nil, false
	}
	return thumbnail, true
}

func lastLine(output []byte) string {
	end := len(output)
	for end > 0 && (output[end-1] == '\n' || output[end-1] == '\r') {
		end--
	}
	start := end
	for start > 0 && output[start-1] != '\n' {
		start--
	}
	return string(output[start:end])
}
