# Changelog

Entries start at 3.0.0-alpha.54. Earlier changes are in the git history and
the session logs in the `*_PLAN.md` files.

## 3.0.0-alpha.102

- The line at the top of Perform no longer says "in in" before a Drop, and no longer
  announces a bass dip, bass kill or filter ride that then makes way for the Conductor.

## 3.0.0-alpha.101

- **Perform says what is happening, in plain words.** The line beside Pace follows the
  music: "Hold FX has taken the bass out. It all comes back in 8 beats", "Mix: blending
  into a new groove", or "This new groove is saved nowhere yet. If you like it, press
  ☆ Keep above". Each sentence names the part of Perform it is about, so you learn what
  they do by hearing them work.

## 3.0.0-alpha.100

- **Pace**, at the top of Perform, sets how much happens in one choice: **Lively** (a
  change every 16 bars and a new groove every 64), **Relaxed** (32 and 128) or
  **Background** (64 and 128). The menus beside Jam and Mix still set them one by one,
  and then Pace says custom.
- **The first new groove of a Live mix comes after 32 bars**, about a minute, for
  anyone who has left Mix at off. If you have set up Mix, it keeps your timing.
- New users start at Lively. Settings you already have stay.

## 3.0.0-alpha.99

- **Live mix leads you to Perform.** The Perform tab has the same note icon as the
  Live mix button, and it is green while a Live mix plays. Until you have opened
  Perform once, it pulses gently.
- **New users start with settings that suit a Live mix**: Jam every 64 bars, a varied
  mix every 128, the theme back every 24 changes, and Auto on for the Conductor (×4),
  Hold FX (×4), Live macros (×3) and vocals (×4, loud). Mix itself still starts at off,
  so Jam alone does not replace a groove you are working on; Live mix switches it on.
  **If you have run Jam before, your own settings stay.**
- Auto beside Vocals no longer puts a message in the status line when there are no
  vocal files. The Vocals row says so instead.

## 3.0.0-alpha.98

- **Live mix sits beside Play, in green**: outlined while it is off and filled while
  it is on. Yellow still means playing or selected.
- **Keep lights up green for a new groove**, one that a mix brought in and that is
  saved nowhere. It goes plain once you keep or save it, and stays plain for
  grooves you already have.
- Track, Patterns and Save as… have icons, so they are quicker to find.
- To make room, the logo is smaller, the pattern bank menu has lost its label and the
  Swing slider is a little shorter. Nothing in the top row moves any more when you
  press Play or change the swing.

## 3.0.0-alpha.97

- **Live mix.** One button above the tabs, on every tab, plays an endless mix: it
  starts playback and Jam, and mixes into other grooves. **Ctrl+J** does the same.
  Press it again to stop. Space pauses, and **J** ends the mix but keeps the groove
  playing.
- If Mix was off, it uses a setup that suits (both, varied, and Auto for the
  Conductor, Hold FX and Live macros) and puts yours back afterwards. If you have
  set up Mix yourself, it uses that.

## 3.0.0-alpha.96

- **Shortcuts work straight after you use a control.** A slider, menu or tick box
  that you clicked kept the keyboard, so Space did not play, or changed the box
  back, until you clicked something else. Now they keep only the arrow keys they
  use. Enter in the BPM box, or in another number or name field, gives the
  keyboard back too.
- F1 and Esc also work after a click on a control in a card.

## 3.0.0-alpha.95

- **Help on F1.** A window with a page for each part of the app, a search and a
  list of every shortcut. It starts with the first steps and the things you might
  not expect, such as the endless mix, and opens at the page for the tab you are
  on. It is also in the ≡ menu and behind the **?** in the top bar, which used to
  show one long list. It can stay open while you play.
- Long **?** explanations scroll. The end of the one about mixes was cut off.

## 3.0.0-alpha.94

- **The ready-made Linux program runs on older distributions**, with glibc 2.28 or
  newer. Before, it only started on systems about as new as the one it was built
  on. It has been tested on Debian 10, Ubuntu 22.04 and AlmaLinux 9.
