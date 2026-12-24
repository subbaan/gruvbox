# Developing Gruvbox

Gruvbox is a Go program with two front ends: the desktop app (Fyne, the one
users run) and the legacy terminal UI (`--tui`, Bubble Tea). They share the
synth, drum and effect code but have separate models, engines and file
formats.

## Building and running

```bash
go build -trimpath -o gruvbox      # the binary, in the project folder
./gruvbox --no-audio               # desktop app without an audio device
./gruvbox --version
```

You need Go 1.24 or newer, a C compiler, and the OpenGL, X11 and ALSA
development files (see the README). `-trimpath` keeps the build folder out
of the binary.

## Layout

The desktop app:

| Package | What it holds |
|---|---|
| `main.go`, `theme_commands.go` | Flags, theme commands, starting the desktop app or the TUI |
| `desktop/` | The Fyne UI: track grid, piano roll, inspector, drawers, song timeline, file dialog, export and recording windows |
| `groove/` | The project model (`model.go`), undoable sessions, the `.gruvbox3` format (`files.go`), generation (styles, Fit, Grow, Jam, history, phrases, the mono-synth idioms), factory sounds, effects settings, and the audio `Player` (`audio.go`, `master.go`) |
| `synth/` | Voices: TB-303 (`tb303.go`, `tb303_filter.go`), Dual synth (`dual.go`), SH-101 (`sh101.go`) |
| `synth/drums/` | Kick, snare, hats, clap, rimshot, tom, crash |
| `effects/` | Effect DSP: drives, filters, modulation pedals, delay, tape echo, reverb, compressor |
| `dsp/`, `util/` | LFOs, filters, fast math |
| `capture/` | Recording from an input or the system output (`parec`) |
| `theme/` | Base16 themes: Gruvbox's own two, the built-in collection, imported and downloaded files |
| `config/` | The version string and the data folders: `BaseDir` for projects and settings, `AudioDir` in the music folder for audio. `chooseFile` makes a missing audio folder when saving |

Only the legacy TUI uses `ui/`, `audio/` (its engine and 8-channel mixer),
`sequencer/`, `project/` (`.gruvbox` JSON) and `sampler/`.

## How the desktop app fits together

- **Edits.** Every change goes through a `groove.Session` command
  (`u.edit(label, fn)` in `desktop/`), which keeps undo and redo. Generation
  functions in `groove/` change a `Project` and are called inside such a
  command.
- **Playback.** After an edit the UI calls `Player.Publish(project)`. The
  audio thread picks up the immutable snapshot at the next block boundary;
  voice state belongs to the audio thread. `Player.Render` mixes every
  track's voice and effects, and the master bus adds make-up gain and a
  look-ahead limiter. Playback, track renders and WAV export share this path.
- **Instruments.** A track's `Kind` picks its voice and its controls
  (`groove.Parameters`), stepped switches (`ParameterChoices`) and LFO
  targets (`LFOTargets`). The Dual and the SH-101 share the `monoVoice`
  interface in `groove/audio.go`.
- **Generation.** `groove/style.go` defines the six styles: layout, part
  recipes per role, sounds, effects. `groove/fit.go` writes a part for a
  track's role (`FitPart`), `groove/generate.go` runs the generator
  buttons, `groove/phrase.go` is the phrase engine, and
  `groove/mono_parts.go` writes the Dual's Lead and Stabs and the SH-101's
  Arp and Sequence.

The plan files in the repository root hold the design history and the
reasons behind each area. Read the relevant one before changing that area:

- `UI_REDESIGN_PLAN.md`: the desktop UI, its conventions and headless
  screenshots.
- `SOUND_VARIETY_PLAN.md`: generation, sounds, the voices and effects. Its
  session log covers Fit groove, the SH-101 and the alpha.62 Dual and
  SH-101 work.
- `TRACK_BUILDER_PLAN.md`: Hold, Grow, Jam and groove history.
- `PATTERN_BANKS_PLAN.md`: the 64 pattern slots and the file format.
- `SAMPLER_PLAN.md`: sample editing, slicing, stretch, pads and Grab.
- `GRUVBOX3_PRODUCT_DESIGN.md`: the overall product design.

