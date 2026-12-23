package desktop

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	"github.com/subbaan/gruvbox/config"
	"github.com/subbaan/gruvbox/groove"
)

// recordTo presses the button and picks a file in a folder of its own.
func recordTo(t *testing.T, u *UI, name string) string {
	t.Helper()
	test.Tap(u.set.button)
	path := filepath.Join(t.TempDir(), name)
	typeName(openDialog(t, u, "Record set"), path)
	if u.set.rec == nil {
		t.Fatal("it did not start")
	}
	return path + ".wav"
}

func trackList(t *testing.T, wav string) string {
	t.Helper()
	data, err := os.ReadFile(strings.TrimSuffix(wav, ".wav") + " - track list.txt")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestRecordSetButton(t *testing.T) {
	u := mixUI(t, 1)
	was := config.SetsDir
	defer func() { config.SetsDir = was }()
	config.SetsDir = filepath.Join(t.TempDir(), "gruvbox", "sets") // not made yet
	test.Tap(u.set.button)
	d := openDialog(t, u, "Record set")
	if d.b.dir != config.SetsDir || !regexp.MustCompile(`^set \d{4}-\d\d-\d\d \d{4}\.wav$`).MatchString(d.name.Text) {
		t.Fatalf("suggests %s in %s", d.name.Text, d.b.dir)
	}
	u.modals["Record set"].finish(false)
	if u.set.rec != nil {
		t.Fatal("cancelling started it")
	}
	path := recordTo(t, u, "friday")
	u.setTick()
	if u.set.button.Text != "■ Waits for Play" || u.set.button.Importance != widget.DangerImportance {
		t.Fatalf("the button says %q", u.set.button.Text)
	}
	u.togglePlay()
	playBars(u, 4, u.setTick)
	u.updatePlaybackLabel()
	if !strings.HasPrefix(u.set.button.Text, "■ 0:03 · ") || !strings.HasSuffix(u.playbackLabel.Text, " · ● REC 0:03") {
		t.Fatalf("%q and %q", u.set.button.Text, u.playbackLabel.Text)
	}
	test.Tap(u.set.button)
	u.updatePlaybackLabel()
	if u.set.rec != nil || u.set.button.Text != setIdle || strings.Contains(u.playbackLabel.Text, "REC") {
		t.Fatal("still recording")
	}
	if want := "Recorded 0:03 to " + path; u.status.Text != want {
		t.Fatalf("%q, not %q", u.status.Text, want)
	}
	if data, err := os.ReadFile(path); err != nil || len(data) < 3*4*groove.SampleRate {
		t.Fatal(len(data), err)
	}
	if u.session.Dirty() {
		t.Fatal("recording edited the project")
	}
}

func TestTrackListOfASet(t *testing.T) {
	u := mixUI(t, 1)
	saveGroove(t, u, config.ProjectsDir, "mine", 284, 2)
	u.mix.from = mixSaved
	name := u.setName()
	path := recordTo(t, u, "set")
	u.setJam(true)
	u.togglePlay()
	playBars(u, 1, u.setTick)
	test.Tap(u.mix.nowButton)
	playBars(u, 27, u.setTick)
	if u.mix.run != nil {
		t.Fatal("still mixing")
	}
	u.jamMove(oneMove, uint64(u.player.BarClock())+1)
	playBars(u, 2, u.setTick)
	u.cueConductor(groove.Rise)
	playBars(u, 12, u.setTick)
	u.closeSet() // as when the window closes
	list := trackList(t, path)
	t.Log(list)
	at := -1
	for _, want := range []string{"0:00  " + name + "\n", "  Mix → mine\n", "      The bass, kick and key change\n", "      Jam · ", "      Conductor · Rise\n"} {
		next := strings.Index(list, want)
		if next <= at {
			t.Fatalf("%q is missing or in the wrong place:\n%s", want, list)
		}
		at = next
	}
	if n := strings.Count(list, "mine"); n != 1 {
		t.Fatalf("mine is there %d times:\n%s", n, list)
	}
	// The change of bass comes 8 bars into the mix: 7.1 s at 270 BPM.
	when := func(line string) time.Duration {
		m := regexp.MustCompile(`(\d+):(\d+) +` + line).FindStringSubmatch(list)
		d, err := time.ParseDuration(m[1] + "m" + m[2] + "s")
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	if gap := when("The bass") - when("Mix"); gap != 7*time.Second && gap != 8*time.Second {
		t.Fatalf("%v from the mix to its change of bass:\n%s", gap, list)
	}
}

func TestTrackListWhenAMixIsUndoneOrSaved(t *testing.T) {
	u := mixUI(t, 1)
	saveGroove(t, u, config.ProjectsDir, "mine", 284, 2)
	u.mix.from = mixSaved
	name := u.setName()
	u.setJam(true)
	u.togglePlay()
	playBars(u, 1, nil)
	test.Tap(u.mix.nowButton)
	playBars(u, 6, nil)
	if u.mix.run == nil {
		t.Fatal("no mix")
	}
	path := recordTo(t, u, "set") // in the middle of it
	playBars(u, 1, u.setTick)
	u.undo()
	playBars(u, 1, u.setTick)
	u.path = filepath.Join(config.ProjectsDir, "renamed.gruvbox3")
	u.setSaved()
	playBars(u, 1, u.setTick)
	u.closeSet()
	list := trackList(t, path)
	mix, back := strings.Index(list, "0:00  Mix → mine\n"), strings.Index(list, "  "+name+"\n")
	if mix < 0 || back < mix || strings.Contains(list, "renamed") {
		t.Fatalf("track list:\n%s", list)
	}
}

// A recording that ends by itself says so, and the button is ready again.
func TestSetThatEndsByItself(t *testing.T) {
	u := mixUI(t, 1)
	path := recordTo(t, u, "set")
	u.togglePlay()
	playBars(u, 1, u.setTick)
	u.set.rec.Finish()
	u.setTick()
	if u.set.rec != nil || u.set.button.Text != setIdle || !strings.HasSuffix(u.status.Text, path) {
		t.Fatalf("%q, %q", u.set.button.Text, u.status.Text)
	}
	// A folder that is not there.
	u.startSet(filepath.Join(t.TempDir(), "no", "set.wav"))
	if u.set.rec != nil || u.set.busy {
		t.Fatal("recording into nothing")
	}
}

func TestRecordSetInTheMenu(t *testing.T) {
	u := mixUI(t, 1)
	item := u.setItem()
	item.Action()
	typeName(openDialog(t, u, "Record set"), filepath.Join(t.TempDir(), "set"))
	if item.Label != "Record set…" || u.set.rec == nil || u.setItem().Label != "Stop recording · 0:00" {
		t.Fatalf("%q, then %q", item.Label, u.setItem().Label)
	}
	u.setItem().Action()
	if u.set.rec != nil {
		t.Fatal("still recording")
	}
}

func TestWhatIsSaidAfterASet(t *testing.T) {
	u, _ := redesignUI(t)
	status := groove.SetStatus{Bytes: 90 * 4 * groove.SampleRate, Files: []string{"a.wav", "b.wav"}}
	u.setDone(status)
	if u.status.Text != "Recorded 1:30 to a.wav and 1 more" {
		t.Fatal(u.status.Text)
	}
	status.Lost = 2.04
	u.setDone(status)
	if !strings.Contains(u.toastLabel.Text, "too slow for 2.0 seconds") {
		t.Fatal(u.toastLabel.Text)
	}
	status.Err = syscall.ENOSPC
	u.setDone(status)
	if !strings.Contains(u.toastLabel.Text, "no space left on device. The first 1:30 are in a.wav") {
		t.Fatal(u.toastLabel.Text)
	}
	u.setDone(groove.SetStatus{Files: []string{"a.wav"}})
	if !strings.HasPrefix(u.status.Text, "Nothing was recorded") {
		t.Fatal(u.status.Text)
	}
}