- Releases come with the licences of the libraries, fonts and themes inside the
  program (`THIRD_PARTY_LICENSES.txt`).

## 3.0.0-alpha.93

- **A new theme selector.** Appearance is now a gallery of cards, each drawn in
  its own colours, with a search field. Dark and light themes are kept apart, and
  the window opens on the kind in use. The arrow keys preview, Enter applies and
  Esc cancels.
- **All 374 Tinted Theming Base16 themes are built in**, beside Gruvbox's own two.
  The Download themes window is gone. A theme you downloaded or imported before is
  still there, and is used instead of the built-in one of the same name.
- One broken theme file no longer hides all the other themes.

## 3.0.0-alpha.92

- **Groove history is in date order**, newest first. A groove that a mix brought
  in was listed under Recent with the date it was made; it now has the time you
  heard it. Favourites were in the order you starred them and are now sorted by
  the date shown.
- Entries from before today show the time as well as the date, and those from
  another year show the year.

## 3.0.0-alpha.91

- **Vocal hooks.** Now and then, Auto vocals use one line three times to tie the
  music together: its first word is teased in the old groove, the line is said
  across a mix and ends as the new bass lands, and its last words come back once
  in the new groove. Without mixes it leads up to a return of Jam's theme, or to a
  phrase. The **Hooks** button beside Folders… turns them off.
- The status line and a recorded set's track list say which part of a hook it is.

## 3.0.0-alpha.90

- **Longer lengths.** Jam can make a change every 32 or 64 bars, and a Conductor
  move can take 32.
- At those lengths DJ touches and vocals also come at the start of a 16-bar
  phrase, so they are as frequent as before. A change that a Conductor move holds
  up is made soon after the Drop, and a mix counts as a change.

## 3.0.0-alpha.89

- **Varied mixes.** A new **Mix style** menu under the Mix row in Perform: with
  **varied**, a mix is a blend, a bass-kill blend, an echo-out cut or a breakdown
  mix, never the same twice running. It starts at **blends only**, which mixes as
  before.
- The status line and the track list of a recorded set say which kind each mix is.
  Low cut and Echo out light up when a mix uses them.
- **Toms stay low.** New grooves, Randomise and drum fills no longer give a tom a
  root pitch of 150 Hz or more: a higher sound is moved down by an octave. The
  pitch you set yourself, the built-in sounds you choose and saved grooves are
  left alone.
- Drum fills with toms always fall by the same distance. High toms used to run
  into the limit and stay on one note.

## 3.0.0-alpha.88

- **Buttons show what is cued and what is running.** One that waits for its bar
  has an outline that pulses softly on the beat. Once its move begins it is
  solid. This goes for the Conductor's moves, mute pads, Hold FX, Jam's moves,
  Return now, Mix now, fills and variations, vocals' Drop one and the pattern
  pads at the top.
- **You can watch Auto play.** The pad or button for each of its moves pulses
  for the bar before and is lit while it runs. A bass dip, a bass kill and a
  filter ride show on Low cut. The gap has no pad.
- Moves that are over at once, such as Thin out or Drop, stay lit for half a bar.
- Both Drop buttons now show the same.
- Pressing Mix now during a mix says that one is under way. It used to be greyed
  out.

## 3.0.0-alpha.87

- **Vocals are quieter.** Medium is now what soft was, and soft and loud have
  moved down with it. The setting starts at medium again.
- **Short lines no longer come from nowhere and vanish.** Something swells into
  each one and its last word echoes away. At a change, most are answered twice,
  each time from further away. Before a Drop they come closer instead.
- **Longer lines**, up to 30 seconds instead of 12. A line with pauses is spoken
  a sentence at a time, each starting on a downbeat.
- **Folders…** on the Vocals rows chooses which folders in `samples/vox` lines come
  from. Each gets an equal turn, however many files are in it.
- After a mix, the tempo waits for a line to finish before it moves on.

## 3.0.0-alpha.86

- **☆ Keep saves the groove as you hear it**, with Jam's changes, the moving
  faders and the tempo that is playing. After a mix it used to save the groove
  as it came in. That version is still in Groove history.
