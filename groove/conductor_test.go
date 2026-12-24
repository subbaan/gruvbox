package groove

import (
	"reflect"
	"testing"
)

func TestConductorRiseDropAndKeep(t *testing.T) {
	project := NewProject()
	project.BPM = 300
	project.Tracks = []Track{NewTrack(Kick, 0), NewTrack(Snare, 1), NewTrack(Acid, 2), NewTrack(ClosedHat, 3), NewTrack(Clap, 4)}
	project.Tracks[4].Hold = true
	Generate(&project.Tracks[0], 0, "4 Floor")
	before := project.Clone()
	p := NewPlayer()
	p.ResetJamCapture()
	p.Publish(project)
	p.SetPlaying(true)
	const frames = SampleRate * 240 / 300
	bar := make([]float32, frames*2)
	p.Render(bar[:2])
	p.QueueConductor(Rise, 4, ConductorLevels{})
	p.Render(bar[2:])
	if a, q := p.Conductor(); a.Cue != "" || q.Cue != Rise {
		t.Fatal("rise launched early", a, q)
	}
	p.Render(bar[:2])
	for i := 1; i <= 4; i++ {
		a, q := p.Conductor()
		if a.Bar != i || a.Cue != Rise || q.Cue != "" || a.Levels[Tension] != float64(i*25) {
			t.Fatal(i, a, q)
		}
		p.Render(bar)
	}
	if a, _ := p.Conductor(); !a.Waiting {
		t.Fatal("did not hold after rise")
	}
	p.QueueConductor(Drop, 16, ConductorLevels{})
	p.Render(bar)
	if a, _ := p.Conductor(); a.Cue != "" || a.Levels != NeutralLevels() {
		t.Fatal("drop failed")
	}
	if !reflect.DeepEqual(before, project) {
		t.Fatal("live move edited project")
	}
	if _, err := p.AppendJam(&project, 5); err != nil {
		t.Fatal(err)
	}
	if err := project.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(project.Song) != 5 {
		t.Fatal("lost ramp", len(project.Song))
	}
	last := project.Song[3].Pattern
	wait := project.Song[4].Pattern
	if project.Tracks[0].Patterns[last].Steps[12].Active || !project.Tracks[0].Patterns[last].Steps[8].Active {
		t.Fatal("kick gap")
	}
	for _, s := range project.Tracks[0].Patterns[wait].Steps {
		if s.Active {
			t.Fatal("kick came back before drop")
		}
	}
	for i := 8; i < 16; i++ {
		if !project.Tracks[1].Patterns[last].Steps[i].Active {
			t.Fatal("missing roll", i)
		}
	}
	if project.Tracks[2].Patterns[last].State.Parameters["cutoff"] != 1 || !project.Tracks[3].Patterns[last].Steps[1].Active {
		t.Fatal("missing filter or hats")
	}
	for _, s := range project.Tracks[4].Patterns[last].Steps {
		if s.Active {
			t.Fatal("held clap changed")
		}
	}
}

func TestConductorNoAllocAndReset(t *testing.T) {
	p := NewPlayer()
	project := NewProject()
	project.Tracks = []Track{NewTrack(Acid, 0), NewTrack(ClosedHat, 1)}
	p.Publish(project)
	p.SetPlaying(true)
	var block [BlockSize * 2]float32
	p.Render(block[:])
	p.QueueConductor(Build, 8, ConductorLevels{})
	if n := testing.AllocsPerRun(50, func() {
		p.barPhase = 4
		for i := range p.active.tracks {
			p.active.tracks[i].voice.phase = 0
		}
		p.Render(block[:])
	}); n != 0 {
		t.Fatal("Render allocations", n)
	}
	p.QueueConductor(Strip, 1, ConductorLevels{})
	p.SetPlaying(false)
	p.SetPlaying(true)
	p.Render(block[:])
	if a, q := p.Conductor(); a.Cue != "" || q.Cue != "" || p.conductor.frame != nil {
		t.Fatal("move survived stop")
	}
}

func TestConductorLongestRise(t *testing.T) {
	p := NewPlayer()
	project := NewProject()
	project.BPM = 300
	p.Publish(project)
	p.SetPlaying(true)
	bar := make([]float32, SampleRate*240/300*2)
	p.Render(bar[:2])
	p.QueueConductor(Rise, ConductorLongest+10, ConductorLevels{})
	p.Render(bar[2:])
	last := NeutralLevels()
	for i := 1; i <= ConductorLongest; i++ {
		p.Render(bar[:2])
		a, _ := p.Conductor()
		if a.Bar != i || a.Bars != ConductorLongest || a.Waiting || a.Levels[Tension] <= last[Tension] {
			t.Fatal(i, a)
		}
		last = a.Levels
		p.Render(bar[2:])
	}
	p.Render(bar)
	if a, _ := p.Conductor(); !a.Waiting {
		t.Fatal("did not hold after the rise")
	}
}