## Offline export

The desktop export panel snapshots the project before starting its worker.
Both mix and stem exports use `exportLength` and `renderBlocks` in
`groove/export.go`. Only the mastered mix compensates for limiter latency.
`groove/stems.go` reserves a new directory and writes one stereo IEEE
float WAV per track. Each offline block taps the same post-pan samples
summed by `renderTracks` and `renderTailTracks`. Preserve track order
across banks. Live playback passes nil for the stem buffers. No disk
operations belong in either render loop. Test alignment with
`TestStemsAlignedMix` and cancellation with `TestStemsCancel`.

## Live performance

- `desktop/conductor.go` queues an immutable run prepared by
  `groove/conductor.go`. Render takes it at the next downbeat and
  publishes one frame per bar. The last frame persists until replacement,
  Drop, Stop or Song playback. Automatic Jam yields while a move is active.
  Keep the cutoff and step transforms shared with Jam capture. Capture
  retains each frame alongside the bar source and applies it on recall
  before resolving every-N conditions. Held tracks bypass both transforms.
  Step locks still take priority. No session edit is needed to play a move.
- `desktop/jam.go` schedules manual and automatic moves on the UI ticker.
  `desktop/live.go` groups mute pads due together. `editAtBeat` and
  `Player.PublishAtBeat` use absolute quarter-note counts from Play.
  Keep long waits on the UI side. When an edit is prepared for a beat,
  subsequent snapshots inherit its deadline until Render takes it.
- `groove/loudness.go` measures how loud a part sounds (BS.1770 momentary
  loudness, LUFS) by rendering it alone offline, on the control thread.
  `matchLoudness` stores the difference in `Track.Trim`, in dB behind the
  fader. The trim belongs to the sound: copy it wherever a track's sound is
  copied, and clear it where a sound is replaced without matching. Jam
  measures on the UI ticker just before a downbeat, so keep it cheap: drum
  sounds are judged on one hit, synths on one bar.
  `Balance` seats the parts of a new groove within a few dB of `mixPlaces` and
  `rolePlaces`. The desktop calls it after generating; the generators stay
  pure and quick. A new kind or role needs a place there
  (`TestBalancePutsNewPartsInTheirPlace` fails without one).
- `groove/live_bus.go` is enabled before opening the desktop device.
  Render processes the stereo mix before limiting and meters it after.
  The UI sends atomic effect requests. Delay buffers and repeat slices
  are preallocated. Stopping invalidates buffer history. Keep the offline
  engine independent of held effects.
- The visual beat strip subtracts buffered frames at the current tempo.
  Scheduling uses the render clock. Buffered pattern positions reserve
  six bits each for the step and slot in `groove/position.go`.
- `groove/jam_capture.go` keeps a rolling window of 16 completed pattern
  bars. Publish prepares an immutable source. Render publishes pointers
  and the phase using atomics, with one spare cell. Readers retry if the
  count changes. Keep all slicing, comparison and slot allocation on the
  control thread. Identical patterns share slots. Mutes live in sections.
- `desktop/auto.go` runs the two Auto buttons from the UI ticker, before
  `jamTick`. `groove/drift.go` decides where the faders go (`Drift`) and which
  Conductor move comes next (`PickGesture`). Fader movement is an overlay, not
  an edit: `u.heard()` is the session's project with `MacroValues.Over` laid on
  it. Send session changes to the player with `u.publish`, never
  `player.Publish(u.session.Project)`, or the faders jump back until the next
  step. `heard` is also what to use for anything that keeps what is playing.
  `TestAutoFadersKeepTheMixSteady` holds the ranges to a 3 dB lift. The pace
  (1 to `AutoPaces`) multiplies speed and, less, travel; updates per bar grow
  with it, so a glide always has at least 64 steps.
