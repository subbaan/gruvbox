package desktop

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"github.com/subbaan/gruvbox/config"
	"github.com/subbaan/gruvbox/groove"
)

// mixLibrary is what the user has saved, for a mix to choose from. Files are
// read in the background and only again when they change. The projects folder
// and favourites come first; other recent projects may be on a slow drive, so
// no mix waits for them.
type mixLibrary struct {
	ready         bool // near is up to date for the next mix
	reading, away bool // near and far are being read
	favourites    []groove.GrooveSnapshot
	near, far     mixFiles
}

// mixFiles are project files by path. A set is replaced, never changed, so
// the background reader can use the last one.
type mixFiles map[string]mixFile

type mixFile struct {
	size    int64
	changed time.Time
	source  groove.MixSource
	usable  bool
}

// read reads the files, except those that are as they were in known. Files
// that are missing, broken or empty are left out of mixes.
func (known mixFiles) read(paths []string) mixFiles {
	files := mixFiles{}
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		f, ok := known[path]
		if !ok || f.size != info.Size() || !f.changed.Equal(info.ModTime()) {
			f = mixFile{size: info.Size(), changed: info.ModTime()}
			f.source, f.usable = readMixSource(path)
		}
		files[path] = f
	}
	return files
}

// readMixSource takes the groove that was selected when a project was saved,
// or its first if that pattern is empty.
func readMixSource(path string) (groove.MixSource, bool) {
	f, err := os.Open(path)
	if err != nil {
		return groove.MixSource{}, false
	}
	defer f.Close()
	p, err := groove.Decode(f)
	if err != nil {
		return groove.MixSource{}, false
	}
	for slot := 0; groove.PatternEmpty(p, p.Pattern); slot++ {
		if slot == groove.PatternCount {
			return groove.MixSource{}, false
		}
		if !groove.PatternEmpty(p, slot) {
			if err := groove.SelectPattern(&p, slot); err != nil {
				return groove.MixSource{}, false
			}
		}
	}
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	return groove.MixSource{Groove: groove.CaptureGroove(p, name), Name: name, ID: path}, true
}

func isGrooveFile(path string) bool { return slices.Contains(grooveFiles.Exts, filepath.Ext(path)) }

// readMixLibrary brings the library up to date in the background.
func (u *UI) readMixLibrary() {
	lib := &u.mix.library
	if !lib.reading {
		lib.reading = true
		known, folder, stars := lib.near, config.ProjectsDir, u.favouritesPath()
		fileWork(func() {
			paths := []string{}
			entries, _ := os.ReadDir(folder) // it may not have been made yet
			for _, e := range entries {
				if path := filepath.Join(folder, e.Name()); isGrooveFile(path) {
					paths = append(paths, path)
				}
			}
			near := known.read(paths)
			favourites, _ := groove.LoadFavourites(stars) // Groove history reports a broken file
			fyne.Do(func() {
				lib.near, lib.favourites = near, favourites
				lib.ready, lib.reading = true, false
			})
		})
	}
	if !lib.away {
		lib.away = true
		known, folder, list := lib.far, config.ProjectsDir, u.recentFilesFile()
		fileWork(func() {
			paths := []string{}
			for _, r := range loadRecent(list, "projects") {
				if isGrooveFile(r.Path) && filepath.Dir(r.Path) != folder {
					paths = append(paths, r.Path)
				}
			}
			far := known.read(paths)
			fyne.Do(func() { lib.far, lib.away = far, false })
		})
	}
}

// sources lists everything saved that could be mixed into, in a fixed order.
func (lib *mixLibrary) sources() []groove.MixSource {
	list := []groove.MixSource{}
	for _, s := range lib.favourites {
		list = append(list, groove.MixSource{Groove: s, Name: "★ " + shortGrooveLabel(s.Label), ID: s.ID})
	}
	for _, files := range []mixFiles{lib.near, lib.far} {
		for _, f := range files {
			if f.usable {
				list = append(list, f.source)
			}
		}
	}
	slices.SortStableFunc(list, func(a, b groove.MixSource) int { return strings.Compare(a.ID, b.ID) })
	return list
}
