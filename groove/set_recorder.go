package groove

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Recording a set (alpha.80): everything that is heard, live effects, fades
// and mixes included, goes to a 16-bit WAV for as long as you like. Render
// copies it into a ring and never waits. A goroutine writes the ring to disk.

const (
	setRingFrames  = 1 << 20         // 24 s, as a sleeping disk takes a while to wake
	setTail        = SampleRate / 4  // frames recorded after a stop
	setChunk       = 1 << 14         // frames written at a time
	setHeaderEvery = 5 * time.Second // how much of a recording a crash can lose
	setFileLimit   = 4_000_000_000   // bytes of sound in one file; a WAV ends at 4 GiB
)

// setRing has one writer, Render, and one reader, the goroutine.
type setRing struct {
	data        []int16
	write, read atomic.Uint64 // frames since the start
	lost        atomic.Uint64 // frames there was no room for
	tail        int           // audio thread only
}

// record takes a block as the sound card gets it. It leaves out the silence
// while playback is stopped.
func (r *setRing) record(out []float32, playing bool) {
	frames := len(out) / 2
	if playing {
		r.tail = setTail
	} else if r.tail <= 0 {
		return
	} else {
		r.tail -= frames
	}
	write := r.write.Load()
	if write-r.read.Load()+uint64(frames) > setRingFrames {
		r.lost.Add(uint64(frames))
		return
	}
	at := int(write%setRingFrames) * 2
	for _, v := range out {
		r.data[at] = int16(v * 32767) // as Read does
		if at++; at == len(r.data) {
			at = 0
		}
	}
	r.write.Store(write + uint64(frames))
}

// setFile is what a recorder needs of a file, so that tests can have bad ones.
type setFile interface {
	io.WriteCloser
	io.WriterAt
	Truncate(size int64) error
}

