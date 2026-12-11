package version

var (
	Version    = "4.1.0"
	Commit     = "unknown"
	SourceHash = "unknown"
	BuildTime  = "unknown"
)

// String is the version printed by the c3po binary: the semantic version
// alone. The commit stamped into Commit is not part of it.
func String() string {
	return Version
}
