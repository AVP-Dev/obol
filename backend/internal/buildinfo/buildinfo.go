package buildinfo

// Set at build time via -ldflags "-X github.com/avpdev/obol/internal/buildinfo.Version=...".
var (
	Version = "dev"
	Commit  = "local"
	BuiltAt = ""
)

type Info struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
	BuiltAt string `json:"built_at,omitempty"`
}

func Current() Info {
	return Info{
		Version: Version,
		Commit:  Commit,
		BuiltAt: BuiltAt,
	}
}
