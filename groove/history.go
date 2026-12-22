package groove

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Groove history (alpha.45): each randomise result can be brought back, and
// favourites are kept on disk. See TRACK_BUILDER_PLAN.md.

// GrooveSnapshot is one pattern's groove: tempo, swing, key and each track's
// part in that pattern with its sound. Restoring matches parts to tracks by
// kind, in order, so a favourite works in any project with similar tracks.
type GrooveSnapshot struct {
	ID    string         `json:"id"`
	Label string         `json:"label"`
	Saved time.Time      `json:"saved"`
	BPM   float64        `json:"bpm"`
	Swing float64        `json:"swing"`
	Key   *Key           `json:"key,omitempty"`
	Style string         `json:"style,omitempty"`
	Parts []SnapshotPart `json:"parts"`
}

// SnapshotMix is optional for favourites from before alpha.64.
type SnapshotMix struct {
	Level  float64 `json:"level"`
	Pan    float64 `json:"pan"`
	Mute   bool    `json:"mute,omitempty"`
	Solo   bool    `json:"solo,omitempty"`
	Colour int     `json:"colour"`
}

type SnapshotPart struct {
	Mix             *SnapshotMix       `json:"mix,omitempty"`
	Kind            Kind               `json:"kind"`
	Name            string             `json:"name"`
	Role            string             `json:"role,omitempty"`
	Pattern         Pattern            `json:"pattern"`
	Parameters      map[string]float64 `json:"parameters"`
	LFOs            [2]LFO             `json:"lfos"`
	Effects         []Effect           `json:"effects,omitempty"`
	EffectsBypassed bool               `json:"effects_bypassed,omitempty"`
	Trim            float64            `json:"trim_db,omitempty"`
}

// CaptureGroove snapshots the selected pattern.
func CaptureGroove(p Project, label string) GrooveSnapshot {
	s := GrooveSnapshot{ID: newID(), Label: label, Saved: time.Now(), BPM: p.BPM, Swing: p.Swing, Style: p.Style}
	if p.Key != nil {
		key := *p.Key
		s.Key = &key
	}
	for _, t := range p.Tracks {
		// Capture the live knobs, including edits since the last recall.
		sound := t
		pattern := clonePattern(t.Patterns[p.Pattern])
		pattern.State = nil
		s.Parts = append(s.Parts, SnapshotPart{Mix: &SnapshotMix{t.Level, t.Pan, t.Mute, t.Solo, t.Colour}, Kind: t.Kind, Name: t.Name, Role: t.Role, Pattern: pattern,
			Parameters: cloneMap(sound.Parameters), LFOs: sound.LFOs, Effects: cloneEffects(sound.Effects), EffectsBypassed: sound.EffectsBypassed, Trim: sound.Trim})
	}
	return s
}

// RestoreGroove writes a snapshot into the selected pattern. Held tracks stay
// as they are, and so do tempo and key when a held track keeps notes, as for
// Randomise all. Tracks with no matching part keep theirs. It reports how
// many parts found a track.
func RestoreGroove(p *Project, s GrooveSnapshot) (matched int, err error) {
	if len(s.Parts) == 0 {
		return 0, fmt.Errorf("this groove has no parts")
	}
	slot := p.Pattern
	keptNotes, kept := false, false
	for _, t := range p.Tracks {
		if t.Hold {
			kept = true
			keptNotes = keptNotes || t.Kind.synthPart() && hasNotes(t.Patterns[slot])
		}
	}
	if !kept {
		p.BPM, p.Swing = s.BPM, s.Swing
	}
	if s.Key != nil && !keptNotes {
		key := *s.Key
		p.Key = &key
	}
	p.Style = s.Style
	used := map[int]bool{}
	for _, part := range s.Parts {
		for i := range p.Tracks {
			t := &p.Tracks[i]
			if used[i] || t.Kind != part.Kind {
				continue
			}
			used[i] = true
			matched++
			if t.Hold {
				break
			}
			pattern := clonePattern(part.Pattern)
			pattern.State = nil
			t.Patterns[slot] = pattern
			t.Role = part.Role
			if t.Kind != Sampler {
				t.Parameters = cloneMap(part.Parameters)
				fillParameterDefaults(t.Kind, t.Parameters)
				t.LFOs, t.Effects, t.EffectsBypassed, t.Trim = part.LFOs, cloneEffects(part.Effects), part.EffectsBypassed, part.Trim
			}
			prunePatternFXLocks(&t.Patterns[slot], t.Effects)
			break
		}
	}
	if matched == 0 {
		return 0, fmt.Errorf("none of this groove's parts match a track here")
	}
	return matched, nil
}

// NewFromGroove restores the original lineup without touching a different
// project's held parts or shared tracks. Favourites never contain sample audio.
func NewFromGroove(s GrooveSnapshot) (Project, error) {
	p := NewProject()
	p.Tracks = nil
	for i, part := range s.Parts {
		t := NewTrack(part.Kind, i)
		t.Name = part.Name
		if m := part.Mix; m != nil {
			t.Level, t.Pan, t.Mute, t.Solo, t.Colour = m.Level, m.Pan, m.Mute, m.Solo, m.Colour
		}
		p.Tracks = append(p.Tracks, t)
	}
	if _, err := RestoreGroove(&p, s); err != nil {
		return Project{}, err
	}
	return p, p.Validate()
}

// LoadFavourites reads saved favourite grooves; a missing file is no
// favourites.
func LoadFavourites(path string) ([]GrooveSnapshot, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var list []GrooveSnapshot
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("favourite grooves: %w", err)
	}
	return list, nil
}

// SaveFavourites writes the favourites atomically.
func SaveFavourites(path string, list []GrooveSnapshot) error {
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return writeWhole(path, data)
}

// writeWhole replaces a small settings file in one go, so a crash cannot
// leave half of one.
func writeWhole(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".gruvbox-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
