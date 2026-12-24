# Gruvbox

Version: 3.0.0-alpha.101

**A groovebox that starts with a good groove, and keeps it moving.**

![A fresh groove, straight after launch](docs/screenshots/groove.png)

Press **Play** the moment it opens and you are already listening to something
worth keeping. Each launch writes a fresh groove in one of six styles (acid,
minimal, electro, dub, hypnotic or broken): in key, with a matching kit,
sounds and effects. Hold the parts you like and re-roll the rest. **Grow into
a track** turns the loop into a full arrangement in a few seconds. Switch on
**Jam** and it keeps evolving while you listen, and even mixes into your other
grooves. When it lands on something good, keep it and export it to WAV.

| | |
|---|---|
| ![Grow into a track: a full arrangement from one loop](docs/screenshots/grow-song.png) | ![Per-track effects chain from a pedalboard](docs/screenshots/effects.png) |
| **Grow into a track:** one loop becomes a whole song. | **Effects:** per-track pedal chains, each pedal with its own LFO. |
| ![Groove history with recent grooves and favourites](docs/screenshots/history.png) | ![Open and Save dialog with places, preview and bookmarks](docs/screenshots/file-dialog.png) |
| **Groove history:** go back to anything you heard; star the keepers. | **Files:** a keyboard-driven Open/Save dialog with previews. |

