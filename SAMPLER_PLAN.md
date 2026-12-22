# Sampler plan

Why the sampler works the way it does. `docs/DEVELOPMENT.md` says where the
code is; `README.md` says how to use it.

## Decisions (alpha.70)

- **Edits are destructive on a copy.** Each makes a new WAV inside the
  project, at the original bit depth. The alternative, a list of edits
  replayed on load, would need every edit to stay reproducible for ever.
  Undo holds the old samples, bounded to 512 MiB of distinct audio.
- **Slices are notes.** Slice 1 is C2 and they count up, so the piano roll,
  generators, copy and paste, probability and locks all work on slices
  without knowing about them. Notes wrap round when there are fewer slices.
- **Markers belong to the sample**, not the track, so they travel with sound
  presets and stored patterns. The region's start is always a slice, which is
  why a sample with no markers inside the region has one.
- **Sync is one region length in beats**, not a detected tempo. Loops are
  nearly always 1, 2, 4 or 8 bars, so the nearest power of two is a better
  guess than beat tracking and easy to correct.
- **WSOLA for stretch.** It is cheap, needs no lookahead and keeps drum
  attacks. It is less smooth than a phase vocoder on sustained chords.
- **A pad takes over its track.** The voice is monophonic, so pads and the
  pattern would otherwise cut each other off at random.
- **Grabs do not play by themselves.** The groove is still running, so a loop
  of it would double everything. They arrive sliced on the pads. Resampling a
  track does play, because the original is muted.
- **Save WAV writes the clip, not the performance.** `SampleClip` uses the
  voice's own level and fades, so the file matches what plays at the original
  pitch. Everything beyond that is what Resample is for. A clip that would
  pass full scale is turned down, because WAV loading clamps.
- **Lower latency is a choice.** The 100 ms buffer protects against drop-outs
  on slow machines, so it stays the default. Never call oto's `SetBufferSize`
  while playing: v3.3.2 panics in its reader. `Player.Read` returns nothing
  once enough is queued instead. `scripts/sampler-smoke.sh` covers this.

## Vocals take rests (alpha.74; the user's idea)

A vocal loop gets tiresome when it plays every time round, while a drum or
chord loop can run for ever.

- One tag, no settings. Untagged samples are bit-identical to before.
- A rule on the track, never edits to its steps, so unticking undoes it.
- Turns last 4 bars, rounded up to whole loops. The cycle is 64 bars: phrases
  at bars 1, 17, 25, 41 and 49, with short and long rests between them.
- Pattern mode only. A song is an arrangement already, so Jam capture writes
  rests as section mutes. Halved phrases of loops of two bars or more are kept
  that way; chops, echoes and halved one-bar loops are not.
- Tagged by file name when loaded, as the user asked, but never by listening:
  that would be wrong too often. The user's own answer always wins and is kept
  by the audio, not the name.
- Existing projects are not tagged when opened, so they sound the same.

## Ideas not built

- Polyphonic playback, so pads can ring over each other.
- Choke groups between sampler tracks.
- MIDI input for the pads, with velocity.
- Remembering the latency choice between runs.
- A setting for how long vocals rest, if one length does not suit everything.

## Session log

- **alpha.70:** sample editor, slices, tempo sync, filter and envelope, pads,
  gestures, recording, Grab, Resample and the Sampler tab.
- **alpha.71:** Save WAV on the Sampler tab. The user trimmed a take and found
  no way to keep it as a file.
- **alpha.74:** the Vocal tag. Not yet judged by ear: phrase and rest lengths,
  and the echo's level (`echoLevel`), are the things to tune.
