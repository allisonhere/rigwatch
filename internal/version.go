package internal

var (
	Version   = "dev"
	GitCommit = "unknown"
	BuildDate = "unknown"
	GitTag    = "unknown"
)

func FullVersion() string {
	if Version == "dev" && GitCommit != "unknown" {
		commit := GitCommit
		if len(commit) > 8 {
			commit = commit[:8]
		}
		return "dev+" + commit
	}
	return Version
}

func ShortVersion() string {
	return Version
}