It is a native Linux desktop app, still in alpha. If you enjoy it, you can
[support Gruvbox on Ko-fi](https://ko-fi.com/subbaan). ♥

## Listen

These loops come straight out of Gruvbox: random grooves exported with
**Export WAV**, with no editing.

| Loop | Length |
|---|---|
| [▶ Sub Zero](docs/audio/sub-zero.mp3) | 0:08 |
| [▶ Phrygian Meltdown](docs/audio/phrygian-meltdown.mp3) (132 BPM, G Phrygian) | 0:08 |
| [▶ Velvet Undertow](docs/audio/velvet-undertow.mp3) (115 BPM, B minor, swung) | 0:08 |
| [▶ Abyssal Drift](docs/audio/abyssal-drift.mp3) | 0:08 |
| [▶ Easy Voltage](docs/audio/easy-voltage.mp3) | 0:04 |
| [▶ Ghost Signal](docs/audio/ghost-signal.mp3) | 0:07 |

## Getting it

Pre-built Linux x86-64 binaries are attached to the
[releases](https://github.com/subbaan/gruvbox/releases). Download
`gruvbox-linux-x86_64`, make it executable (`chmod +x`) and run it.

Releases from 3.0.0-alpha.94 on run on most desktop Linux distributions since
2018 (glibc 2.28 or newer), such as Debian 10, Ubuntu 18.10, Fedora 29 and
RHEL 8. They use the OpenGL, X11 and ALSA libraries that a desktop already has.

To build it yourself you need Go 1.24 or newer, a C compiler, and the
OpenGL, X11 and ALSA development files:
- Arch: `mesa libx11 libxcursor libxrandr libxinerama libxi libxxf86vm alsa-lib`
- Debian or Ubuntu: `libgl1-mesa-dev xorg-dev libasound2-dev`

```bash
git clone https://github.com/subbaan/gruvbox.git
cd gruvbox
go build -trimpath -o gruvbox
./gruvbox
```

## Running

```bash
./gruvbox                  # the desktop app
./gruvbox --no-audio       # edit without opening an audio device
./gruvbox --version        # or -V
./gruvbox --help           # every option
./gruvbox --tui            # the legacy terminal interface (see docs/TUI.md)
```

Projects, sounds, themes and settings live in `~/Documents/gruvbox`.
Audio goes in the `gruvbox` folder of your music folder, usually `~/Music`:

| Folder | What is in it |
|---|---|
| `samples` | samples to load, with your `recordings` and `trimmed` ones inside, and `vox` for [vocals](#drop-in-vocals) |
| `sets` | recorded sets and their track lists |
| `exports`, `stems` | exported WAVs and stems |

These are where the dialogs start. You can save anywhere you like.

## Quick start

1. **Space** plays the groove Gruvbox started with. The status line names its
   style, tempo, key and the sounds it picked.
2. Click **Randomise lineup** on the top bar for a new set of instruments
   and parts. **H** protects a track. Lineup also keeps samplers, tracks
   edited in other patterns and tracks with song mute overrides. To keep
   the lineup and reroll the groove, press **Ctrl+R** (**Randomise all**).
   The **▾** beside the button also offers drums or synths only.
3. Select a track and press **G** (**Fit groove**) for a new part that suits
   the groove, or **R** for a new sound. The buttons at the top of the
   inspector hold more generators.
4. **Track**, with the plus, adds an instrument, set up the way the groove's style would
   use it. Press **G** to give it a part.
5. **Live mix**, the green button beside Play, plays an [endless mix](#live-mix) by itself.
   **Ctrl+G** grows the pattern into a whole song, and **J** starts Jam.
6. **Ctrl+H** opens groove history if you want an earlier groove back.
7. **≡ → Export WAV** writes the pattern or the song. **Ctrl+S** saves.

Every change can be undone (**Ctrl+Z**). Press **F1** for help: it opens at the
page for the tab you are on, has a search and lists every shortcut. The **?**
buttons explain what is around them.

## Instruments

- **TB-303** acid voices with a diode-ladder filter, accent and slide. Beyond
  the classic knobs there are drive, an accent sweep that builds over
  consecutive accents, gate length, pulse width, a saw/square mix, noise and
  band-pass and high-pass filter modes. 32 built-in sounds.
- **Dual synth**: two oscillators (saw, pulse, triangle or sine) into a
  driven 12/24 dB filter with separate filter and amp envelopes. What two
  oscillators can do is its strength: an interval on oscillator 2 makes every
  note a two-note chord, **sync** gives the tearing sync lead (sweep it with
  the envelope or an LFO), **FM** makes bells and knocking basses, **ring
  mod** makes metallic tones, and **unison** thickens oscillator 1 into three
  detuned voices. In grooves it plays held, sliding melodies, offbeat chord
  stabs, pads, counter lines and layers. 15 built-in sounds.
- **SH-101**, modelled on the Roland original: one oscillator mixing saw,
  pulse, a locked sub-oscillator and noise into a self-oscillating 24 dB
  filter, with one envelope, its own LFO (which can retrigger the envelope
  for trills) and portamento. In grooves it plays what its arpeggiator and
  sequencer were known for: **Arp** runs up and down each bar's chord, and
  **Sequence** loops a short figure that cycles across the bar line. 11
  built-in sounds.
- **Drums**: analog-modelled kick, snare, clap, rimshot, closed and open hat,
  tom and crash, each with five to eight built-in sounds. Toms can play
  pitched notes, down to a bassline. Gruvbox keeps the toms it chooses under
  150 Hz; the **Root pitch** knob still goes to 300.
- **Sampler**: load, drop or record a WAV, or grab the last bars you heard.
  Edit it, cut it into slices, keep it in time with the groove and play it on
  pads. See [Using the sampler](#using-the-sampler).

Every track has two LFOs. For a gentle stereo sweep, open **LFO**, enable
LFO 1 and choose **Pan**, **Sine**, **Tempo division**, **2 bars** and a
depth of 0.3. Leave **Retrigger on note** off so the sweep continues across
notes. Pan moves around the mixer position after FX. Drum and sampler
tracks also have **Volume** for tremolo before FX.

On the 303, Dual and SH-101,
choose **Envelope** to vary how far each note’s envelope moves the filter.
On Dual the sweep can reverse direction. Try a slow synced triangle on a
repeating bassline with the cutoff turned down.

| Synth | More LFO destinations |
|---|---|
| 303 | Decay, Drive, Accent amount, Noise level |
| Sampler | Filter, Pitch, Start offset, Decay, Resonance |
| Dual | Attack, decay and release for amp and filter separately, Accent amount, Noise level |
| SH-101 | Attack, Decay, Release, Accent amount, Noise level |

**Accent amount** varies the strength of accented steps. On the 303 try
using **Decay** on one LFO and **Drive** on the other.

**Randomise sound** (**R**) usually
starts from one of the track's built-in sounds and varies it, so settings
that belong together stay together. The new sound is as loud as the old one,
without moving the fader. On every track, each press replaces
the FX chain with the new sound’s pedals. Sounds without pedals and fully
random rolls start dry. FX bypass stays as you set it. Undo restores the
sound, pedals and their step locks together. **Sound → Presets…** opens the sound
library: try the built-in sounds, save your own, and import or export
`.gruvsound` files.

## Effects

Every track has its own chain of effects: overdrive, fuzz, distortion,
envelope filter (auto-wah), multimode filter, phaser, flanger, chorus, tape
echo, delay, reverb, bit crusher and compressor. Each effect has two LFOs of
its own. **FX → Pedalboard…** loads a ready-made chain whose settings vary
each time within the board's idea (Squelch wah, Fuzz acid, Dub tape and
more), and **FX → Randomise** explores the chain you have. Playback and mix exports
go through a master limiter, so loud grooves don't clip.

## Making grooves

Choose **Randomise lineup ▾ → Generation settings** to steer the next reroll.
Pick a style and a length (one, two or four bars), or leave either up to
Gruvbox. Keep the current tempo, swing and key independently. For example,
set the tempo to 130, choose Hypnotic and tick Keep tempo. **Apply** leaves
the music playing. Press **Ctrl+R** when you want another take.

These settings last until you quit. They apply to Randomise all, lineup,
drums and synths. Held tracks still take priority. The strip above the grid
shows the current style and key. Default Dual and SH-101 track labels show
the part each plays.

- **Styles**: a new groove's style picks the tempo, swing, key, length (one,
  two or four bars), track layout, drum patterns, sounds and effects. It also
  leaves one or two tracks silent with a sound ready, for you or Jam to bring
  in. A part that comes out much louder or quieter than usual is balanced
  behind its fader.
- **Fit groove** (**G**) writes a part that suits the groove: the style's
  drum pattern, or for a synth a line in its role (bass, counter line, pad,
  stabs, melody, arpeggio…) in the groove's key. Parts above the bass stay an
  octave clear of it and play in its gaps.
- **Generators** at the top of the inspector write other kinds of part:
  Acid, Bassline, Sparse and Busy lines in key; Lead and Stabs on the Dual;
  Arp and Sequence on the SH-101; drum families such as four-on-the-floor,
  broken, half-time and shuffled hats; Mutate and Variation. Under **⋯** are
  a phrase composer, Euclidean rhythms and a parameter-lock generator
  (sweeps, ladders, build-ups, humanise).
- **Groove history** (**Ctrl+H**) keeps the last 20 grooves you
  randomised or mixed, the latest you heard at the top.
  Star favourites to keep them between runs. **Restore** puts matching parts
  into the selected pattern and respects Hold. **Open new** starts a fresh
  project with the original instruments and mix, even after a lineup change.
  Older favourites use default mixer settings. Reload sampler WAVs separately.

## Editing

- **Steps and piano roll**: click to enter notes; drag a note's right edge to
  lengthen it; shift-click to select several and drag them as a phrase. Each
  step has velocity, probability, accent, slide and "every N loops".
- **Parameter locks**: press **K** (Lock step) and any sound or effect control
  you move is written for the selected step only. Steps with locks show **L**.
- **Patterns**: 64 slots, A1 to H8, in eight banks. Pattern changes while
  playing land on the next bar. **Ctrl+Shift+P** stores a pattern's whole
  sound and mix, so switching patterns can change the sound too.
- **Mixer** tab: level, pan, mute and solo for every track side by side.

## Using the sampler

![The Sampler tab: a sliced loop above the pads](docs/screenshots/sampler.png)

The **Sampler** tab is a sample editor above 16 pads. Projects embed their
samples, so edits never change your WAV files, and **Ctrl+Z** undoes them.

### Get a sound in

- **Load…** picks a WAV (up to 16 MiB). You can also drop one on the window.
- **Record…** records an input or whatever the computer is playing.
- **Grab** takes the last 1, 2 or 4 bars you heard, live effects included,
  and puts them on a new sampler track, sliced and ready for the pads. The
  music carries on. **Ctrl+Shift+G** does it from any tab.
- **Resample** renders one track, or the whole pattern, to a loop. When you
  resample a track, the loop plays and the original is muted.

### Edit it

Drag **Start** and **End** on the waveform. Scroll to zoom, drag the
background to move along, click to hear that part, and right-click for more.
**Snap** puts markers at zero crossings, where the wave passes through
silence, so cuts do not click.

- The **Region** row halves, doubles or moves the part between the markers.
- The **Edit** row works on that part: crop, cut, silence, double, reverse,
  normalise, fade in or out, and mono.

### Save it

Your trim and edits are saved with the project. To keep the sound as a file,
click **Save WAV…**: it writes the part between Start and End, with its
direction, gain and fades, and suggests a new name in `trimmed`. Pitch,
slices, filter and effects are left out; **Resample** the track first to
include them.

### Slice it

**Slice at hits** finds where each sound begins; the slider sets how soft a
hit can be and still count. **4** to **64** cut equal parts. Double-click the
waveform to add or remove a slice, and drag a marker to move it.

- Each slice gets a pad and a note, from C2 upwards.
- **To pattern** writes the slices as steps in their original order, so you
  can move, mute and lock each one.
- **Chop** rearranges them. Downbeats stay put, so it still sounds like a
  beat. Press it again for another version.

### Keep it in time

Set the loop's length in beats (**Guess** picks the likeliest), then choose
**Sync**. **Repitch** speeds it up like a record. **Stretch** keeps the
pitch. **Set project tempo** does the reverse and moves the groove to the
loop's own tempo.

### Give vocals a rest

Words get tiresome much sooner than a beat does. Tick **Vocal** and the track
plays for about 4 bars, rests for 4 to 12, and comes back a little different:
sometimes only the first half, sometimes with its last beat chopped or its
last words echoing. Your steps stay as they are; untick it for the plain loop.

- The button beside it shows how long the vocal sings or rests. Press it
  during a rest to bring the vocal in when its loop next starts.
- Unmuting the track starts a fresh phrase. Solo turns rests off.
- A file with vox, vocal, voice or acapella in its name, such as
  `vox_somename.wav`, is ticked when you load it. If you change the tick, your
  choice is remembered for that audio, even if you rename the file.
- Rests happen in Pattern mode. In a song, each section's mutes decide. **Grow
  into a track** keeps tagged vocals to the drops.

### Play it live

Hold a pad with the mouse or the keyboard: **Q** to **I** for the top row,
**A** to **K** for the bottom. A held pad takes over from the track's
pattern, which comes back when you let go.

- **Quantise** starts pads on the grid. **Roll** repeats a pad while you hold
  it, triplets included.
- **Rec** (**L**) writes what you play into the pattern. One take is one undo.
- Hold **Z** to reverse the track, **X** for half speed, **C** to freeze the
  last sixteenth and **V** to scramble the slices.
- **Latency** is the delay before you hear a pad. Lower it for playing, and
  go back to **Safe** if the sound breaks up.

These keys replace the usual shortcuts only while the Sampler tab is open. If
they stop answering, click a pad.

### Shape it

The inspector's **Sound** tab has the rest: a filter that turns left for
low-pass and right for high-pass, decay, start offset, repeats, slice shift,
scramble, loop start and loop fade. Most of them can be locked per step, and
the filter, resonance, offset, scramble and decay can be mapped to the macros
in Perform.

## Arranging and performing

- **Song** tab: sections of patterns with bar counts and per-section mutes,
  shown as a timeline. Choose **Song** beside the pattern pads to play it.
- **Grow into a track** (**Ctrl+G**): the selected pattern becomes the peak,
  and the rest of its bank gets seven variations. The 14-section song
  introduces layers in stages, accelerates the drum roll and opens the synth
  filters, then leaves a gap before the first drop. The breakdown leads to a
  kickless rebuild and a varied second drop before the outro strips the mix
  back. **Short** is about two minutes at 128 BPM, **Full** about four.
- **Jam** (**J**, Perform tab): every 4, 8, 16, 32 or 64 bars it makes a change,
  from **Gentle** (a nudge) to **Wild** (new lines and patterns). In between it
  builds up and breaks down: parts come in and filters open, then parts drop
  out and it gets wetter. New sounds are matched to the loudness of the old
  ones, so changes keep their place in the mix and your faders do not move.
  Each change can be undone, and held tracks are left alone.
  At 32 or 64 bars it holds on to a groove for a minute or two at a time. DJ
  touches and vocals still come in between, and a mix counts as a change: with a
  mix every 64 bars and Jam at 64, Jam makes none of its own.
  [Auto](#let-the-faders-move) adds slow fader movement and builds and drops.
  [Theme](#return-to-the-theme) brings the original tune back now and then, and
  [Mix](#mix-into-other-grooves) moves on to another groove, like a DJ.
- **Perform** tab: queue a drum fill (**F**) or a variation for the next bar;
  keep the last take in an empty pattern.

### Live mix

Press **Live mix**, the green button beside Play, or **Ctrl+J**, and Gruvbox plays by itself for
as long as you like. The groove keeps changing, builds and drops, and every few
minutes it mixes into another one, as a DJ would. The note on the **Perform** tab is
green meanwhile: open it to see what is going on, and to join in.

- **☆ Keep** adds the groove you hear to your favourites. It is green while a new
  groove plays that is saved nowhere: keep it if you like it. Kept grooves can
  come back in a later mix.
- **Space** pauses. **J** ends the mix and leaves the groove playing, for you to
  work on. Pressing **Live mix** again ends it and stops the music.
- To keep the whole thing, [record the set](#record-the-set).

It sets **Mix** to **both** and **varied**, and switches on **Auto** for the
Conductor, Hold FX and Live macros. Those go back when it ends and are not
remembered, unless you change one meanwhile. If you have already
[set up Mix](#mix-into-other-grooves) yourself, Live mix leaves everything as you
have it and only starts it. How often and how much the groove changes are always
your own Jam settings.

**Pace**, at the top of the Perform tab, says how much happens:

| Pace | Jam changes something | A new groove comes |
|---|---|---|
| **Lively** (to begin with) | every 16 bars | every 64 bars, about 2 minutes |
| **Relaxed** | every 32 bars | every 128 bars, about 4 minutes |
| **Background** | every 64 bars | every 128 bars, about 4 minutes |

If you have not set up Mix, the first new groove comes sooner, after about a minute.
The menus beside **Jam** and **Mix** further down set the bars one by one. Pace then
says *custom*.

The line beside Pace says in plain words what you are hearing, such as *Hold FX has
taken the bass out. It all comes back in 8 beats*. It names the part of Perform that
is at work, so watching it for a few minutes shows you what each one does.

### Play a live arrangement

![The Perform tab with Jam and live macros](docs/screenshots/jam.png)

1. Choose **Pattern**, press **Space** and open **Perform**. Hold any
   tracks you want to protect with **H**. Leave automatic Jam off for
   manual control or switch it on with **J**.
2. Press **D** to drop a part on the next downbeat. The kick and the last
   playing part stay in. Press **B** to return a part Jam dropped or to
   write a part for an idle instrument. **N** makes one Jam change at the
   selected intensity. Press the same key again while queued to cancel.
   Press **X** in Perform to bring back all unheld parts that Jam dropped.
   Tracks you muted yourself stay muted. A manual move takes priority over
   an automatic one due on the same bar.
3. Sweep **Brightness** and **Resonance** across the synths. **Space**
   adjusts the wet mix of active delay, tape echo and reverb pedals. The
   handles return to centre on release and the sound stays where you left
   it. **Ctrl+Z** reverses a whole drag. Held tracks stay untouched.
4. Try **F** for a fill. When you hear something worth keeping, choose
   **Keep last** (1, 4, 8 or 16 bars) and **Append to Song**. The button
   shows how many complete bars are available. You can stop first. Starting
   Pattern playback again clears the rolling window.
5. Listen in **Song** mode or edit the new sections in the Song tab.
   Captures use unused pads and append to the existing arrangement. Undo
   removes the entire capture. Save the project to keep it between runs.

Capture takes a snapshot on each downbeat, including fills, variations,
notes, sounds and mix. Song playback uses the project tempo and swing.
Probability runs again, and notes or effects across section boundaries can
sound different. Movements within a bar are not recorded. When tracks are
added or removed, as a mix does, capture starts again from there.

### See what is cued

Moves in Perform wait for the next bar, and their buttons show it:

- **Pulsing outline:** cued. It pulses on the beat until the move begins.
- **Solid:** running. Moves that are over at once, such as Thin out or a Drop,
  stay lit for half a bar.
- **Plain:** nothing is waiting.

The Auto buttons light the same ones, so you can watch what they are about to
do. The pattern pads at the top pulse too while a pattern waits for its bar.

### Conduct a build and drop

In **Perform**, play a pattern and leave **Transition** on **8 bars**.
Press **O** for Rise. Listen for the synth filters opening, hats filling
the gaps and the snare or clap picking up speed. On the last beat the
kick skips its hits. The kick stays out while you play over the break.
Press **X** when you want the groove back on the next downbeat.

| Perform key | Move | What you hear |
| --- | --- | --- |
| U | Strip | Softer hits, fewer offbeats and less percussion |
| I | Build | Brighter synths, extra hats and pickups |
| O | Rise | An accelerating roll into a kick-free break |
| P | Break | A gentler transition that ends without the kick |
| X | Drop | The underlying groove, including parts Jam dropped |

Moves start on the next bar. Choose **1, 4, 8, 16 or 32 bars** before
cueing a move. Jam makes no changes of its own until the Drop. Press its key again before launch to cancel. Drop always takes
effect on the next bar. The parts you hear depend on the instruments in
the lineup, their step resolution, mutes and Hold settings.

The faders follow the move. Drag one to take over on the next downbeat.
**Energy** changes velocity and synth cutoff. **Density** thins offbeats
or adds hats. **Tension** adds snare and clap rolls. **Evolution** moves
accents and shifts some offbeat synth notes up an octave.

Automatic Jam waits during a move and resumes after Drop. Conductor leaves
your patterns untouched. Stop or enter Song mode to clear it. Use **Keep
last → Append to Song** to save the bars you played, then export the song
if you want those changes in your stems.

### Return to the theme

A long Jam can end up far from the tune you liked. **Theme**, in the Jam panel,
brings it back every 6, 12 or 24 changes, then varies it again. It starts at
**every 24 changes**.

The theme is the groove as it was when you switched Jam on. When a return is
due, the synth lines come back first and the drum patterns at the change
after. Only the notes return: sounds, effects and faders stay where Jam has
taken them. Parts Jam dropped play again, parts it added to silent tracks go,
and held tracks and parts you muted stay as they are.

- **Return now** brings the synth lines back at the next bar. The drums follow
  at Jam's next change, or at once if you press it again. With Jam off, both
  come back together, so it also works after a Jam.
- **Set theme** makes the groove as it is now the one to return to.

Notes you edit while Jam runs become part of the theme, and undoing the edit
takes them out again. Randomising, restoring a groove or choosing another
pattern pad starts a new theme. The theme is not saved with the project.

### Mix into other grooves

Leave Jam on and it can go from one groove to the next. In the **Mix** row of
the Jam panel, choose where they come from:

- **saved**: the projects you saved (in the projects folder, plus those you used
  lately) and your ★ favourite grooves. A project gives the pattern that was
  selected when you saved it.
- **new**: grooves made on the spot.
- **both**: takes turns, and makes a new one when nothing saved fits.

Then choose how often: every **64**, **128** or **256 bars**, which is about 2,
4 or 8 minutes. **similar** stays in the same style, **any style** does not.
Either way the next groove is within 10% of the tempo, and related keys are
preferred. Mix starts at **off**, and your choices are remembered.

A mix takes 16 bars, and parts fade in and out as on a DJ's mixer:

| Bars | Old groove | New groove |
|---|---|---|
| 1–4 | plays on | hats fade in |
| 5–8 | hats, snare and toms fade out, synths close their filters | snare or clap fades in, and a melody if the keys go together |
| 9 | everything left stops | kick, bass and key come in together, after a drum fill |
| 9–16 | echoes ring out | the bass opens up, then the other synths fade in |

The new groove is matched to the loudness of the old one, and then becomes
Jam's theme.

#### Vary the mixes

That is a **blend**. Set **Mix style** under the Mix row to **varied** and Gruvbox
picks one of four ways each time, never the same one twice running:

| Mix | Length | What you hear |
|---|---|---|
| **Blend** | 16 bars | as above |
| **Bass-kill blend** | 16 bars | the same, with the bass out for the two bars before the change |
| **Echo-out cut** | 8 bars | the old groove plays four more bars, its last beat echoes away, and the whole new groove lands on the one |
| **Breakdown mix** | 16 bars | the drums fall away, the new melody comes in alone from bar 9, then its kick and bass land on bar 13 |

A cut is at most one mix in four, and more likely when the two keys do not go
together. The status line says which one is under way. Mix style starts at
**varied**, and your choice is remembered.

**The tempo stays put during a mix.** A DJ matches the next record's speed to
the one playing, and so does Gruvbox. Afterwards the tempo creeps to the new
groove's own, by half a BPM every 8 bars. The BPM box shows what is playing.
Type a tempo to set it at once. Stopping also goes to the groove's own tempo,
which is the one **Save as…** saves.

The line above the tabs says what is playing. A groove that is saved nowhere is
marked **NEW**, for example *NEW · Acid · A minor · 128 BPM*:

- **☆ Keep** adds the groove to your favourites as you hear it at that moment,
  with everything Jam has done to it, and then says **★ Kept**. Once Jam or you
  change something it says ☆ Keep again, so you can keep that version too.
  During a mix it is for the old groove until that stops (when the bass changes,
  or in a breakdown when the new melody comes in), and for the new one after
  that. **≡ → Groove history** lists your favourites and takes them
  out again.
- Keep is **green** for a NEW groove until you keep or save it. After that it stays
  plain, whatever Jam changes.
- **Save as…** saves the project as it is now.

Both buttons are always there, at the left of that line, whatever is playing.
Keep works without a mix too.

**Mix now** starts one at the next group of four bars, with Jam off too. Press
it again to cancel. One **Ctrl+Z** takes back a whole mix, and both grooves are
in Groove history.

Tracks you hold with **H** play on. A held synth keeps the key and any held
track keeps the tempo and swing. Your other pattern pads are not touched.
Sampler tracks are muted when the old groove stops, and samples inside saved
projects are not brought in. A mix waits while the Conductor is making a move
or a card is open.

### Let the faders move

For music that keeps changing while you do something else, switch Jam on
(**J**) with one or both **Auto** buttons in Perform lit, as they are to begin with.

- **Live macros · Auto** glides two or three faders at a time, each over 8 to
  16 bars, then leaves them there or brings them back. While Jam builds they
  lean towards brighter and more driven, and while it releases towards more
  echo and reverb. Gentle moves them about a quarter of the way, Evolving
  nearly half and Wild further.
- **Conductor · Auto** makes a move by itself, about every 50 to 90 bars on
  Evolving, then drops back to the groove a few bars later. Wild does it more
  often. Gentle does it less often and never takes the kick out.

The menu beside each button sets its pace, from **×1** to **×4**. At ×2 to ×4
the faders glide that many times quicker, more of them move at once and they
travel further. The Conductor moves more often, down to about every 16 bars on
×4, and always leaves room for a Jam change in between. ×4 on Wild is hectic.

Your own settings stay underneath, so **Ctrl+Z** and **Ctrl+S** ignore the
movement. **Keep last** and starring a groove keep what you hear. Drag a
moving fader to take it over: your change stays, and Auto leaves that fader
alone for 16 bars. To keep Auto off a fader for good, click its name and clear
**Moves with Auto**. **H** protects a whole track. Cueing a Conductor move
yourself ends an automatic one.

Switching Auto or Jam off eases the faders back over two bars. Song mode
plays without them. Gruvbox remembers both buttons, their paces, the amount and
how often Jam changes, but always starts with Jam off.

### Play the mute pads

In Perform, use **↑ / ↓** to select a track (›). Tap a pad or press **M**
for the selected track. Choose Immediate, Next beat, Next bar (default)
or Every 4 bars. Four-bar changes land at the start of bars 5, 9, 13 and
so on. The countdown shows how many beats remain. Tap a queued pad again
to cancel it while the arrow is visible. All mutes prepared together
share one undo.

Stopping, switching patterns or changing the timing clears waiting pads.
If you keep dragging a slider across the boundary, pending pads wait for
the next boundary on that grid. Muting while stopped is immediate.
Song playback uses section mutes, so the pads are disabled in Song mode.

### Hold FX

Hold a button or its key in Perform. The sequencer keeps running underneath.
Release to return to the groove. One effect can be held at a time.

| Key | Effect |
|---|---|
| Q | Stutter repeats the last 1/32 note |
| W | Beat repeat loops an eighth note |
| E | Dub echo sends the mix into a dotted-eighth stereo delay that rings out on release |
| T | Filter sweep closes a low-pass filter |
| Y | Tape stop slows the mix to silence |
| Z | Low cut takes the bass out until you let go |
| C | Loop roll repeats the last beat in shorter and shorter pieces |
| V | Echo out cuts the music and lets its last notes ring on |

These effects process the live master output, including held tracks.
They are absent from WAV exports and rolling song captures. To keep them,
[record the set](#record-the-set).

### Let a DJ's touch in

**Auto** under **Hold FX** makes a DJ's moves by itself while Jam is on. Each
one ends on the downbeat of a Jam change, or of a Drop by Auto Conductor, so the
bass and the change arrive together.

| Touch | What you hear | From |
|---|---|---|
| Bass dip | the lows thin out for 2 or 4 bars | Gentle |
| Bass kill | the lows are gone for 2 or 4 bars, back on the one | Evolving |
| Filter ride | a low cut climbs for 8 bars, then snaps open | Evolving |
| Echo out | the last beat is cut and its echo rings on | Evolving |
| Loop roll | the last bar repeats in shorter and shorter pieces | Wild |
| The gap | a beat of silence before the one | Wild |

How bold they are follows Jam's own setting: Gentle, Evolving or Wild. They are
meant to be rare, about one every 64 bars on Evolving. The menu beside Auto
makes them up to four times as frequent.

None comes twice running, except on Gentle, which has only one. None comes just
before or during a mix, and holding a pad ends one. The line at the top of
Perform counts down to the moment everything comes back.

### Drop in vocals

Gruvbox can speak a line over the music now and then. Put WAVs, up to 30 seconds
each, in `~/Music/gruvbox/samples/vox`, and check that **Auto** beside **Vocals** in
Perform is lit, as it is to begin with. It works while Jam is on.

Each line gets a different treatment from the one before: nearly dry, a dub
echo in time, a thin radio voice, slower and deeper, far away in a big room, its
first sound chopped and repeated, or a swell that runs into the first word.

Lines also come and go with the music:

- Something swells into a line, and its last word echoes away in time.
- At a change, a short line is usually answered two bars later from further away,
  then once more, fainter still.
- Before a Drop it comes closer: far off, then nearer, then right in front.
- A longer line with pauses is spoken a sentence at a time, and each sentence
  starts on a downbeat.

Now and then, one line becomes a **hook** that ties the music together. It is used
three times, with a different effect each time:

1. Its first word is teased, chopped, in the old groove.
2. The line is said across the mix, first from far off, and ends as the new bass
   lands.
3. Its last words come back once in the new groove.

Of a long line, one sentence is the hook. With **Mix** off, the line leads up to
the return of Jam's [theme](#return-to-the-theme), or to the start of a phrase if
that is off too. At least two other lines come before the next hook. The **Hooks**
button turns them off.

- A line comes every two to four minutes. The menu beside Auto makes them up to
  four times as frequent.
- It leads up to one of Jam's changes, or begins with it. With Auto Conductor
  on, it prefers a breakdown or the moment before the Drop. In a mix, it leads
  up to the change of bass.
- **soft**, **medium** and **loud** set the volume, measured against the groove
  that is playing.
- **Folders…** lists the folders inside `vox`. Lines come from those you tick.
  Each folder gets an equal turn, however many files it has, and a new one is
  ticked to begin with.
- **Drop one** says a line at the next bar, with Jam off too.

Flat and slow lines work best, recorded without reverb. In a long one, leave a
pause of about half a second or more between sentences. New files join in while
it plays. A line is not repeated until half of the others in its folder have been
heard. Takes of one line count as the same if only the end of the name differs,
as in `stay under 1.wav` and `stay under 2.wav`.

You hear vocals live, in Grab bars and in a recorded set, whose track list names
each one. They are not in Keep last or an exported WAV.

### Record the set

**● Record set** in Perform, or in the **≡** menu, records everything you hear:
live effects, fades, mixes and all. Choose a file, then leave it running for as
long as you like. The button shows the time and the size so far. Press it again
to finish.

The recording is a 16-bit 44.1 kHz stereo WAV, at about 10 MB a minute or
600 MB an hour. It begins when you press Play and leaves out the time playback
is stopped. New ones go in the `sets` folder unless you choose another.

A track list with the same name sits beside it, as plain text:

```text
    0:00  Dub · D Natural minor · 124 BPM
    4:08  Mix → NEW · Dub · G Natural minor · 126 BPM
    4:23      The bass, kick and key change
    5:40      Touch · Bass kill
    6:12      Conductor · Rise
```

Use it to find a moment again, or to name the grooves when you share the set.

You can close Gruvbox while it records, and the file is finished first. After a
crash you lose a few seconds at most. If the disk fills up, recording stops, a
message says so and what fitted is kept. After more than six hours it carries on
in a second file, as a WAV cannot be longer.

### Map the eight macros

| Macro | Automatic targets |
|---|---|
| Brightness, Resonance | Synth filter cutoff and resonance |
| Space | Wet mix of enabled delays, tape echoes and reverbs |
| Drive | 303, Dual and kick drive |
| Movement | Depth of enabled instrument LFOs with a target |
| Percussion | Drum levels, keeping the kick steady |
| Width | Pan spread around the kick, bass and lead |
| Acid | 303 accent, sweep and envelope amount |

Click a [macro name](docs/screenshots/map-macro.png), choose a track and
destination, set depth and press **Add / update**. Repeat for other
destinations, then **Apply**. For example, map Brightness to one synth's
cutoff at +40% and another's at −25%. Dragging right opens the first
filter and closes the second. Each sweep starts from the current mix.

Custom mappings replace the automatic targets for that fader. **Automatic**
followed by **Apply** restores the defaults. Mappings are saved on the
tracks in the project. An inactive fader needs an eligible, unheld target.

## Exporting

**≡ → Export WAV** writes the selected pattern or the whole song as a 16-bit
44.1 kHz stereo WAV. A pattern export loops seamlessly by default: the
effect tails from the previous pass are already sounding at the start. A song
export adds the tails at the end. Right-click a track name and choose
**Render this track to WAV** to export one track on its own. To keep a live
performance or a long Jam as you heard it, [record the set](#record-the-set).

### Export stems

Choose **≡ → Export WAV → Stems · selected pattern** or **Stems · full song**.
Choose a new folder name and a tail setting, then click **Export**. Closing
the export window cancels the batch. Existing folders are protected.

Import the numbered WAVs at the same start point in your DAW. Each file
is a stereo 44.1 kHz, 32-bit float recording of one track. All tracks
share the same pass, length and tail setting. Track effects, levels, pan,
mute, solo and song section overrides are included. A fully muted track
produces a silent file. The stems sum to the mix before master gain and
limiting. Use the regular WAV export for the mastered mix.

## Files and themes

Projects are `.gruvbox3` files with samples embedded. The file limit is
64 MiB. Storing a pattern with a sample embeds another copy of the WAV. A new groove is named
after its style, key and tempo. All file choices use one dialog with places,
bookmarks, recent files, previews and keyboard navigation (Tab, Alt+↑,
Ctrl+D to bookmark).

**≡ → Appearance…** is a gallery of 376 Base16 colour themes, all built in. Each
card is drawn in the theme's own colours. **Dark** and **Light** themes are kept
apart, and the window opens on the kind you use, so you never come across a
light theme unless you go to the light ones.

- Click a card, or move with the arrow keys, to preview it on the whole
  application. **Apply** or Enter keeps it; **Cancel** or Esc goes back.
- Type to search by name or author. The numbers on Dark and Light show how many
  match on each side.
- **Import theme…** adds a Base16 YAML file of your own.

On the command line: `--theme-list`, `--theme <id>`, `--theme-import <file>`,
and `--theme-download <name>` for a newer version of a theme from the
[Tinted Theming](https://github.com/tinted-theming/schemes) collection.

## Keyboard shortcuts

| Keys | Action |
|---|---|
| F1 | Open or close the help |
| Space | Play / stop |
| 1–8, Alt+1–8 | Pattern in the bank shown; show bank A–H |
| ← → ↑ ↓ | Move between steps and tracks |
| Enter, Delete | Toggle step, clear step |
| A, L, `,` `.` | Accent, slide, velocity down / up |
| [ ] | Previous / next 16-step page |
| G, R | Fit groove, randomise sound |
| H, M, S | Hold, mute, solo the track |
| K | Lock mode: controls write step locks |
| Ctrl+R | Randomise all (Ctrl+Shift+R drums only, Ctrl+Alt+R synths only) |
| Ctrl+J | Start or end a Live mix |
| Ctrl+G, J, Ctrl+H | Grow into a track, Jam, groove history |
| D, B, N | Thin out, build up, make one Jam change |
| U, I, O, P, X in Perform | Strip, Build, Rise, Break, Drop |
| Hold Q, W, E, T, Y in Perform | Stutter, beat repeat, dub echo, filter sweep, tape stop |
| Hold Z, C, V in Perform | Low cut, loop roll, echo out |
| Hold Q–I, A–K in Sampler | Pads 1–8 and 9–16 of the bank shown |
| Hold Z, X, C, V in Sampler | Reverse, half speed, freeze, scramble |
| L in Sampler | Record pads into the pattern |
| Ctrl+Shift+G | Grab the last bars you heard as a sampler track |
| F | Queue a drum fill (while playing) |
| Ctrl+C / Ctrl+V | Copy / paste a step (Ctrl+Shift for the whole pattern) |
| Ctrl+D | Duplicate the groove to an empty slot |
| Ctrl+Shift+P | Store the pattern's state |
| Ctrl+Z, Ctrl+Shift+Z or Ctrl+Y | Undo, redo |
| Ctrl+Tab | Next editor tab |
| Esc | Close a drawer or card, then leave lock mode |
| Ctrl+N, Ctrl+S, Ctrl+Shift+S | New groove, save, save as |

## What's new

**3.0.0-alpha.101** says at the top of Perform, in plain words, what you are hearing.

**3.0.0-alpha.100** has a [Pace](#live-mix) menu at the top of Perform: Lively, Relaxed
or Background.

**3.0.0-alpha.99** starts new users with settings that suit a Live mix, and the
**Perform** tab shows green while one plays.

**3.0.0-alpha.98** has [Live mix](#live-mix) in green beside Play, and Keep lights
up when a new groove is worth a listen.

**3.0.0-alpha.97** has a [Live mix](#live-mix) button: one press for an endless mix.

**3.0.0-alpha.96** keeps Space and the other shortcuts working after you click a
slider, menu or tick box.

**3.0.0-alpha.95** has built-in help: press [F1](#quick-start).

**3.0.0-alpha.94** makes the ready-made program run on older distributions
(see [Getting it](#getting-it)).

**3.0.0-alpha.93** has 376 colour themes built in, in a
[gallery](#files-and-themes) that keeps dark and light ones apart.

**3.0.0-alpha.92** puts groove history in date order, newest first.

**3.0.0-alpha.91** uses a vocal line as a [hook](#drop-in-vocals) now and then:
teased before a mix, said across it and called back after it.

**3.0.0-alpha.90** can hold a groove for longer: Jam changes something every 4 to
64 bars, and a Conductor move can take 32.

**3.0.0-alpha.89** can [mix in four ways](#vary-the-mixes) instead of one, and
keeps the toms it chooses low.

**3.0.0-alpha.88** shows [what is cued and what is running](#see-what-is-cued):
buttons pulse on the beat until their move begins, then light up, whether you
pressed them or Auto did.

**3.0.0-alpha.87** makes [vocals](#drop-in-vocals) quieter and part of the music:
short lines are answered or come closer, long ones are spoken in time, and you
can choose which folders they come from.

**3.0.0-alpha.84** can [drop in vocals](#drop-in-vocals): put spoken lines in a
folder and Jam says one now and then, with a different effect each time.

**3.0.0-alpha.81** adds [a DJ's touches](#let-a-djs-touch-in): the bass drops
out and comes back on the beat, filters ride up, the last beat echoes away. By
itself, or by hand on three new pads.

**3.0.0-alpha.80** can [record the set](#record-the-set): everything you hear,
for as long as you like, with a track list beside it.

**3.0.0-alpha.79** makes [mixes](#mix-into-other-grooves) smoother: parts fade
in and out like records on a DJ's mixer, and the tempo holds still.

**3.0.0-alpha.78** lets Jam [mix into other grooves](#mix-into-other-grooves):
your saved projects, your favourites, or new ones it marks so you can keep them.

**3.0.0-alpha.77** gives each [Auto](#let-the-faders-move) a pace from ×1 to
×4, for anything from a slow drift to a restless groove.

**3.0.0-alpha.76** lets a Jam [return to its theme](#return-to-the-theme): the
original tune comes back now and then, first the synths, then the drums.

**3.0.0-alpha.75** adds [Auto](#let-the-faders-move) to the live macros and
the Conductor, so a Jam left running keeps moving by itself.

**3.0.0-alpha.74** gives [vocals rests](#give-vocals-a-rest), so a loop with
words does not wear out. Files such as `vox_somename.wav` are tagged for you.

**3.0.0-alpha.73** balances new grooves: each part is trimmed towards its
usual place in the mix, and toms no longer sit level with the kick.

**3.0.0-alpha.72** makes Jam smoother: new sounds match the loudness of the
old ones, stay closer to them, and no longer throw toms into another register.
**Randomise sound** matches loudness too.

**3.0.0-alpha.71** adds **Save WAV…** to the Sampler tab, to keep a trimmed
or edited sample as a file.

**3.0.0-alpha.70** builds out [the sampler](#using-the-sampler): a new tab
with a sample editor, slicing, tempo sync, live pads, and Grab to turn what
you just heard into a playable loop.

**3.0.0-alpha.69** adds Pan on every track, Volume on drums and sampler,
and more synth LFO destinations.

**3.0.0-alpha.68** adds the **Envelope** LFO target to Dual and SH-101.

**3.0.0-alpha.67** refreshes the selected track’s FX with every **Randomise sound**.

**3.0.0-alpha.66** adds [Conductor](#conduct-a-build-and-drop) and
[stem export](#export-stems). Randomise lineup is now one click away
on the top bar. See [CHANGELOG.md](CHANGELOG.md) for earlier releases.

## Support

If Gruvbox gives you a groove worth keeping, you can buy me a coffee at
[ko-fi.com/subbaan](https://ko-fi.com/subbaan). The link is also in the app,
under **≡ ▸ Support on Ko-fi…** and **≡ ▸ About Gruvbox…**.

## Development

How the code is laid out, the real-time audio rules, testing and releasing
are in [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md).

## Licence

MIT. See [LICENSE](LICENSE).

The colour themes come from
[Tinted Theming](https://github.com/tinted-theming/schemes) (MIT). Their licence
and authors are listed in
[theme/collection/schemes.txt](theme/collection/schemes.txt).
