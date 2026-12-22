package groove

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"unicode"
)

// Vocals. Words wear out much sooner than a drum or chord loop, so a sampler
// track tagged as a vocal takes rests in Pattern mode: it sings a phrase, sits
// out for longer, and comes back a little different. Its steps are never
// changed. A Song is an arrangement already, so nothing rests there; exports
// and resampling take the plain loop. Tracks without the tag have no
// vocalRest and play exactly as they always did.

// IsVocal reports whether a track is tagged as a vocal.
func IsVocal(t Track) bool { return t.Kind == Sampler && t.Parameters["vocal"] >= .5 }

// SetVocal tags a sampler track, or removes the tag. The tag belongs to the
// sample, so sounds stored in pattern slots with the same audio follow.
func SetVocal(t *Track, on bool) {
	if t.Kind != Sampler {
		return
	}
	value := 0.
	if on {
		value = 1
	}
	t.Parameters["vocal"] = value
	for i := range t.Patterns {
		if s := t.Patterns[i].State; s != nil && s.Parameters != nil && equalAudio(s.Sample, t.Sample) {
			s.Parameters["vocal"] = value
		}
	}
}

func equalAudio(a, b *Sample) bool {
	return sameAudio(a, b) || a != nil && b != nil && a.rate == b.rate && a.channels == b.channels && slices.Equal(a.data, b.data)
}

// vocalPhrase is how many bars a turn lasts, rounded up to whole loops.
const vocalPhrase = 4.

type vocalTurn uint8

const (
	vocalRests vocalTurn = iota
	vocalEchoes
	vocalHalf
	vocalChops
)

// vocalTurns is what a vocal does, phrase by phrase, before it starts again:
// 64 bars of the usual one, two or four-bar loops. Singing turns are never
// neighbours, and long and short rests take turns.
var vocalTurns = [...]vocalTurn{
	vocalEchoes, vocalRests, vocalRests, vocalRests,
	vocalHalf, vocalRests, vocalChops, vocalRests,
	vocalRests, vocalRests, vocalEchoes, vocalRests,
	vocalHalf, vocalRests, vocalRests, vocalRests,
}

// vocalRest is a tagged track's place in vocalTurns. It belongs to the audio
// thread, except the two atomics, and outlives edits like a voice does.
type vocalRest struct {
	turn   int
	played float64 // bars of this turn gone by
	last   bool    // this loop is the turn's last
	sang   bool    // the pattern could be heard on the latest step
	quiet  bool    // and could not on the bar's second beat
	echo   vocalEcho
	again  atomic.Bool   // the UI asks for the vocal
	status atomic.Uint32 // see VocalStatus; 0 while there are no rests to take
}

func newVocalRest() *vocalRest {
	// Three sixteenths at the slowest tempo.
	return &vocalRest{sang: true, echo: vocalEcho{line: make([]stereo, int(SampleRate*240/40*3/16)+2)}}
}

// begin is for the start of playback, when nothing may still be echoing.
func (r *vocalRest) begin() {
	r.wait()
	clear(r.echo.line)
	r.echo.left, r.echo.send, r.echo.tone = 0, 0, stereo{}
}

// wait keeps the vocal at the start of its first turn, ready to be heard.
func (r *vocalRest) wait() {
	r.turn, r.played, r.last, r.sang, r.quiet, r.echo.open = 0, 0, false, true, false, false
	r.status.Store(0)
}

// step moves a tagged vocal on by one step of its pattern and reports whether
// the step may play. A vocal that is muted, or silent in this pattern, waits:
// bringing it in always starts with a whole phrase. One that is soloed sings
// all the time.
func (r *vocalRest) step(p *Player, t *playTrack, pattern *Pattern, index int) bool {
	v := t.voice
	if p.plainVocals || p.playingSong || t.track.Mute || t.track.Solo || t.soloMuted || !hasNotes(*pattern) {
		r.wait()
		v.chop(false)
		return true
	}
	steps, resolution := len(pattern.Steps), pattern.Resolution
	loop := float64(steps) / float64(resolution)
	phrase := math.Ceil(vocalPhrase/loop-1e-9) * loop
	if index == 0 {
		if r.again.Swap(false) {
			r.turn, r.played = 0, 0
		} else if r.played >= phrase-1e-9 {
			r.turn, r.played = (r.turn+1)%len(vocalTurns), 0
		}
		r.last = r.played+loop >= phrase-1e-9
	}
	turn := vocalTurns[r.turn]
	end := steps // where this loop falls silent
	switch turn {
	case vocalRests:
		end = 0
	case vocalHalf:
		end = (steps + 1) / 2
	}
	sing := index < end
	// The echo catches the end of what is sung: a bar, or half if it is short.
	// Words often stop before the loop does.
	window := min(resolution, max(1, end/2))
	if r.echo.left == 0 {
		r.echo.size = min(len(r.echo.line)-1, int(SampleRate*240/p.active.project.BPM*3/16))
	}
	r.echo.open = sing && r.last && turn != vocalChops && index >= end-window
	beat := max(1, resolution/4)
	busy := v.live.busy()
	v.chop(turn == vocalChops && r.last && steps >= 2*beat && index >= steps-beat && !busy)
	if r.sang && !sing && !busy && v.samplePlaying {
		v.smooth = true
		v.stop()
	}
	r.sang = sing
	// Not on the downbeat, which may fall a frame either side of the bar.
	if p.barPhase > 1-1e-6 && p.barPhase < 2-1e-6 {
		r.quiet = !sing
	}

	left := phrase - r.played
	for n := 1; n < len(vocalTurns) && (vocalTurns[(r.turn+n)%len(vocalTurns)] == vocalRests) == (turn == vocalRests); n++ {
		left += phrase
	}
	status := 1 | uint32(math.Ceil(left-1e-9))<<2
	if turn == vocalRests {
		status |= 2
	}
	r.status.Store(status)
	r.played += 1 / float64(resolution)
	return sing
}

