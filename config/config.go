package config

import (
	"os"
	"path/filepath"
)

const (
	// Version is embedded at compile time
	Version = "3.0.0-alpha.101"
)

var (
	// BaseDir holds projects, sounds, themes and settings
	BaseDir string

	// ProjectsDir is where project files are saved
	ProjectsDir string

	// AudioDir holds everything that is audio, in the user's music folder
	AudioDir string

	// SamplesDir is where sample files are stored
	SamplesDir string

	// RecordingsDir is where recorded samples are saved
	RecordingsDir string

	// TrimmedDir is where trimmed samples are saved
	TrimmedDir string

	// VocalsDir is where Jam finds vocals to drop in
	VocalsDir string

	// SetsDir is where recorded sets are saved
	SetsDir string

	// ExportsDir is where WAVs are exported to
	ExportsDir string

	// StemsDir is where stems are exported to, a folder each time
	StemsDir string
)

// init initializes default paths
func init() {
	// Get user's home directory
	home, err := os.UserHomeDir()
	if err != nil {
		// Fallback to current directory if home not available
		home = "."
	}
	setDirs(filepath.Join(home, "Documents", "gruvbox"), filepath.Join(musicDir(home), "gruvbox"))
}

// musicDir is the user's music folder. One that is the home folder itself has
// been switched off.
func musicDir(home string) string {
	if dir := UserDir(home, "MUSIC"); dir != "" && dir != filepath.Clean(home) {
		return dir
	}
	return filepath.Join(home, "Music")
}

func setDirs(base, audio string) {
	BaseDir, AudioDir = base, audio
	ProjectsDir = filepath.Join(BaseDir, "projects")
	SamplesDir = filepath.Join(AudioDir, "samples")
	RecordingsDir = filepath.Join(SamplesDir, "recordings")
	TrimmedDir = filepath.Join(SamplesDir, "trimmed")
	VocalsDir = filepath.Join(SamplesDir, "vox")
	SetsDir = filepath.Join(AudioDir, "sets")
	ExportsDir = filepath.Join(AudioDir, "exports")
	StemsDir = filepath.Join(AudioDir, "stems")
}

// EnsureDirectories creates all required directories if they don't exist
func EnsureDirectories() error {
	dirs := []string{
		BaseDir,
		ProjectsDir,
		SamplesDir,
		RecordingsDir,
		TrimmedDir,
		VocalsDir,
		SetsDir,
		ExportsDir,
		StemsDir,
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
	}

	return nil
}

// SetBaseDir puts all of them, audio too, in one folder
func SetBaseDir(path string) error {
	setDirs(path, path)
	return EnsureDirectories()
}
