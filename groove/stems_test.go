package groove

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestStemsAlignedMix(t *testing.T) {
	for _, song := range []bool{false, true} {
		project := NewProject()
		project.BPM, project.Swing = 300, .2
		project.Tracks = []Track{NewTrack(Kick, 0), NewTrack(Kick, 1)}
		for i := range project.Tracks {
			tr := &project.Tracks[i]
			tr.Name = "../Drums / A"
			tr.Pan = float64(i) - .5
			Generate(tr, 0, "4 Floor")
			tr.Patterns[0].Steps[4].Probability = .45
		}
		delay := NewEffect(Delay)
		delay.Parameters["sync"], delay.Parameters["time"], delay.Parameters["mix"] = 0, .3, .4
		project.Tracks[0].Effects = []Effect{delay}
		section := NewSongSection(0)
		section.Repeats = 1
		section.Mutes = map[string]bool{project.Tracks[1].ID: true}
		project.Song = []SongSection{section}
		mode := TailWrap
		if song {
			mode = TailAppend
		}
		dir := filepath.Join(t.TempDir(), "take")
		var progress float64
		if err := ExportStems(context.Background(), dir, project, song, .1, mode, func(v float64) { progress = v }); err != nil {
			t.Fatal(err)
		}
		if progress != 1 {
			t.Fatal(progress)
		}
		size, err := exportLength(project, song, .1, mode)
		if err != nil {
			t.Fatal(err)
		}
		n := int(size.frames + size.tail)
		sum := make([]float32, n*2)
		for i := range project.Tracks {
			name := fmt.Sprintf("%02d-drums-a.wav", i+1)
			data, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			sample, err := LoadSample(name, bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if sample.Frames() != n || sample.Channels() != 2 || (sample.peak == 0) != (song && i == 1) {
				t.Fatal("length, channels or mute", sample.Frames(), sample.peak)
			}
			for j, v := range sample.data {
				sum[j] += v
			}
		}
		mix := NewPlayer()
		mix.Publish(project)
		mix.SetSongMode(song)
		mix.SetPlaying(true)
		mix.renderMix(make([]float32, size.warm*2))
		expected := make([]float32, len(sum))
		mix.renderMix(expected[:size.frames*2])
		if size.tail > 0 {
			mix.endExportNotes()
			mix.renderTail(expected[size.frames*2:])
		}
		for i, v := range expected {
			if sum[i] != v {
				t.Fatalf("song=%t sum at %d = %g, want %g", song, i, sum[i], v)
			}
		}
		if ExportStems(context.Background(), dir, project, song, 0, mode, nil) == nil {
			t.Fatal("overwrote existing folder")
		}
	}
}

func TestStemsCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dir := filepath.Join(t.TempDir(), "take")
	project := NewProject()
	err := ExportStems(ctx, dir, project, false, 0, TailAppend, func(float64) { cancel() })
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err = os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("partial set left behind", err)
	}
}
