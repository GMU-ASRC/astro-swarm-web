package objects

const RunsPrefix = "runs/"

func RunKey(storedFilename string) string {
	return RunsPrefix + storedFilename
}