- After a change, ★ Kept goes back to ☆ Keep, so you can keep several versions.
  They are named after the groove, with "jammed" at the end.
- A mix never picks a kept version of the groove that is playing.

## 3.0.0-alpha.85

- **☆ Keep and Save as… no longer come and go.** They were only there while a
  new groove from a mix played, and moved sideways with the step pages. They are
  now always there, in one place beside Patterns.
- Keep works on any groove, and says ★ Kept when it is in your favourites.
- Keep is for the groove you hear. In the first half of a mix it used to take
  the one coming in. The line beside it now names the old groove until the bass
  changes too.
- A second click on Keep no longer takes the groove out of your favourites.
  Groove history does that.
- Saving early in a mix no longer marks the groove coming in as saved.

## 3.0.0-alpha.84

- **Vocals** in Perform drops a spoken line over the music now and then. Put
  short WAVs in `~/Music/gruvbox/samples/vox` and turn on Auto beside it, with
  Jam on. Off to begin with.
- Seven treatments, never the same one twice running: close, dub echo, radio,
  deep, far away, chopped and swell.
- Lines lead up to a Jam change, a Drop or the change of bass in a mix, or speak
  into the silence of a DJ touch. They belong to no track, so a mix does not cut
  them off.
- A pace from ×1 to ×4, three volumes set against the groove that is playing,
  and **Drop one** to say a line at the next bar.
- A recorded set's track list names each line and its effect.

## 3.0.0-alpha.83

- **Audio now goes in your music folder**, in `~/Music/gruvbox`: samples,
  recordings, trimmed samples, recorded sets, exported WAVs and stems. Exports
  used to land among the projects. The music folder is found by its own name on
  systems in other languages.
- Projects, sounds, themes and settings stay where they were. So does audio you
  already have: move it yourself if you like. Projects hold their own samples,
  so nothing in them breaks. The file dialog lists both places.

## 3.0.0-alpha.82

- Fixed: **Hold FX did nothing while a side panel was open**, such as Groove
  history. The pads and their keys now work beside any panel.
- Fixed: the Perform keys did nothing after a menu or a fader was used, until
  something else was clicked.
- Holding a pad while playback is stopped now says why nothing is heard.

## 3.0.0-alpha.81

- **DJ touches.** The new **Auto** button under Hold FX takes the bass out and
  brings it back, rides a filter up, echoes out the last beat, rolls a loop or
  leaves a beat of silence, while Jam is on. Each ends on the downbeat of a Jam
  change or an automatic Drop. How bold they are follows Jam's amount, and
  ×1 to ×4 sets how frequent. It is off to begin with.
- Three new Hold FX pads: **Low cut** [Z], **Loop roll** [C] and **Echo out**
  [V].
- Touches appear in the track list of a recorded set.

## 3.0.0-alpha.80

- **● Record set** in Perform and in the ≡ menu records everything you hear to a
  WAV, live effects and mixes included, for as long as you like. It leaves out
  the time playback is stopped.
- A track list beside the file gives the time of each groove, mix, Conductor
  move and Jam change.
- The file can be played even after a crash. A full disk ends the recording and
  keeps what fitted. Past the length a WAV can have, it carries on in a second
  file.
- New recordings go in a `sets` folder beside your projects.
- Fixed: when a mix changed the number of mute pads, the rows below them could
  overlap or leave a gap.

## 3.0.0-alpha.79

- **Mixes are smoother.** Parts now fade in and out over several bars, where
  they used to switch on and off. The old groove's synths close their filters
  before the change of bass, and the new bass opens up after it.
- **The tempo no longer moves during a mix.** The new groove plays at the tempo
  of the old one. Afterwards the tempo creeps to its own by half a BPM every 8
  bars. The BPM box shows the tempo that is playing.
- If the keys go together, one of the new melodies comes in under the old
  groove, before the bass changes.
- The drum fill in a mix is a snare, clap and tom roll only, and melodies no
  longer jump back to their start for it.
