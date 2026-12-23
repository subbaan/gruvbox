package groove

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// setPlayer plays a groove as the desktop does.
func setPlayer(t *testing.T) *Player {
	t.Helper()
	p := NewProject()
	Generate(&p.Tracks[0], 0, "Acid")
	p.Tracks[2].Patterns[0].Steps[0].Active = true
	player := NewPlayer()
	player.EnableLiveBus()
	player.Publish(p)
	return player
}

// play renders seconds and returns them as the sound card gets them.
func play(player *Player, seconds float64) []byte {
	var out bytes.Buffer
	block := make([]float32, BlockSize*2)
	for range int(seconds * SampleRate / BlockSize) {
		player.Render(block)
		for _, v := range block {
			_ = binary.Write(&out, binary.LittleEndian, int16(v*32767))
		}
	}
	return out.Bytes()
}

// sound checks a WAV's header against its length and returns its samples.
func sound(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 44 || string(data[:4]) != "RIFF" || string(data[36:40]) != "data" {
		t.Fatalf("%s is no WAV", filepath.Base(path))
	}
	if riff, size := binary.LittleEndian.Uint32(data[4:]), binary.LittleEndian.Uint32(data[40:]); int(size) != len(data)-44 || riff != size+36 {
		t.Fatalf("%s says %d and %d bytes, and has %d", filepath.Base(path), riff, size, len(data)-44)
	}
	if _, err := LoadSample("set.wav", bytes.NewReader(data)); err != nil { // the app can read it back
		t.Fatal(err)
	}
	return data[44:]
}

func TestSetIsWhatIsHeard(t *testing.T) {
	path := filepath.Join(t.TempDir(), "set.wav")
	player := setPlayer(t)
	set, err := player.RecordSet(path)
	if err != nil {
		t.Fatal(err)
	}
	play(player, 1) // stopped: nothing yet
	if s := set.Status(); s.Seconds != 0 {
		t.Fatalf("recorded %.2f s of silence", s.Seconds)
	}
	player.SetPlaying(true)
	set.Note("The start", 0, false)
	want := play(player, 3)
	player.HoldEffect(FilterSweep)
	set.Note("A sweep", 0, true)
	set.Note("Never reached", 60, true)
	want = append(want, play(player, 1)...)
	player.HoldEffect(Dry)
	player.SetPlaying(false)
	rest := play(player, 2)
	player.SetPlaying(true)
	more := play(player, 1)
	status := set.Finish()
	play(player, 1) // not recorded any more
	if status.Err != nil || status.Lost != 0 || status.Bytes == 0 {
		t.Fatalf("%+v", status)
	}
	got := sound(t, path)
	if int64(len(got)) != status.Bytes {
		t.Fatal("the wrong size was given")
	}
	if !bytes.Equal(got[:len(want)], want) {
		t.Fatal("the file is not what was heard")
	}
	tail := len(got) - len(want) - len(more)
	if seconds := float64(tail) / 4 / SampleRate; seconds < .2 || seconds > .3 {
		t.Fatalf("%.2f s kept of a stop", seconds)
	}
	if !bytes.Equal(got[len(want):len(want)+tail], rest[:tail]) || !bytes.Equal(got[len(want)+tail:], more) {
		t.Fatal("wrong after the stop")
	}
	list, err := os.ReadFile(filepath.Join(filepath.Dir(path), "set - track list.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if text := string(list); !strings.Contains(text, "    0:00  The start\n") || !strings.Contains(text, "    0:02      A sweep\n") || strings.Contains(text, "Never") {
		t.Fatalf("track list:\n%s", text)
	}
}

func TestSetLeavesAnOlderTrackListAlone(t *testing.T) {
	dir := t.TempDir()
	list := filepath.Join(dir, "set - track list.txt")
	if err := os.WriteFile(list, []byte("an older set"), 0o644); err != nil {
		t.Fatal(err)
	}
	player := setPlayer(t)
	set, err := player.RecordSet(filepath.Join(dir, "set.wav"))
	if err != nil {
		t.Fatal(err)
	}
	player.SetPlaying(true)
	set.Note("The start", 0, false)
	play(player, .2)
	set.Finish()
	old, _ := os.ReadFile(list)
	next, _ := os.ReadFile(filepath.Join(dir, "set - track list (2).txt"))
	if string(old) != "an older set" || !strings.Contains(string(next), "The start") {
		t.Fatalf("%q and %q", old, next)
	}
}

func TestSetThatNeverPlayedLeavesNoFiles(t *testing.T) {
	dir := t.TempDir()
	set, err := setPlayer(t).RecordSet(filepath.Join(dir, "set.wav"))
	if err != nil {
		t.Fatal(err)
	}
	set.Finish()
	if files, _ := os.ReadDir(dir); len(files) != 0 {
		t.Fatal(files)
	}
	if _, err := setPlayer(t).RecordSet(filepath.Join(dir, "no", "set.wav")); err == nil {
		t.Fatal("recorded into a folder that is not there")
	}
}

// Before a WAV gets too long for its format, the next one carries on.
func TestSetGoesOnInAnotherFile(t *testing.T) {
	dir := t.TempDir()
	mine := filepath.Join(dir, "set (2).wav")
	if err := os.WriteFile(mine, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	player := setPlayer(t)
	set := &SetRecorder{path: filepath.Join(dir, "set.wav"), open: openSetFile, limit: SampleRate * 4, header: time.Second}
	if err := set.start(player); err != nil {
		t.Fatal(err)
	}
	player.SetPlaying(true)
	want := play(player, 2.5)
	set.Note("Late", 0, false)
	want = append(want, play(player, .2)...)
	status := set.Finish()
	names, got := []string{}, []byte{}
	for _, path := range status.Files {
		names = append(names, filepath.Base(path))
		got = append(got, sound(t, path)...)
	}
	if strings.Join(names, ",") != "set.wav,set (3).wav,set (4).wav" || !bytes.Equal(got, want) {
		t.Fatalf("%v, %d bytes of %d", names, len(got), len(want))
	}
	if data, _ := os.ReadFile(mine); string(data) != "mine" {
		t.Fatal("wrote over someone's file")
	}
	list, _ := os.ReadFile(filepath.Join(dir, "set - track list.txt"))
	if !strings.HasSuffix(string(list), "\nset (4).wav\n\n    0:00  Late\n") {
		t.Fatalf("track list:\n%s", list)
	}
}

// badFile is a file on a disk that stalls or is full.
type badFile struct {
	setFile
	gate chan struct{} // Write waits for this
	room int           // bytes left; -1 = no end
}

func (f *badFile) Write(data []byte) (int, error) {
	if f.gate != nil && len(data) > 44 {
		<-f.gate
	}
	if f.room >= 0 && len(data) > f.room {
		n, _ := f.setFile.Write(data[:f.room])
		f.room = 0
		return n, syscall.ENOSPC
	}
	if f.room >= 0 {
		f.room -= len(data)
	}
	return f.setFile.Write(data)
}

func badSet(t *testing.T, player *Player, gate chan struct{}, room int) (*SetRecorder, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "set.wav")
	set := &SetRecorder{path: path, limit: setFileLimit, header: time.Hour, open: func(path string, replace bool) (setFile, error) {
		f, err := openSetFile(path, replace)
		return &badFile{f, gate, room}, err
	}}
	if err := set.start(player); err != nil {
		t.Fatal(err)
	}
	return set, path
}

func TestSetOnAFullDiskKeepsWhatFits(t *testing.T) {
	player := setPlayer(t)
	set, path := badSet(t, player, nil, 44+400_003) // not a whole number of frames
	player.SetPlaying(true)
	want := play(player, 4)
	select {
	case <-set.Ended():
	case <-time.After(10 * time.Second):
		t.Fatal("it did not end by itself")
	}
	if player.set.Load() != nil {
		t.Fatal("still recording")
	}
	status := set.Finish()
	if status.Err == nil {
		t.Fatal("nothing was said about it")
	}
	if got := sound(t, path); len(got) != 400_000 || !bytes.Equal(got, want[:len(got)]) {
		t.Fatalf("kept %d bytes", len(got))
	}
}

// A disk that stalls for longer than the ring lasts costs some of the
// recording, but never holds up the music.
func TestSetOnASlowDiskCountsWhatIsLost(t *testing.T) {
	player := setPlayer(t)
	gate := make(chan struct{})
	set, path := badSet(t, player, gate, -1)
	player.SetPlaying(true)
	block := make([]float32, BlockSize*2)
	blocks := setRingFrames/BlockSize + 400
	for range blocks {
		player.Render(block)
	}
	lost := set.Status().Lost
	close(gate)
	status := set.Finish()
	if lost < 1 || status.Err != nil || status.Lost != lost {
		t.Fatalf("lost %.1f s, then %+v", lost, status)
	}
	if got := len(sound(t, path))/4 + int(lost*SampleRate+.5); got != blocks*BlockSize {
		t.Fatalf("%d frames are neither there nor lost", blocks*BlockSize-got)
	}
}

// Nobody finishes the file when the program dies.
func TestSetCanBePlayedAfterACrash(t *testing.T) {
	path := filepath.Join(t.TempDir(), "set.wav")
	player := setPlayer(t)
	set := &SetRecorder{path: path, open: openSetFile, limit: setFileLimit, header: 0} // each time it writes
	if err := set.start(player); err != nil {
		t.Fatal(err)
	}
	defer set.Finish()
	player.SetPlaying(true)
	want := play(player, 1)
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if size := int(binary.LittleEndian.Uint32(data[40:])); size == len(want) && bytes.Equal(data[44:], want) {
			return
		}
		if time.Now().After(end) {
			t.Fatal("the header was not kept up to date")
		}
	}
}

