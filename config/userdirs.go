package config

import (
	"os"
	"path/filepath"
	"strings"
)

// UserDir reads one of the desktop's own folders, such as MUSIC or DOCUMENTS,
// from user-dirs.dirs (XDG_MUSIC_DIR="$HOME/Music"), or returns "". They have
// other names in other languages.
func UserDir(home, key string) string {
	config := os.Getenv("XDG_CONFIG_HOME")
	if config == "" {
		config = filepath.Join(home, ".config")
	}
	data, err := os.ReadFile(filepath.Join(config, "user-dirs.dirs"))
	if err != nil {
		return ""
	}
	return ParseUserDir(string(data), home, key)
}

func ParseUserDir(text, home, key string) string {
	want := "XDG_" + key + "_DIR="
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, want) {
			continue
		}
		v := strings.Trim(strings.TrimSpace(line[len(want):]), `"`)
		if rest, ok := strings.CutPrefix(v, "$HOME"); ok {
			return filepath.Join(home, strings.TrimPrefix(rest, "/"))
		}
		if strings.HasPrefix(v, "/") {
			return v
		}
		return ""
	}
	return ""
}