- Grooves near the tempo playing are preferred for the next mix.

## 3.0.0-alpha.78

- **Jam can mix into other grooves.** The new **Mix** row in the Jam panel moves
  on to another groove every 64, 128 or 256 bars: one you saved, a ★ favourite,
  a new one, or saved and new in turn. It keeps to a similar style, tempo and
  loudness, or any style if you like. It is off to begin with.
- A mix takes 16 bars. Hats change first, then the snare or clap. After a drum
  fill the kick, bass and key change together, and the other synths come last.
  The tempo glides across. One undo takes it all back.
- **New grooves are marked NEW** in the line above the tabs, with **☆ Keep** and
  **Save as…** beside them.
- **Mix now** starts one within four bars, also with Jam off.
- Held tracks and your other pattern pads stay as they are.
- Tracks added while a pattern plays now start in step with the others. They
  used to start from their first step at once, off the beat.
- Echoes in time with the tempo no longer click when the tempo changes.
- **Keep last** works after tracks were added or removed. It offers the bars
  since then, where it used to refuse.

## 3.0.0-alpha.77

- **Auto has a pace, from ×1 to ×4**, in a menu beside each Auto button. On
  Live macros, ×2 to ×4 make the glides that many times quicker, move more
  faders at once and send them further. On the Conductor, moves come more
  often, and ×3 and ×4 take half as long over each. ×1 is how it was.
- The automatic Conductor always lets Jam make a change between two moves.

## 3.0.0-alpha.76

- **Jam can return to its theme.** The new **Theme** row in the Jam panel
  brings back the groove Jam started from every 6, 12 or 24 changes: the synth
  lines first, the drum patterns at the change after. Then Jam varies them
  again. It is off to begin with and remembered between runs.
- Only the notes return. Sounds, effects and faders stay where Jam has taken
  them, and a part that would now stand out is turned down. Held tracks and
  parts you muted stay as they are.
- **Return now** does it at the next bar, also after Jam is switched off.
  **Set theme** makes the groove as it is now the one to return to.
- Notes you edit during a Jam join the theme. Undoing the edit takes them out.

## 3.0.0-alpha.75

- **Faders that move by themselves.** Press **Auto** beside **Live macros** in
  Perform and, while Jam is on, two or three faders at a time glide somewhere
  new over 8 to 16 bars. They follow Jam as it builds and releases, and go
  further on Evolving and Wild. Held tracks stay as they are.
- The movement sits on top of your sounds. Undo and Save ignore it, and
  **Keep last** records it. Drag a fader to take it over without a jump. To
  leave a fader out, click its name and clear **Moves with Auto**.
- **A Conductor that plays itself.** Its own **Auto** button makes a Build,
  Rise, Break or Strip now and then, holds it for a few bars and drops back to
  the groove. Gentle never takes the kick out. Cue a move yourself and Auto
  leaves it to you.
- Both are off to begin with. How you set up Jam is now remembered between
  runs: both Autos, the amount and how often it changes.
- Lit buttons stay readable under the pointer. **Stop**, **Jam** and other
  highlighted buttons used to turn dark with dark text, as if switched off.

## 3.0.0-alpha.74

- **Vocals take rests.** Tick **Vocal** on a sampler track and, in Pattern
  mode, it plays for about 4 bars, rests for 4 to 12, and comes back a little
  different: the first half only, its last beat chopped, or its last words
  echoing into the rest. Steps are not changed, and tracks without the tick
  play exactly as before.
- A button beside the tick box shows how long the vocal sings or rests, and
  brings it in early. The Steps grid and the Perform pads show rests too.
  Unmuting starts a fresh phrase, and Solo turns rests off.
- **Tagged for you.** A WAV with vox, vocal, voice or acapella in its name,
  such as `vox_somename.wav`, is ticked when you load it. Your own choice is
  remembered for that audio, even under another file name. Samples in projects
  you already have are not ticked.
- Songs and exports play the vocal as arranged. Capturing a Jam to Song keeps
  the rests as mutes, and Grow into a track saves tagged vocals for the drops.

