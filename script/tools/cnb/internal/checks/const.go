package checks

// Project-wide conventions and file names.
const (
	// FileBuildpackManifest is the buildpack metadata file name.
	FileBuildpackManifest = "buildpack.toml"
	// FileOfficialMetadata is the metadata file saved when extracting an official builder.
	FileOfficialMetadata = "builder-metadata.json"

	// StageRun is the run image stage name.
	StageRun = "run"

	// AssetLifecyclePrefix is the lifecycle asset reference prefix.
	AssetLifecyclePrefix = "lifecycle@"
)

// dockerfileVar renders the Dockerfile syntax for referencing an ARG/ENV
// value: ${NAME}.
//
// This is Dockerfile grammar, not a pipeline placeholder; it lives here so the
// format is written once.
func dockerfileVar(name string) string { return "${" + name + "}" }
