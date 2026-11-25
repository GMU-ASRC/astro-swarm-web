package migrations

import (
	"context"
	"fmt"
	"os"
)

type copyRunFilesMigration struct{}

func (copyRunFilesMigration) Version() int      { return 9 }
func (copyRunFilesMigration) Name() string      { return "copy_run_files_to_object_storage" }
func (copyRunFilesMigration) ChangesData() bool { return false }
func (copyRunFilesMigration) Manual() bool      { return true }

func (copyRunFilesMigration) Describe(ctx context.Context, run *Context) []string {
	files, err := listLocalRunFiles(run.UploadDir)
	if err != nil {
		return []string{err.Error()}
	}
	var totalBytes int64
	for _, file := range files {
		totalBytes += file.size
	}
	return []string{
		fmt.Sprintf("Copy %d simulator run files (%d bytes) from %s into object storage", len(files), totalBytes, localRunsFolder(run.UploadDir)),
		"Files already in object storage with the same size are skipped, so a stopped copy resumes",
		"Verification compares the SHA-256 of every local file with its copy",
		"Local files are not changed; migration 10 removes them later",
		"Runs only with `astroserver migrate --manual --only 9`",
	}
}

func (copyRunFilesMigration) Run(ctx context.Context, run *Context) error {
	files, err := listLocalRunFiles(run.UploadDir)
	if err != nil || len(files) == 0 {
		return err
	}
	if err := requireObjects(run); err != nil {
		return err
	}
	copied, skipped := 0, 0
	for index, file := range files {
		info, found, err := run.Objects.Stat(ctx, file.key)
		if err != nil {
			return err
		}
		if found && info.Size == file.size {
			skipped++
		} else {
			if err := run.Objects.PutFile(ctx, file.key, file.path, runFileContentType(file.path)); err != nil {
				return fmt.Errorf("copy %s: %w", file.key, err)
			}
			copied++
		}
		if (index+1)%runFilesProgressStep == 0 {
			run.Log("Checked %d of %d run files: %d copied, %d already present", index+1, len(files), copied, skipped)
		}
	}
	run.Log("Run files: %d copied, %d already present", copied, skipped)
	return nil
}

func (copyRunFilesMigration) Verify(ctx context.Context, run *Context) []string {
	files, err := listLocalRunFiles(run.UploadDir)
	if err != nil {
		return []string{err.Error()}
	}
	if len(files) == 0 {
		return nil
	}
	if err := requireObjects(run); err != nil {
		return []string{err.Error()}
	}
	problems, err := compareAllWithObjects(ctx, run, files)
	if err != nil {
		problems = append(problems, err.Error())
	}
	return problems
}

type removeLocalRunFilesMigration struct{}

func (removeLocalRunFilesMigration) Version() int      { return 10 }
func (removeLocalRunFilesMigration) Name() string      { return "remove_local_run_files" }
func (removeLocalRunFilesMigration) ChangesData() bool { return true }
func (removeLocalRunFilesMigration) Manual() bool      { return true }

func (removeLocalRunFilesMigration) Describe(ctx context.Context, run *Context) []string {
	files, err := listLocalRunFiles(run.UploadDir)
	if err != nil {
		return []string{err.Error()}
	}
	return []string{
		fmt.Sprintf("Delete %d local simulator run files from %s", len(files), localRunsFolder(run.UploadDir)),
		"Each file is compared with its copy in object storage by SHA-256 right before it is deleted",
		"A file whose copy is missing or different is kept and the migration fails",
		"Runs only with `astroserver migrate --manual`, after migration 9 is done and a fresh backup exists",
	}
}

func (removeLocalRunFilesMigration) Run(ctx context.Context, run *Context) error {
	var copyStatus string
	if err := run.Scalar(ctx, "SELECT coalesce((SELECT status FROM schema_migrations WHERE version = 9), '')", &copyStatus); err != nil {
		return err
	}
	if copyStatus != statusDone {
		return fmt.Errorf("migration 009 copy_run_files_to_object_storage must be done first")
	}
	files, err := listLocalRunFiles(run.UploadDir)
	if err != nil || len(files) == 0 {
		return err
	}
	if err := requireObjects(run); err != nil {
		return err
	}
	kept := []string{}
	removed := 0
	for _, file := range files {
		problem, err := compareWithObject(ctx, run.Objects, file)
		if err != nil {
			return err
		}
		if problem != "" {
			kept = append(kept, problem)
			continue
		}
		if err := os.Remove(file.path); err != nil {
			return err
		}
		removed++
		if removed%runFilesProgressStep == 0 {
			run.Log("Removed %d of %d run files", removed, len(files))
		}
	}
	run.Log("Removed %d local run files", removed)
	for index, problem := range kept {
		if index >= problemsShown {
			run.Log("... and %d more kept", len(kept)-problemsShown)
			break
		}
		run.Log("Kept: %s", problem)
	}
	if len(kept) > 0 {
		return fmt.Errorf("%d run files were kept because their copy in object storage is missing or different", len(kept))
	}
	os.Remove(localRunsFolder(run.UploadDir))
	return nil
}

func (removeLocalRunFilesMigration) Verify(ctx context.Context, run *Context) []string {
	files, err := listLocalRunFiles(run.UploadDir)
	if err != nil {
		return []string{err.Error()}
	}
	problems := []string{}
	for _, file := range files {
		problems = append(problems, fmt.Sprintf("%s is still on disk", file.path))
	}
	return problems
}