- `groove/theme.go` holds what a jam returns to: every track's notes in one
  slot. `Session.Theme` is stored with each undo step, so never change a
  `Theme` in place. `Session.Do` takes edits into it (`follow`): up to
  `themeTouch` steps are merged one by one, anything bigger replaces the part.
  Make Jam's own changes with `Session.DoJam`, which leaves it alone. After
  writing a whole new groove or group of parts, call `u.renewTheme`.
  `JamTheme` decides when a return is due, and `Theme.Return` keeps each part
  within `jamSteadyDB` of what it replaces.
- `groove/mix.go` moves a jam to another groove. `PickMix` or `NewMixGroove`
  chooses it, `PlanMix` prepares it (slow, so off the UI thread) and `Mix.Step`
  makes the changes of the next bar that has any. New parts are new tracks with
  fresh IDs. An old track first loses its notes, so that its echoes ring out,
  and is removed a stage later unless another pattern or a song section needs
  it. Synths of both grooves may only overlap if their keys are `related`, and
  two basses or kicks never.
- `groove/mix_style.go` has the four ways to mix. All have the same stages in the
  same order; a `mixForm` gives their bars, the fills and the lanes, and
  `Mix.arrives` says which parts come when. Ask the mix (`Bars`, `Leaves`,
  `Lands`, `Fills`, `Touch`), never assume a blend's timing. In a breakdown the
  old groove leaves four bars before the new kick lands. `Mix.Touch` is played by
  the live bus like one of Auto's, and `UI.touchUp` is whichever is on. For a new
  style, add to `MixStyleNames`, `mixForms`, `mixWeights` and `mixThinBars` in the
  tests, which run for every style.
- `groove/tom.go` keeps the toms the app chooses under `tomCeiling`. Call
  `lowerTom` after giving a track a sound the user did not pick, and use `tomRun`
  for the pitches of a roll.
- `groove/deck.go` is a DJ's mixer for that: channels with a fader, a low cut
  and a high cut. `mixForms` holds their movement by bar and `Mix.begin` puts
  each track in a channel. `Player.SetRide` hands a `Ride` to the next Publish,
  and Render follows it by bar position. Give it up with `Ride.Release`, never
  by dropping it: a part would jump, or stay faded out. Tracks in no channel
  (and held ones) take the old path, bit for bit. Exports have no ride, and
  **Keep last** does not record the fades.
- `QueueMixFill` is the fill before a mix's drop. Unlike a cued fill it leaves
  every loop's place alone, and `loopsFromTop` lines them up at the drop.
- `desktop/mix.go` schedules it. `u.mix.run` is the mix under way: Jam and Auto
  Conductor wait for it. `u.tempo()` is the tempo playing: a mix keeps the one
  it began at, and `creepTick` then moves it to the project's own in small
  steps. Use it, not `session.Project.BPM`, for anything about what is heard.
  The stages share one undo step through `Session.DoJam`'s merge key.
  `Session.Mix` remembers what the last one brought in, for the line above the
  tabs. Call `u.endMix` before switching the pattern or the transport, and
  `u.dropMix` when the groove is replaced; `u.renewTheme(AllParts)` does that.
- `desktop/mix_files.go` reads saved projects in the background and keeps only
  their snapshots. Recent files outside the projects folder may be on a slow
  drive, so no mix waits for them.
- `Player.joinVoices` puts tracks added during playback in step, counting from
  `phraseStart`, the bar on which every voice last began its pattern. Set that
  wherever all voices are reset.
- `Delay.SetDelayTime` jumps. Use `FadeDelayTime` while echoes may be ringing.
- `jam.json`, beside the favourites, holds the Jam settings (`jamSettings`).
- `groove/macros.go` lists what each fader moves (`MacroTargets`) and
  `desktop/macros.go` binds relative sliders to it by ID.
  Each drag uses fixed starting values, then refresh resets the handle.
  `desktop/macro_routes.go` edits signed per-track routes. A fader with
  any custom route skips its defaults, even when all targets are held.
  Preserve slot order on disk and clone routes at the project boundary.
- `RerollOptions` is session UI state. Its zero value preserves the old
  seeded generator paths. `NewFromGroove` reconstructs a lineup separately
  from matching-track restore. Snapshot mixer data is optional.