// VocalStatus tells whether a tagged vocal is singing or resting, and for how
// many more bars. ok is false when it is not taking rests now: stopped, in
// Song mode, muted, soloed or silent in this pattern.
func (p *Player) VocalStatus(id string) (resting bool, bars int, ok bool) {
	r := p.vocals[id]
	if r == nil || !p.Playing() {
		return false, 0, false
	}
	status := r.status.Load()
	return status&2 != 0, int(status >> 2), status != 0
}

// BringInVocal ends a vocal's rest when its loop next starts.
func (p *Player) BringInVocal(id string) {
	if r := p.vocals[id]; r != nil {
		r.again.Store(true)
	}
}

// restingVocals has a bit for each of the first 64 tracks whose vocal sat out
// the bar now ending, for a Jam capture. Audio thread only.
func (p *Player) restingVocals() (mask uint64) {
	for i := range p.active.tracks {
		if r := p.active.tracks[i].vocal; r != nil && r.quiet && i < 64 {
			mask |= 1 << i
		}
	}
	return mask
}

// vocalEcho is a delay throw: an echo that only the last words are sent into,
// so they trail off into the rest.
type vocalEcho struct {
	line []stereo
	size int // delay in frames
	at   int
	left int  // frames until the echo has died away; 0 is off
	open bool // words are being sent
	send float32
	tone stereo // the repeats lose their top end
}

const (
	echoRepeats  = 12 // at half the level each time: 72 dB down
	echoFeedback = .5
	echoLevel    = .4
)

func (e *vocalEcho) process(left, right float32) (float32, float32) {
	target := float32(0)
	if e.open {
		e.left, target = echoRepeats*e.size, 1
	} else if e.left == 0 {
		return left, right
	} else {
		e.left--
	}
	e.send += (target - e.send) * .005 // about 5 ms, so it opens without a click
	from := e.at - e.size
	if from < 0 {
		from += len(e.line)
	}
	wet, in := e.line[from], stereo{left, right}
	for ch := range in {
		e.tone[ch] += (wet[ch] - e.tone[ch]) * .4
		e.line[e.at][ch] = in[ch]*e.send + e.tone[ch]*echoFeedback
		in[ch] += e.tone[ch] * echoLevel
	}
	if e.at++; e.at == len(e.line) {
		e.at = 0
	}
	if e.left == 0 {
		e.send, e.tone = 0, stereo{}
	}
	return in[0], in[1]
}

// VocalByName reports whether a file's name says it is a vocal: vox_hook.wav,
// "Lead Vocal 3" or LeadVox, but not voxel.wav.
func VocalByName(name string) bool {
	var words []string
	var word []rune
	flush := func() {
		if len(word) > 0 {
			words = append(words, strings.ToLower(string(word)))
			word = word[:0]
		}
	}
	for _, r := range name {
		if !unicode.IsLetter(r) {
			flush()
			continue
		}
		if n := len(word); n > 0 && unicode.IsUpper(r) && unicode.IsLower(word[n-1]) {
			flush()
		}
		word = append(word, r)
	}
	flush()
	for i, w := range words {
		switch w {
		case "vox", "voxes", "vocal", "vocals", "vocalist", "voc", "vocs", "voice", "voices", "acapella", "acapellas", "acappella", "accapella", "acapela":
			return true
		case "capella", "cappella":
			if i > 0 && words[i-1] == "a" {
				return true
			}
		}
	}
	return false
}

// Fingerprint identifies a sample by its audio, whatever its file is called.
// Slices do not count.
func (s *Sample) Fingerprint() string {
	h := sha256.New()
	var block [4096]byte
	n := binary.PutUvarint(block[:], uint64(s.rate))
	n += binary.PutUvarint(block[n:], uint64(s.channels))
	h.Write(block[:n])
	for part := range slices.Chunk(s.data, len(block)/4) {
		for i, v := range part {
			binary.LittleEndian.PutUint32(block[i*4:], math.Float32bits(v))
		}
		h.Write(block[:len(part)*4])
	}
	return hex.EncodeToString(h.Sum(nil)[:16])
}

// LoadVocalTags reads which samples were tagged as vocals (true) or said not
// to be (false), by Fingerprint. A missing file is no tags.
func LoadVocalTags(path string) (map[string]bool, error) {
	tags := map[string]bool{}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return tags, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &tags); err != nil {
		return nil, fmt.Errorf("vocal tags: %w", err)
	}
	if tags == nil {
		tags = map[string]bool{}
	}
	return tags, nil
}

// SaveVocalTags writes the tags atomically.
func SaveVocalTags(path string, tags map[string]bool) error {
	data, err := json.MarshalIndent(tags, "", "  ")
	if err != nil {
		return err
	}
	return writeWhole(path, data)
}
