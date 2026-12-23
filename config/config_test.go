package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAudioGoesInTheMusicFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	if got := musicDir(home); got != filepath.Join(home, "Music") {
		t.Fatal(got)
	}
	if err := os.MkdirAll(filepath.Join(home, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]string{
		"XDG_MUSIC_DIR=\"$HOME/Musik\"\n":                       filepath.Join(home, "Musik"),
		"# comment\nXDG_MUSIC_DIR=\"/media/big/music\"\n":       "/media/big/music",
		"XDG_MUSIC_DIR=\"$HOME/\"\n":                            filepath.Join(home, "Music"), // switched off
		"XDG_DOCUMENTS_DIR=\"$HOME/Texts\"\nXDG_MUSIC_DIR=\"\"": filepath.Join(home, "Music"),
	} {
		if err := os.WriteFile(filepath.Join(home, "config", "user-dirs.dirs"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := musicDir(home); got != want {
			t.Errorf("%q gives %s", text, got)
		}
	}
}

func TestFoldersUnderOneBase(t *testing.T) {
	base := filepath.Join(t.TempDir(), "gruvbox")
	was, audio := BaseDir, AudioDir
	defer setDirs(was, audio)
	if err := SetBaseDir(base); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{ProjectsDir, RecordingsDir, TrimmedDir, VocalsDir, SetsDir, ExportsDir, StemsDir} {
		if rel, err := filepath.Rel(base, dir); err != nil || rel[0] == '.' {
			t.Errorf("%s is outside", dir)
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			t.Errorf("%s was not made", dir)
		}
	}
}