- When a session edit increases embedded audio, `checkSampleBudget`
  counts base64 bytes and measures the remaining JSON using empty WAVs.

**Live mix** (`desktop/live_mix.go`) starts Jam, mixes and the Autos at once. If Mix
is off it lends a setup, held in `u.dj`. `saveJamSettings` writes
`ownMixSetup()`, so what is lent never reaches `jam.json`; a setting the user
changes meanwhile counts as theirs. `setJam(false)` and `replaceProject` end it.
`firstJam` in `desktop/auto.go` is what someone without a `jam.json` starts with. A
key that is missing from an existing file means what it meant when that file was
written, so change `firstJam` and not the fallbacks in `loadJamSettings`. `TestMain`
empties `firstJam`; use `newUserUI` to test what a new user gets.
`desktop/pace.go` has the Pace menu, which only sets `jam.every` and `mix.every`;
nothing else is stored. `drawPace` keeps the three menus in step, so call it after
changing either. `desktop/news.go` writes the line beside it: `news` asks one
function per part, in order of importance, and the first with something to say
wins. A new kind of touch or cue needs words there (`TestEveryMoveHasWords`). Do
not name things that change several times a bar, and announce short ones a bar
ahead, or nobody can read them. `mixWait` makes the first mix early while `u.dj.early` is set.

## Sampler

`SAMPLER_PLAN.md` has the reasons behind these.

- `groove/sample.go` holds the immutable `Sample`. An edit
  (`sample_edit.go`) or a marker change (`sample_slices.go`) makes a new one,
  so undo, stored patterns and the audio thread can share the old. Marker
  changes share the audio, and `sameAudio` lets a voice play on through them.
- `groove/sample_voice.go` is the voice. With every new control off it reads
  frames exactly as it did before alpha.70 (`TestDefaultsPlayAsBefore`). Put
  anything new behind a parameter whose default is off, and use `smooth` for
  clean-up that changes the sound.
- Tempo stretch is WSOLA: two overlapping grains, each new one moved up to
  10 ms to line up with what is sounding. `advance` is how fast the cursor
  moves through the sample and `speed` how fast grains read.
- `groove/sample_live.go` is the boundary with the UI. Pads go through a
  queue with one writer and one reader; gestures are one atomic value. Grab
  records the mix after the live effects and before the master. The control
  thread hands Render an empty ring and gets the full one back, so neither
  thread touches a buffer the other is using. `TakeGrab` joins rings, because
  each starts empty.
- `groove/touch.go` has a DJ's touches. A `Touch` is worked out beforehand and
  carries its own end, so none can get stuck. `Player.SetTouch` hands it to the
  live bus, which plays it by bar position, as the same `LiveEffect` a pad would
  hold or as a low cut. It lets go 256 frames before the downbeat, so that the
  kick there is whole. A held pad goes first, and starting the transport ends
  any touch. A new one needs an entry in `touchChoices`, `TouchNames` and
  `NewTouch`. `TestTouchesLeaveEverythingElseAlone` checks that nothing outside
  it changes and that it is never louder.
- `desktop/lamps.go` shows what is cued and what is running. `withLamp` lays a
  glow over a button when it is made, and `drawLamps`, last in the tick, sets the
  state of each. The state is read from the player and the modes, never stored by
  a click, so Auto's moves show as well. A new button that cues something needs
  both. Mute pads and pattern pads have colours of their own and use `cueLamp`.
- `desktop/touch.go` decides when. `touchTick` chooses one up to 8 bars ahead,
  for the next downbeat on which Jam or Auto Conductor changes something, and
  sends it just before it starts. `touchFits` lists what is in its way. Mixes
  and Auto Conductor wait only for a touch that goes on past their own start: a
  plain "one is playing" starved the Conductor at ×4.
- Jam at 32 or 64 bars (`jamLong`): ask `jamLanding` where something that should
  arrive with a Jam change may land, as it also offers phrases of `jamPhrase`
  bars. `jam.owed` is a change that a Conductor move holds up. Below `jamLong`
  everything still lands on Jam's own changes only.