## 3.0.0-alpha.73

- **New grooves are balanced.** Each part of a new groove is measured, and one
  that comes out much louder or quieter than such a part usually is gets
  trimmed towards its usual place. The same kind of part could differ by 20 dB
  or more between grooves. Toms now sit under the kick instead of level with it.
- This covers New groove, the groove at launch, Randomise all, drums, synths
  and lineup, and **+ Track**. Faders do not move, and one you have moved still
  counts. Held tracks are left alone.

## 3.0.0-alpha.72

- **Jam changes keep their place in the mix.** A new drum sound is now matched
  to the loudness of the one it replaces; before, it could be up to 16 dB
  louder. New phrases, patterns and control nudges that would make a part jump
  out are redone or turned down, and a part that comes in stays under the kick.
- **Jam drum sounds fit better.** They come from the sounds most like the
  current one. **Evolving** moves part of the way there and keeps the effects;
  **Wild** takes the whole sound. Toms keep their pitch, which could leap by
  two octaves before.
- **Randomise sound** also keeps the track as loud as it was.
- The matching is a trim behind the fader, so your faders stay where you put
  them. It is saved with the project, and a preset clears it.

## 3.0.0-alpha.71

- **Save WAV…** on the Sampler tab writes the part between Start and End to a
  new file, with its direction, gain and fades. It keeps the sample's rate and
  bit depth, and turns the file down if the gain would make it clip.

## 3.0.0-alpha.70

- New **Sampler** tab: a zoomable waveform editor above 16 pads.
- **Editing**: crop, cut, silence, double, reverse, normalise, fades and mono
  on the part between Start and End, with zero-crossing snap. Halve, double
  or move the region. Every edit undoes and leaves the WAV on disk alone.
- **Slices**: cut at hits or into 4 to 64 equal parts, then drag, add or
  remove markers. Each slice has a pad and a note. **To pattern** writes them
  as steps and **Chop** (also a generator) rearranges them.
- **Tempo sync**: loops follow the groove by repitching or by stretching at
  the same pitch. The groove can also take the loop's tempo.
- **Live**: pads on the mouse or keyboard with quantise, roll and recording;
  held reverse, half speed, freeze and scramble; a lower-latency setting.
- **Grab** turns the last 1, 2 or 4 bars you heard into a sliced sampler
  track (Ctrl+Shift+G). **Resample** renders a track or the pattern to a loop.
- New sampler controls: filter, resonance, decay, release, start offset,
  repeats, slice shift, scramble, gated loop, loop start and loop fade. Most
  can be locked per step, including reverse. The sampler gains five LFO
  destinations and five macro targets. All are off by default, so existing
  projects sound the same.
- WAV files can be dropped on the window.
- The oldest undo steps are now dropped once the sample audio they hold passes
  512 MiB.

## 3.0.0-alpha.69

- Both LFOs can pan any track after effects. Drums and the sampler gain
  pre-FX Volume modulation. This also opens the sampler’s LFO tab.
- The 303, Dual and SH-101 gain Decay, Accent amount and Noise level.
  The 303 also gains Drive. Dual and SH-101 add Attack and Release, with
  separate amp and filter envelope times on Dual.

## 3.0.0-alpha.68

- Both track LFOs on Dual and SH-101 can now modulate filter envelope
  amount with **Envelope**. Existing LFO assignments stay the same.

## 3.0.0-alpha.67

- **Randomise sound** (R) now replaces the selected track’s effects with the new
  sound’s pedals or clears them for dry sounds and independent rolls.

## 3.0.0-alpha.66

- **Conductor** in Perform adds Strip, Build, Rise, Break and Drop.
  Cue moves over 1, 4, 8 or 16 bars or take over with Energy, Density,
  Tension and Evolution. Keep last captures the result into Song.
  The former Energy macro is now called Percussion. Its mappings are unchanged.
- **Export WAV** can write aligned 32-bit float stems for every track of
  a pattern or song. Track effects and mix settings carry through to each
  file. The stems bypass master processing.