func TestRecordingASetDoesNotAllocateOrChangeTheSound(t *testing.T) {
	plain, player := setPlayer(t), setPlayer(t)
	plain.Publish(player.prepared.project) // generated at random
	set, _ := badSet(t, player, nil, -1)
	plain.SetPlaying(true)
	player.SetPlaying(true)
	if !bytes.Equal(play(plain, 2), play(player, 2)) {
		t.Fatal("recording changed the sound")
	}
	set.Finish()
	// Without its goroutine, whose allocations would count too.
	ring := &setRing{data: make([]int16, setRingFrames*2)}
	player.set.Store(ring)
	block := make([]float32, BlockSize*2)
	if n := testing.AllocsPerRun(200, func() { player.Render(block) }); n != 0 {
		t.Fatalf("%v allocations", n)
	}
}

func TestSetNotesWhilePlaying(t *testing.T) { // for -race
	player := setPlayer(t)
	set, err := player.RecordSet(filepath.Join(t.TempDir(), "set.wav"))
	if err != nil {
		t.Fatal(err)
	}
	player.SetPlaying(true)
	var wait sync.WaitGroup
	wait.Add(1)
	go func() { defer wait.Done(); play(player, 2) }()
	for range 50 {
		set.Note("x", .1, true)
		_ = set.Status()
		time.Sleep(time.Millisecond)
	}
	wait.Wait()
	set.Finish()
}

func TestSetTime(t *testing.T) {
	for s, want := range map[float64]string{0: "0:00", 61.9: "1:01", 3599: "59:59", 3723: "1:02:03"} {
		if got := SetTime(s); got != want {
			t.Errorf("%v is %s", s, got)
		}
	}
}