- `groove/vox.go` has vocal drops. `NewVox` renders a line with its effect to a
  finished buffer, off the audio thread, so an effect may do anything. Render
  adds it after the live bus and before Grab. `Vox.Lead` is what comes before
  the first word, such as a swell. A new effect needs an entry in
  `VoxEffectNames`, `voxPart.render` and the weights in `PickVoxEffect`.
- A `VoxShape` is how a line comes and goes: `NewVox` lays out one or more
  `voxPart`s, each with its own effect and level, and mixes them. A line with
  pauses of `voxPause` or more is always a `VoxVerse`, whatever was asked for.
  `Vox.Start` is where the line is nearest, so a `VoxApproach` has a long `Lead`.
- `desktop/vox.go` decides when. `voxTick` makes a line ready up to 16 bars
  ahead and settles its place, with `voxSpot`, a bar ahead. It reads
  `config.VocalsDir` anew for every line. `voxSuits` throws a ready line away if
  its shape does not suit the moment, such as a breakdown that has begun since.
  Folders are remembered as switched off (`vocal_folders_off` in `jam.json`), so
  new ones join in.
- Vocal hooks: `groove/vox_hook.go` lays out the pieces, each a `Vox` of its own
  with a shape for which `Hook()` is true. `desktop/vox_hook.go` decides:
  `hookTick` begins one or gives it up, `hookOccasion` is what it aims for,
  `hookRoom` says when a piece can be made and `hookSpot` where it goes. The line
  across a mix is made only once the mix is under way, because a mix may be put
  off and its style decides where the bass lands. `voxMode.hook` moves on when a
  piece has rung out, in `hookHeard`.
- `groove/set_recorder.go` records a set. Render copies its finished output,
  after the master, into a `setRing` and drops the block if the ring is full; it
  never waits. A goroutine writes the file, brings its header up to date every
  few seconds and moves on to a second file before 4 GB. Lost frames are counted
  and reported. Bad disks are tested through `setFile`.
- `desktop/set_recording.go` has the button and the track list. `listSet`
  compares what is playing with what the list says last, on every tick. Note
  anything that happens on a downbeat with `u.noteSet(bar, …)`, which works out
  its time in the file.
- `groove/vocal.go` gives tagged vocals their rests. A `vocalRest` hangs off
  the `playTrack`, is nil without the tag, and outlives edits as voices do.
  `step` runs once per step and says whether it may trigger; `vocalTurns` is
  the order of phrases and rests. It waits at its first turn while the track
  is muted, soloed, empty or in a song. Renders that are measured, looped or
  exported must use `newOfflinePlayer`, or they may catch a rest.
- The tag is the `vocal` parameter. Set it with `SetVocal`, so sounds stored in
  pattern slots follow. `desktop/vocal.go` remembers choices by
  `Sample.Fingerprint` in `vocal-samples.json`, beside the presets folder; an
  answer there overrules `VocalByName`.
- `Player.NearestStep` places recorded hits on what is audible, not on what
  has been rendered. A pad holds the pattern off for three quarters of a
  step, so a step recorded just ahead does not sound twice.
- `desktop/sampler.go` builds the tab, `sampler_wave.go` the editor and
  `sampler_pads.go` the pads. `effectKeyUp` in `live.go` is the window's only
  key-up handler; route new held keys through it. `releaseSampler` must run
  wherever a key-up could be missed.

## Real-time audio rules

Code that runs on the audio thread (`Player.Render` and everything it calls:
voices, effects, LFOs) must never:

- allocate memory,
- take a lock,
- do I/O (logging, files),
- block on a channel.

Pre-allocate buffers, smooth parameter changes, and test with
`testing.AllocsPerRun` (see `synth/dual_test.go` and `groove/audio_test.go`).
New voice features should leave the default sound unchanged, so old
projects and presets sound as they did.

## Testing

```bash
go vet ./...
go test ./...
go test -race ./capture ./groove ./synth ./effects ./theme
```

The desktop tests take minutes in one process. This runs them three at a time:

```bash
go test -c -o /tmp/desktop.test ./desktop && cd desktop
/tmp/desktop.test -test.list . | grep '^Test' | xargs -P 3 -n 20 sh -c \
    '/tmp/desktop.test -test.run "^($(echo "$@" | tr " " "|"))\$"' sh
```

Some tests write files to listen to or look at when an environment variable
names a directory:

| Variable | Test | Writes |
|---|---|---|
| `GRUVBOX_SHOTS` | `go test ./desktop -run TestScreenshots` | Headless PNGs of the UI |
| `GRUVBOX_SHOTS` | `go test ./desktop -run TestHelpScreenshots` | Headless PNGs of the help window |
| `GRUVBOX_GROOVE_WAVS` | `go test ./groove -run TestWriteStyleSamples` | Grooves in every style |
| `GRUVBOX_MONO_WAVS` | `go test ./groove -run TestWriteMonoPartSamples` | Dual and SH-101 parts in every style, full and solo |
| `GRUVBOX_VOICE_WAVS` | `go test ./groove -run TestWriteVoiceSamples` | 303 character settings |
| `GRUVBOX_BANK_WAVS` | `go test ./groove -run TestWriteBankSamples` | The 303 sound bank |
| `GRUVBOX_JAM_WAVS` | `go test ./groove -run TestWriteJams` | A groove jammed for 96 bars at each amount, with a log |
| `GRUVBOX_JAM_WAVS` | `go test ./desktop -run TestWriteAutoJams` | 160 bars with Jam, both Auto buttons and a return every 6 changes, with a log. `GRUVBOX_JAM_PACE=1`–`4` sets the pace, `GRUVBOX_JAM_TOUCHES=1` adds DJ touches, and `GRUVBOX_JAM_MIX=1` writes 224 bars with three mixes instead |
| `GRUVBOX_VOX` | `go test ./groove -run TestVoxOnRealLines -v` | Nothing: it reads a folder of vocals and measures each with every effect |
| `GRUVBOX_PEDAL_WAVS` | `go test ./groove -run TestWritePedalSamples` | A groove through every pedalboard |

`scripts/*-smoke.sh` drive the real app under Xvfb with xdotool and
ImageMagick and write captures to `artifacts/` (not checked in):

```bash
xvfb-run -a -s '-screen 0 1440x1000x24' bash scripts/gui-smoke.sh
```

Several can run at once if each has its own display (`xvfb-run -n 191`, `-n 192`
and so on instead of `-a`).

`sampler-smoke.sh` also runs a private PulseAudio server with a null sink, so
it exercises the audio device without making a sound. It is the only check of
pad keys, mouse holds and latency changes in the real window.

`jam-smoke.sh` leaves the app jamming with both Auto buttons on, in the same
silent setup, then mixes into another groove and keeps it. It takes two minutes.

`record-smoke.sh` records a set in that setup and ends the app while it records,
once politely and once with `kill -9`. Both files must be playable. It takes
half a minute.

`vocals-smoke.sh` drops made-up lines while it records a set, and looks for them
in its track list. It also unticks a folder and checks that its lines stop.

`holdfx-smoke.sh` holds a pad by mouse and by key: at first, after a menu and
after faders, and with Groove history open. Fyne gives the keyboard to whatever
was clicked, which the test driver does not do, so key problems only show here.

`help-smoke.sh` presses F1 and Space in every place that could swallow them. It
also starts, pauses and ends a Live mix. It runs without audio and takes about
fifteen seconds.

When driving the real app by hand, send input only to your own process's
window (`xdotool search --pid <pid>`) and stop it with `kill <pid>`: other
windows called "gruvbox" may be someone's terminal or their own copy of the
app.

## Extending

- **A control on an existing instrument:** add it to the voice's parameter
  list (for the Dual, `dualDefinitions` in `synth/dual.go`; append, because
  the index constants follow the list) with a default that keeps the old
  sound. Missing parameters in old files are filled from defaults
  (`fillParameterDefaults`). Add the control to the instrument's panel in
  `desktop/`, and to `RandomiseSound` in `groove/sound.go` if it should be
  explored.
