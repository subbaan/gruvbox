package groove

// Packed positions reserve six bits each for the 64 slots and 64 steps.
const positionBits = 12

// The renderer may run ahead to fill audio buffers. Keep a bounded atomic
// history of actual step boundaries so the UI can follow consumed audio without
// changing source-buffer sizes or reading mutable DSP state.
func (v *voice) recordPosition(frame uint64, index int) {
	v.recordPatternPosition(frame, index, 0)
}
func (v *voice) recordPatternPosition(frame uint64, index, pattern int) {
	seq := v.positionSequence.Load() + 1
	v.positionHistory[(seq-1)%positionHistorySize].Store((frame+1)<<positionBits | uint64(pattern)<<6 | uint64(index))
	v.positionSequence.Store(seq)
}

func (v *voice) positionAt(frame int64) int {
	if frame < 0 {
		return -1
	}
	seq := v.positionSequence.Load()
	for n := uint64(0); n < min(seq, positionHistorySize); n++ {
		packed := v.positionHistory[(seq-1-n)%positionHistorySize].Load()
		if packed != 0 && int64((packed>>positionBits)-1) <= frame {
			return int(packed & 63)
		}
	}
	return -1
}

func consumedFrame(readBytes uint64, queuedBytes int) int64 {
	return int64(readBytes/4) - int64(queuedBytes/4) - 1
}

func (p *Player) audibleFrame() int64 {
	// BufferedSize reports source audio not yet handed to the device. Sampling
	// it on the UI thread avoids any lock or device query in our audio callback.
	return consumedFrame(p.readBytes.Load(), p.device.BufferedSize())
}

// NearestStep is the pattern slot and step a live hit belongs to: the step now
// being heard, or the next one once more than half of it has gone by. ok is
// false while nothing has been heard yet.
func (p *Player) NearestStep(id string) (slot, step int, ok bool) {
	if p.prepared == nil || !p.Playing() {
		return 0, 0, false
	}
	var frame int64
	if p.device != nil {
		frame = p.audibleFrame()
	} else { // no audio thread: whoever renders also asks
		frame = int64(p.renderedFrames) - 1
	}
	project := &p.prepared.project
	t, v := project.Track(id), p.cache[id]
	if t == nil || v == nil || frame < 0 {
		return 0, 0, false
	}
	seq := v.positionSequence.Load()
	for n := uint64(0); n < min(seq, positionHistorySize); n++ {
		packed := v.positionHistory[(seq-1-n)%positionHistorySize].Load()
		began := int64(packed>>positionBits) - 1
		if packed == 0 || began > frame {
			continue
		}
		slot, step = int(packed>>6&63), int(packed&63)
		pattern := &t.Patterns[slot]
		if length := SampleRate * 240 / project.BPM / float64(pattern.Resolution); float64(frame-began) >= length/2 {
			step++
		}
		return slot, step % len(pattern.Steps), true
	}
	return 0, 0, false
}

func (v *voice) patternAt(frame int64) int {
	if frame < 0 {
		return -1
	}
	seq := v.positionSequence.Load()
	for n := uint64(0); n < min(seq, positionHistorySize); n++ {
		packed := v.positionHistory[(seq-1-n)%positionHistorySize].Load()
		if packed != 0 && int64((packed>>positionBits)-1) <= frame {
			return int((packed >> 6) & 63)
		}
	}
	return -1
}
