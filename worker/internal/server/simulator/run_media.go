package simulator

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"astroswarm/worker/internal/server/httpx"
)

func (api *API) exportRun(w http.ResponseWriter, r *http.Request) error {
	run, err := api.requireRun(r)
	if err != nil {
		return err
	}
	var configData []byte
	if api.runFileExists(r.Context(), run.StoredFilename) {
		if content, found, err := api.readArchiveEntry(r.Context(), run.StoredFilename, isConfigName); err == nil && found {
			configData = content
		}
	}
	runJSON, err := json.MarshalIndent(run.toMap(), "", "  ")
	if err != nil {
		return err
	}
	entries := []uploadedFile{{name: "run.json", content: runJSON}}
	if configData != nil {
		entries = append(entries, uploadedFile{name: "config.json", content: configData})
	}
	archive, err := buildArchive(entries)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", "attachment; filename=run_"+safeFilename(run.Title)+"_"+run.ID+".zip")
	w.Header().Set("Content-Length", strconv.Itoa(len(archive)))
	w.WriteHeader(http.StatusOK)
	_, err = w.Write(archive)
	return err
}

func (api *API) downloadRun(w http.ResponseWriter, r *http.Request) error {
	run, err := api.requireRun(r)
	if err != nil {
		return err
	}
	if !api.runFileExists(r.Context(), run.StoredFilename) {
		return plainError(w, http.StatusNotFound, "File not found on server.")
	}
	if _, err := api.deps.Store.Pool.Exec(r.Context(),
		"UPDATE sim_runs SET download_count = COALESCE(download_count, 0) + 1 WHERE id = $1", run.ID); err != nil {
		return err
	}
	served, err := api.serveRunFile(w, r, run.StoredFilename, "application/zip", run.OriginalFilename)
	if err != nil || served {
		return err
	}
	return plainError(w, http.StatusNotFound, "File not found on server.")
}

func (api *API) runThumbnail(w http.ResponseWriter, r *http.Request) error {
	run, err := api.requireRun(r)
	if err != nil {
		return err
	}
	if run.ThumbnailFilename == nil || !api.runFileExists(r.Context(), *run.ThumbnailFilename) {
		if err := api.createMissingThumbnail(r, run); err != nil {
			return err
		}
	}
	if run.ThumbnailFilename == nil || *run.ThumbnailFilename == "" {
		return plainError(w, http.StatusNotFound, "No thumbnail available.")
	}
	served, err := api.serveRunFile(w, r, *run.ThumbnailFilename, "image/jpeg", "")
	if err != nil || served {
		return err
	}
	return plainError(w, http.StatusNotFound, "Thumbnail file not found on server.")
}

func (api *API) createMissingThumbnail(r *http.Request, run *simRun) error {
	if run.VideoFilename == nil || !api.runFileExists(r.Context(), *run.VideoFilename) {
		return nil
	}
	thumbnail, extracted := api.thumbnailFromStoredVideo(r.Context(), *run.VideoFilename)
	if !extracted {
		return nil
	}
	name := run.ID + ".jpg"
	if err := api.putRunFile(r.Context(), name, thumbnail, "image/jpeg"); err != nil {
		return err
	}
	if _, err := api.deps.Store.Pool.Exec(r.Context(), "UPDATE sim_runs SET thumbnail_filename = $2 WHERE id = $1", run.ID, name); err != nil {
		return err
	}
	run.ThumbnailFilename = &name
	return nil
}

func (api *API) runVideo(w http.ResponseWriter, r *http.Request) error {
	run, err := api.requireRun(r)
	if err != nil {
		return err
	}
	if run.VideoFilename != nil && *run.VideoFilename != "" {
		served, err := api.serveRunFile(w, r, *run.VideoFilename, "video/mp4", "")
		if err != nil || served {
			return err
		}
	}
	if !api.runFileExists(r.Context(), run.StoredFilename) {
		return plainError(w, http.StatusNotFound, "Video file not found on server.")
	}
	video, found, err := api.readArchiveEntry(r.Context(), run.StoredFilename, isVideoName)
	if err != nil {
		return err
	}
	if !found {
		return plainError(w, http.StatusNotFound, "No video found in run archive.")
	}
	w.Header().Set("Content-Type", "video/mp4")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(video))
	return nil
}

func (api *API) runConfig(w http.ResponseWriter, r *http.Request) error {
	run, err := api.requireRun(r)
	if err != nil {
		return err
	}
	if !api.runFileExists(r.Context(), run.StoredFilename) {
		return plainError(w, http.StatusNotFound, "Run archive not found on server.")
	}
	content, found, err := api.readArchiveEntry(r.Context(), run.StoredFilename, isConfigName)
	if err != nil {
		return plainError(w, http.StatusInternalServerError, "Failed to parse config: "+err.Error())
	}
	if !found {
		return plainError(w, http.StatusNotFound, "No config file found in run archive.")
	}
	config := decodeJSON(content)
	if config == nil && strings.TrimSpace(string(content)) != "null" {
		return plainError(w, http.StatusInternalServerError, "Failed to parse config: invalid JSON")
	}
	httpx.WriteJSON(w, http.StatusOK, config)
	return nil
}