- **An LFO target:** append to the end of the relevant list in
  `groove/track_lfo.go`. Saved projects store indices, so keep the original
  voice targets and the appended destinations in order. Each oscillator
  runs either in the voice or in the shared track path, once per sample.
  Volume acts before FX and equal-power pan after FX. Shared synth routes
  update every eight samples around the knob or step lock. The native
  Envelope target controls filter depth, bipolar on Dual and unipolar
  on SH-101. Run the routing tests in `groove/track_lfo_test.go`.
- **A factory sound:** add it in `groove/factory_sounds.go` (or the
  `*_bank.go` files) after the existing ones, and update the count in
  `groove/presets_test.go`. The bank level tests keep new sounds near the
  default's loudness.
- **A generator:** add it to `kindActions` in `groove/generate.go` (and to
  `melodic` if it writes notes in key); the inspector shows the list as
  buttons.
- **A part in grooves:** add a `partRecipe` with a role to the style in
  `groove/style.go`, a label in `roleLabels` (`groove/fit.go`), and say in
  `answers` whether it should play in the bass's gaps.
- **An effect:** see the Phase B notes in `SOUND_VARIETY_PLAN.md`.
- **A keyboard shortcut:** add it to `UI.key` or `UI.content` in `desktop/ui.go`,
  to `helpSections` in `desktop/help_text.go` and to the table in the README.
  `TestHelpListsEveryShortcut` reads the source and fails if the help lacks it.
- **A feature people should know about:** describe it in `helpSections` too. A
  section's `tab` is the editor tab F1 opens it from, and the All shortcuts page
  is made from the topics marked `keys`.

- **Newer colour themes:** `theme/collection/schemes.txt` is made from an archive
  of the Tinted Theming repository, with its licence at the top. The commands to
  rebuild it are in `theme/collection/update.go`. `Scheme.Light` sorts a theme into
  the dark or light half by its colours, not by its label.

## Pitfalls

- Use `newSlider`, `newSelect` and `newCheck` (`desktop/keycontrols.go`), not
  Fyne's own. Fyne's keep the keyboard after a click and swallow Space and the
  other shortcuts.

- In desktop tests, `test.LaidOutObjects` makes new renderers. A list or grid
  (`widget.GridWrap`) then scrolls one that is not on show, so find widgets with
  `walkObjects`.

- Generation should stay seedable: take a `*rand.Rand` and iterate maps in
  sorted order. Adding a random draw shifts seeded tests that depend on later
  draws, so expect to re-pick a seed now and then.
- `Project.Style` and `Track.Role` are `omitempty`: the file format version
  only changes for incompatible changes.
- Envelope times in seconds (`groove.TimeParameter`) vary by ratio, not by a
  share of their range, and show on log sliders.

## Versions and releases

Every change bumps the patch version in `VERSION`, `config/config.go`,
`README.md` and `CLAUDE.md`, with an entry in `CHANGELOG.md`. Releases are
tagged `v<VERSION>` and marked as pre-releases.

Never attach the binary from a plain `go build`: it needs a glibc as new as that
of the machine it was built on. Make the release with podman instead:

```bash
scripts/release.sh         # builds dist/ in an AlmaLinux 8 container (glibc 2.28)
scripts/release-test.sh    # starts it in clean Debian 10, Ubuntu 22.04 and AlmaLinux 9
```

`release.sh` stops if the binary needs a newer glibc than 2.28 or holds home paths
or your user name. Attach everything in `dist/`: the binary, its checksum,
`LICENSE` and `THIRD_PARTY_LICENSES.txt`. The Go version is pinned, with its
checksum, in `scripts/release.Containerfile`. The first run takes some minutes;
after that the image and the Go cache (podman volume `gruvbox-build-cache`) are
reused.

`release-test.sh` installs only GTK 3, Mesa and ALSA, as any desktop has, opens the
window under Xvfb and leaves screenshots in `artifacts/release/`. It plays to
ALSA's null device, so it does not test sound, and it draws with Mesa's software
renderer.