func openSetFile(path string, replace bool) (setFile, error) {
	flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if replace {
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	f, err := os.OpenFile(path, flags, 0o644)
	if err != nil {
		return nil, err
	}
	return f, nil
}

// SetStatus is how a recording is getting on.
type SetStatus struct {
	Seconds float64 // recorded so far
	Bytes   int64   // written so far
	Lost    float64 // seconds the disk was too slow for
	Files   []string
	Err     error // why it ended by itself, or nil
}

type setNote struct {
	frame  uint64
	text   string
	detail bool
}

// SetRecorder writes a set to a WAV, with a track list beside it.
type SetRecorder struct {
	ring   *setRing
	player *Player
	path   string
	open   func(path string, replace bool) (setFile, error)
	limit  int64
	header time.Duration
	stop   func()
	halt   chan struct{}
	done   chan struct{}

	mu     sync.Mutex // guards these; the audio thread never takes it
	notes  []setNote
	status SetStatus

	// The goroutine's own.
	file   setFile
	list   *os.File
	bytes  int64  // of sound in this file
	frames uint64 // written in all
	first  uint64 // frame this file began with
	buffer []byte
}

// RecordSet starts recording what the player plays to a WAV file, which it
// replaces if there is one. Nothing is recorded while playback is stopped.
func (p *Player) RecordSet(path string) (*SetRecorder, error) {
	r := &SetRecorder{path: path, open: openSetFile, limit: setFileLimit, header: setHeaderEvery}
	return r, r.start(p)
}

func (r *SetRecorder) start(p *Player) error {
	file, err := r.open(r.path, true)
	if err != nil {
		return err
	}
	r.file, r.player = file, p
	if err := r.begin(); err != nil {
		file.Close()
		return err
	}
	r.status.Files = []string{r.path}
	// The set is worth having without its track list.
	if r.list, err = r.openList(); err == nil {
		fmt.Fprintf(r.list, "Gruvbox set · %s · %s\nTimes are into the recording.\n\n", filepath.Base(r.path), time.Now().Format("2 January 2006, 15:04"))
	}
	r.ring = &setRing{data: make([]int16, setRingFrames*2)}
	r.buffer = make([]byte, setChunk*4)
	r.halt, r.done = make(chan struct{}), make(chan struct{})
	r.stop = sync.OnceFunc(func() { close(r.halt) })
	p.set.Store(r.ring)
	go r.work()
	return nil
}

// openList makes the track list. It never replaces one, as nobody is asked.
func (r *SetRecorder) openList() (*os.File, error) {
	path := r.stem() + " - track list.txt"
	for n := 2; ; n++ {
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if !os.IsExist(err) {
			return f, err
		}
		path = fmt.Sprintf("%s - track list (%d).txt", r.stem(), n)
	}
}

func (r *SetRecorder) stem() string { return strings.TrimSuffix(r.path, filepath.Ext(r.path)) }

func (r *SetRecorder) begin() error {
	var header [44]byte
	copy(header[:], "RIFF")
	binary.LittleEndian.PutUint32(header[4:], 36)
	copy(header[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(header[16:], 16)
	binary.LittleEndian.PutUint16(header[20:], 1)
	binary.LittleEndian.PutUint16(header[22:], 2)
	binary.LittleEndian.PutUint32(header[24:], SampleRate)
	binary.LittleEndian.PutUint32(header[28:], SampleRate*4)
	binary.LittleEndian.PutUint16(header[32:], 4)
	binary.LittleEndian.PutUint16(header[34:], 16)
	copy(header[36:], "data")
	r.bytes = 0
	return writeWAVBytes(r.file, header[:])
}

// sizes puts the length so far in the header, so that the file can be played
// even if nobody gets to finish it.
func (r *SetRecorder) sizes() error {
	var size [4]byte
	binary.LittleEndian.PutUint32(size[:], uint32(36+r.bytes))
	if _, err := r.file.WriteAt(size[:], 4); err != nil {
		return err
	}
	binary.LittleEndian.PutUint32(size[:], uint32(r.bytes))
	_, err := r.file.WriteAt(size[:], 40)
	return err
}

func (r *SetRecorder) closeFile() error {
	err := r.sizes()
	if e := r.file.Close(); err == nil {
		err = e
	}
	return err
}

func (r *SetRecorder) work() {
	defer close(r.done)
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	refreshed := time.Now()
	var err error
	for halted := false; !halted && err == nil; {
		select {
		case <-r.halt:
			r.player.set.CompareAndSwap(r.ring, nil)
			halted = true
		case <-tick.C:
		}
		if err = r.drain(); err == nil && time.Since(refreshed) >= r.header {
			err, refreshed = r.sizes(), time.Now()
		}
	}
	r.player.set.CompareAndSwap(r.ring, nil)
	if e := r.closeFile(); err == nil {
		err = e
	}
	if r.list != nil {
		r.list.Close()
	}
	if r.frames == 0 && err == nil { // it never played
		os.Remove(r.path)
		if r.list != nil {
			os.Remove(r.list.Name())
		}
	}
	r.mu.Lock()
	r.status.Err = err
	r.mu.Unlock()
}

// drain writes what the ring holds.
func (r *SetRecorder) drain() error {
	for {
		read := r.ring.read.Load()
		count := min(r.ring.write.Load()-read, setChunk, uint64(r.limit-r.bytes)/4)
		if count == 0 && r.ring.write.Load() > read {
			if err := r.nextFile(); err != nil {
				return err
			}
			continue
		}
		if count == 0 {
			r.writeNotes()
			return nil
		}
		for i := range int(count) * 2 {
			v := r.ring.data[(int(read%setRingFrames)*2+i)%len(r.ring.data)]
			binary.LittleEndian.PutUint16(r.buffer[i*2:], uint16(v))
		}
		n, err := r.file.Write(r.buffer[:count*4])
		if err == nil && n < int(count)*4 {
			err = io.ErrShortWrite
		}
		n -= n % 4
		r.ring.read.Store(read + count)
		r.bytes += int64(n)
		r.frames += uint64(n / 4)
		r.mu.Lock()
		r.status.Bytes += int64(n)
		r.mu.Unlock()
		if err != nil { // most likely a full disk: keep what fits
			_ = r.file.Truncate(44 + r.bytes)
			r.writeNotes()
			return err
		}
	}
}

// nextFile goes on in "name (2).wav" and so on when a file is full.
func (r *SetRecorder) nextFile() error {
	if err := r.closeFile(); err != nil {
		return err
	}
	r.writeNotes()
	for n := len(r.status.Files) + 1; ; n++ {
		path := fmt.Sprintf("%s (%d)%s", r.stem(), n, filepath.Ext(r.path))
		file, err := r.open(path, false)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		r.file, r.first = file, r.frames
		r.mu.Lock()
		r.status.Files = append(slices.Clone(r.status.Files), path)
		r.mu.Unlock()
		if r.list != nil {
			fmt.Fprintf(r.list, "\n%s\n\n", filepath.Base(path))
		}
		return r.begin()
	}
}

// Note adds a line to the track list, for something that happens so many
// seconds from what Render is playing now. A detail is set apart from the
// names of grooves. It is left out if the recording ends before then.
func (r *SetRecorder) Note(text string, after float64, detail bool) {
	frame := max(0, float64(r.ring.write.Load())+after*SampleRate)
	r.mu.Lock()
	r.notes = append(r.notes, setNote{uint64(frame), text, detail})
	r.mu.Unlock()
}

func (r *SetRecorder) writeNotes() {
	r.mu.Lock()
	due := []setNote{}
	r.notes = slices.DeleteFunc(r.notes, func(n setNote) bool {
		if n.frame <= r.frames {
			due = append(due, n)
			return true
		}
		return false
	})
	r.mu.Unlock()
	if r.list == nil {
		return
	}
	slices.SortStableFunc(due, func(a, b setNote) int { return int(int64(a.frame) - int64(b.frame)) })
	for _, n := range due {
		indent := ""
		if n.detail {
			indent = "    "
		}
		fmt.Fprintf(r.list, "%8s  %s%s\n", SetTime(float64(n.frame-min(n.frame, r.first))/SampleRate), indent, n.text)
	}
}

// SetTime writes seconds as 1:02:03 or 2:03.
func SetTime(seconds float64) string {
	s := int(seconds)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

func (r *SetRecorder) Status() SetStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.status
	s.Seconds = float64(r.ring.write.Load()) / SampleRate
	s.Lost = float64(r.ring.lost.Load()) / SampleRate
	return s
}

// Ended is closed when the recording is over and its files are complete.
func (r *SetRecorder) Ended() <-chan struct{} { return r.done }

// Finish ends the recording and waits for the disk.
func (r *SetRecorder) Finish() SetStatus {
	r.stop()
	<-r.done
	return r.Status()
}