- **Randomise lineup** is the main toolbar action. Randomise all stays
  in the dropdown and on Ctrl+R. Step page buttons now stay inside the
  grid when a reroll produces a longer pattern.

## 3.0.0-alpha.65

- **Perform** fills the editor width and shows bar and beat position,
  a countdown to queued changes and a master output meter.
- **Mute pads** can switch immediately or on a beat, bar or four-bar
  boundary. **X** brings back unheld parts dropped by Jam.
- **Hold FX** adds stutter, beat repeat, dub echo, filter sweep and tape
  stop to live playback. Releasing a gesture returns to the running mix.
- **Eight macros** support multiple destinations with signed depths.
  Projects store custom mappings on individual tracks.
- Fixed the buffered playhead and performance cue source for banks B–H.
  The playback label now shows pad names such as B3.

## 3.0.0-alpha.64

- **Perform** adds manual Jam changes (D, B and N) with downbeat timing,
  a visible countdown and three relative macros. Hold protects a track.
- **Keep last** appends up to 16 completed bars of Pattern playback to
  Song. Repeated bars reuse pads and mute changes become section mutes.
- **Generation settings** select a style and length and keep tempo, swing
  or key across rerolls. The grid shows synth roles, style and key.
  Synths only includes the Dual and SH-101.
- **History** can open the original lineup in a fresh project. New snapshots
  include the live mix. Failed favourite reads and writes leave the list intact.
- Edits that increase embedded sample data now check the project save limit
  before committing the change.

## 3.0.0-alpha.63

- **Randomise lineup** generates a new instrument set for the selected
  pattern, including multiple Dual synths. It preserves held tracks,
  samplers, tracks edited in other patterns, and song mute references.
- **Grow into a track** now writes 14 sections with layered builds, two
  differently mixed risers, drops, a rebuild and a stripped outro. Riser
  lengths follow the finest active grid so the roll, filter sweeps and
  pre-drop gap line up across tracks.

## 3.0.0-alpha.62

**The Dual synth and the SH-101 now do different jobs.**

- **Dual synth, new controls** (all off by default, so existing sounds and
  projects are unchanged):
  - **Oscillator 1 level**, so you can hear oscillator 2 alone.
  - **Oscillator 2 sync**: oscillator 2 restarts with oscillator 1. Raise its
    interval, or **Osc 2 sweep** (the filter envelope bends its pitch up to
    two octaves), for the tearing sync lead.
  - **FM amount**: oscillator 2 bends oscillator 1's phase. Sines give bells
    and knocking basses.
  - **Ring mod**: the two oscillators multiplied, for metallic tones.
  - **Unison**: two detuned copies of oscillator 1, up to 25 cents either
    side.
  - New LFO targets: **Oscillator 2 pitch**, **FM amount** and **Ring mod**.
  - They are in the Sound tab's new **Sync, FM and ring mod** section
    (unison and oscillator 1 level are under Oscillators).
- **Nine new Dual sounds:** Sync lead, Sync sweep, FM bell, FM bass, Ring
  clang, Unison lead, Fifth stab, Octave stab and Minor stack. Randomise
  sound now sometimes turns on sync, FM, ring mod or unison.
