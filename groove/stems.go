package groove

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// FileSlug lowercases s and joins its letters and digits with dashes.
func FileSlug(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
		} else {
			dash = true
		}
	}
	if b.Len() == 0 {
		return "groove"
	}
	return b.String()
}

// Float stems keep the headroom of the pre-master mix, including peaks above unity.
type stemBlock [BlockSize * 2]float32

func stemHeader(frames int64) []byte {
	var h [58]byte
	put := binary.LittleEndian.PutUint32
	copy(h[:], "RIFF")
	put(h[4:], uint32(50+frames*8))
	copy(h[8:], "WAVEfmt ")
	put(h[16:], 18)
	h[20], h[22] = 3, 2 // IEEE float, stereo
	put(h[24:], SampleRate)
	put(h[28:], SampleRate*8)
	h[32], h[34] = 8, 32
	copy(h[38:], "fact")
	put(h[42:], 4)
	put(h[46:], uint32(frames))
	copy(h[50:], "data")
	put(h[54:], uint32(frames*8))
	return h[:]
}

// ExportStems reserves a new directory. Never replace an existing set or
// delete anything other than files created by this attempt.
func ExportStems(ctx context.Context, dir string, project Project, song bool, tailSeconds float64, mode TailMode, progress func(float64)) (err error) {
	if err = ctx.Err(); err != nil {
		return err
	}
	size, err := exportLength(project, song, tailSeconds, mode)
	if err != nil {
		return err
	}
	frames := size.frames + size.tail
	if frames*8 > math.MaxUint32-50 {
		return fmt.Errorf("each stem must fit in a 4 GiB WAV")
	}
	if len(project.Tracks) == 0 {
		return fmt.Errorf("add tracks before exporting stems")
	}
	if err = os.Mkdir(dir, 0755); err != nil {
		if os.IsExist(err) {
			return fmt.Errorf("choose a new folder for stems, %q already exists", dir)
		}
		return err
	}
	files := make([]*os.File, 0, len(project.Tracks))
	defer func() {
		for _, f := range files {
			if err == nil {
				err = f.Sync()
			}
			if e := f.Close(); err == nil {
				err = e
			}
		}
		if err == nil {
			err = ctx.Err()
		}
		if err != nil {
			for _, f := range files {
				os.Remove(f.Name())
			}
			os.Remove(dir)
		}
	}()
	header := stemHeader(frames)
	for i, t := range project.Tracks {
		name := fmt.Sprintf("%02d-%.48s.wav", i+1, FileSlug(t.Name))
		f, e := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if e != nil {
			return e
		}
		files = append(files, f)
		if e = writeWAVBytes(f, header); e != nil {
			return e
		}
	}
	player := newOfflinePlayer()
	player.Publish(project)
	player.SetSongMode(song)
	player.SetPlaying(true)
	stems := make([]stemBlock, len(files))
	skip := size.warm
	var encoded [BlockSize * 8]byte
	return player.renderBlocks(ctx, size, stems, func(out []float32) error {
		drop := min(skip, int64(len(out)/2))
		skip -= drop
		if int(drop)*2 == len(out) {
			return nil
		}
		for i, f := range files {
			samples := stems[i][drop*2 : len(out)]
			for j, v := range samples {
				binary.LittleEndian.PutUint32(encoded[j*4:], math.Float32bits(v))
			}
			if e := writeWAVBytes(f, encoded[:len(samples)*4]); e != nil {
				return e
			}
		}
		return nil
	}, progress)
}
