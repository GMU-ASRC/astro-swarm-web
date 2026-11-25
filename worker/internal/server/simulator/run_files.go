package simulator

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"astroswarm/worker/internal/server/httpx"
	"astroswarm/worker/internal/server/pytime"
	"astroswarm/worker/internal/server/store"
)

const (
	multipartMemory = 32 << 20
	maxTitleLength  = 80
	maxDescription  = 400
	maxAuthorLength = 60
)

var unsafeFilenameCharacters = regexp.MustCompile(`[^A-Za-z0-9_-]+`)

func safeFilename(value string) string {
	cleaned := strings.Trim(unsafeFilenameCharacters.ReplaceAllString(value, "_"), "_")
	if cleaned == "" {
		return "run"
	}
	return cleaned
}

func plainError(w http.ResponseWriter, status int, message string) error {
	httpx.WriteJSON(w, status, map[string]any{"error": message})
	return nil
}

func firstRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) > limit {
		return string(runes[:limit])
	}
	return text
}

type uploadedFile struct {
	name    string
	content []byte
}

func readUpload(r *http.Request, field string) (uploadedFile, error) {
	file, header, err := r.FormFile(field)
	if err != nil {
		return uploadedFile{}, err
	}
	defer file.Close()
	content, err := io.ReadAll(file)
	return uploadedFile{name: header.Filename, content: content}, err
}

func nameOr(name string, fallback string) string {
	if name == "" {
		return fallback
	}
	return name
}

func buildArchive(files []uploadedFile) ([]byte, error) {
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	for _, file := range files {
		entry, err := archive.Create(file.name)
		if err != nil {
			return nil, err
		}
		if _, err := entry.Write(file.content); err != nil {
			return nil, err
		}
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

type runUpload struct {
	title, description, author string
	runFile, configFile        uploadedFile
	videoFile                  uploadedFile
}

func (api *API) parseRunUpload(w http.ResponseWriter, r *http.Request) (*runUpload, error) {
	limit := api.deps.Config.MaxUploadBytes
	r.Body = http.MaxBytesReader(w, r.Body, limit+multipartMemory)
	if err := r.ParseMultipartForm(multipartMemory); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return nil, plainError(w, http.StatusRequestEntityTooLarge, "Total file size exceeds maximum size limit.")
		}
		return nil, plainError(w, http.StatusBadRequest, "Missing run_file, config_file, or video_file.")
	}
	runFile, runErr := readUpload(r, "run_file")
	configFile, configErr := readUpload(r, "config_file")
	videoFile, videoErr := readUpload(r, "video_file")
	if runErr != nil || configErr != nil || videoErr != nil {
		return nil, plainError(w, http.StatusBadRequest, "Missing run_file, config_file, or video_file.")
	}
	upload := &runUpload{
		title:       strings.TrimSpace(r.FormValue("title")),
		description: strings.TrimSpace(r.FormValue("description")),
		author:      "anonymous",
		runFile:     runFile,
		configFile:  configFile,
		videoFile:   videoFile,
	}
	if authorValues, present := r.MultipartForm.Value["author"]; present && len(authorValues) > 0 {
		upload.author = strings.TrimSpace(authorValues[0])
	}
	if upload.author == "" {
		upload.author = "anonymous"
	}
	if upload.title == "" {
		return nil, plainError(w, http.StatusBadRequest, "Title is required.")
	}
	if runFile.name == "" || strings.ToLower(filepath.Ext(runFile.name)) != ".run" {
		return nil, plainError(w, http.StatusBadRequest, "run_file must be a .run file.")
	}
	if int64(len(runFile.content)+len(configFile.content)+len(videoFile.content)) > limit {
		return nil, plainError(w, http.StatusRequestEntityTooLarge, "Total file size exceeds maximum size limit.")
	}
	return upload, nil
}

func (api *API) uploadRun(w http.ResponseWriter, r *http.Request) error {
	upload, err := api.parseRunUpload(w, r)
	if upload == nil {
		return err
	}
	ctx := r.Context()
	runID := uuid.NewString()
	storedFilename, videoFilename := runID+".zip", runID+".mp4"
	archive, err := buildArchive([]uploadedFile{
		{name: nameOr(upload.runFile.name, "run.run"), content: upload.runFile.content},
		{name: nameOr(upload.configFile.name, "config.json"), content: upload.configFile.content},
		{name: nameOr(upload.videoFile.name, "video.mp4"), content: upload.videoFile.content},
	})
	if err != nil {
		return err
	}
	storedFiles := []string{}
	if err := api.putRunFile(ctx, storedFilename, archive, "application/zip"); err != nil {
		return err
	}
	storedFiles = append(storedFiles, storedFilename)
	if err := api.putRunFile(ctx, videoFilename, upload.videoFile.content, "video/mp4"); err != nil {
		api.removeRunFiles(ctx, storedFiles)
		return err
	}
	storedFiles = append(storedFiles, videoFilename)
	var thumbnailFilename *string
	if thumbnail, extracted := api.thumbnailFromVideo(ctx, upload.videoFile.content); extracted {
		name := runID + ".jpg"
		if err := api.putRunFile(ctx, name, thumbnail, "image/jpeg"); err == nil {
			thumbnailFilename = &name
			storedFiles = append(storedFiles, name)
		}
	}
	if err := api.insertRun(ctx, runID, upload, storedFilename, videoFilename, thumbnailFilename, len(archive)); err != nil {
		api.removeRunFiles(ctx, storedFiles)
		return err
	}
	run, err := api.findRun(r, runID)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, run.toMap())
	return nil
}

func (api *API) insertRun(ctx context.Context, runID string, upload *runUpload, storedFilename string, videoFilename string,
	thumbnailFilename *string, fileSize int) error {
	metadata, err := extractRunMetadata(upload.runFile.content)
	if err != nil {
		metadata = defaultRunMetadata()
	}
	species, err := store.JSONParameter(metadata.species)
	if err != nil {
		return err
	}
	_, err = api.deps.Store.Pool.Exec(ctx, "INSERT INTO sim_runs ("+runColumns+`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8,
		$9, $10::json, $11, $12, $13, $14, 0, $15)`,
		runID, firstRunes(upload.title, maxTitleLength), firstRunes(upload.description, maxDescription),
		firstRunes(upload.author, maxAuthorLength), upload.title+".zip", storedFilename, thumbnailFilename, videoFilename,
		fileSize, species, metadata.robotCount, metadata.frameCount, metadata.arenaWidth, metadata.arenaHeight, pytime.Now())
	return err
}

func (api *API) deleteRun(w http.ResponseWriter, r *http.Request) error {
	if _, err := api.deps.Auth.RequireAdmin(r); err != nil {
		return err
	}
	run, err := api.requireRun(r)
	if err != nil {
		return err
	}
	stored := []string{run.StoredFilename}
	for _, optional := range []*string{run.ThumbnailFilename, run.VideoFilename} {
		if optional != nil && *optional != "" {
			stored = append(stored, *optional)
		}
	}
	for _, name := range stored {
		if err := api.removeRunFile(r.Context(), name); err != nil {
			return err
		}
	}
	if _, err := api.deps.Store.Pool.Exec(r.Context(), "DELETE FROM sim_runs WHERE id = $1", run.ID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