- **New generators:** **Lead** (a slow melody of held notes that slide into
  each other) and **Stabs** (short offbeat hits on each bar's chord root) on
  the Dual; **Arp** (the bar's chord, up, down or shuffled) and **Sequence**
  (a short figure of 3–8 notes that cycles across the bar line) on the
  SH-101.
- **In grooves**, the SH-101 now plays arpeggios, sequences and basslines,
  and no longer copies the Dual's parts. The Dual plays held melodies (a new
  role), interval stabs, pads, counter lines and layers. Projects that
  already give an SH-101 a Dual role keep working as before.
- **Fix:** when a groove or Randomise sound varied a Dual or SH-101 sound, an
  envelope time could jump by a large share of its whole range. A 0.1 s
  decay often ended up as a 2 ms click, and an attack could grow by a quarter
  of a second. Envelope times now vary by a ratio (about ±27%).
- The README is now a user guide. Developer notes moved to
  `docs/DEVELOPMENT.md` and the legacy terminal UI's keys to `docs/TUI.md`.
- The app ID is now `io.github.subbaan.gruvbox`. Gruvbox keeps nothing under
  the app ID, so no settings move.

## 3.0.0-alpha.61

- Pattern exports can wrap the effect tail onto the start (**Effect tail:
  Loop**, now the default for patterns and single-track pattern renders).
  The file is exactly one loop long and loops seamlessly: the loop plays
  silently first so reverb and delay from the previous pass are already in
  its start. Song exports keep **Add tail at end**; **No tail** is a choice
  for both.

## 3.0.0-alpha.60

- The track menu's render item now says it renders that track alone:
  **Render this track to WAV ▸ <track> only · selected pattern… / full
  song…**, and the export window says the other tracks are left out.

## 3.0.0-alpha.59

- The save dialog selects the file name without its extension, so typing
  replaces the name and keeps `.gruvbox3`.
- A groove with no file yet is named after its style, key and tempo (for
  example `acid-a-minor-128bpm.gruvbox3`) instead of `untitled.gruvbox3`.
  WAV exports use the same name.
- After Randomise, Grow into a track, Jam or a groove history restore,
  Ctrl+S asks before overwriting the file you saved before: Save as new…,
  Overwrite or Cancel.
- Right-click a track name → **Render to WAV** exports that track alone, for
  the selected pattern or the full song.
- The piano roll marks each quarter note (lit column, brighter step number,
  a line before it) and each bar (a stronger line).

## 3.0.0-alpha.58

- **SH-101**, a new mono synth track modelled on the Roland SH-101. Add it in
  **+ Track**.
  - **VCO and mixer:** one oscillator with a 16'/8'/4'/2' range switch.
    Saw, pulse, sub-oscillator and noise each have a level and play
    together. The sub is locked to the oscillator. **Pulse width mod** sets
    the width by hand, or lets the LFO or the envelope sweep it.
    **Pitch LFO** adds vibrato, up to a siren.
  - **VCF:** a 24 dB four-pole low-pass that self-oscillates at full
    resonance, with envelope, LFO and key-tracking amounts.
  - **Envelope and VCA:** one ADSR shapes the filter and the level. **Amp**
    follows the envelope or just the gate. **Envelope trigger:** Gate holds
    through slides, Gate + trigger restarts on every note, LFO repeats it
    while a note is held (trills).
  - **LFO** with triangle, square, random and noise waves; **portamento**
    Off, On or Auto (slide steps only); **accent** opens the filter.
  - Eleven sounds: 101 bass, Sub pressure, Acid 101, Rubber pluck, PWM lead,
    Squelch stab, Trill, Siren, Noise zap, Hollow organ and Sample and hold.
  - New grooves sometimes use an SH-101 in the Dual's place.

## 3.0.0-alpha.57

- **Answering the bass:** counter lines, stabs and second 303 lines play in
  the bass line's gaps instead of on top of it. A note that would start with
  a bass note moves a step later or earlier into a rest; a few shared hits
  stay, mostly on a bar's first beat. Pads still ring over the bass and
  layers still double it.

## 3.0.0-alpha.56

- **Fit groove:** each groove remembers its style and each synth its part in
  it (lead, bass, second line, pad, counter line, stabs or layer).
  **+ Track** sets a new track up the way the style would (loop length,
  sound, level, effects), and **G** writes a part that suits the groove.
  Anything that is not the bass sits at least an octave above it. Jam brings
  synths in, and rephrases them, in their role too.

## 3.0.0-alpha.55

- **≡ → New groove** (**Ctrl+N**) starts again with a fresh random groove,
  like launching the app. The fixed layouts moved to **≡ → New from
  template ▸**.

## 3.0.0-alpha.54

- **Master bus:** playback and WAV export go through +9 dB of make-up gain
  and a look-ahead limiter at -1 dBFS instead of a hard clip. Generated
  grooves come out about 9 dB louder without clipping. Exported loops still
  start on the downbeat.
- Example loops in the README.
