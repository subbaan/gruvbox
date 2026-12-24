# Track builder plan

Started 2026-11-06 at 3.0.0-alpha.41, after the sound variety work
(`SOUND_VARIETY_PLAN.md`). The user asked for all four follow-ups, with
"Grow into a track" as the priority: "it needs to work well".

Order: 1 Hold parts → 2 Grow into a track → 3 Jam mode → 4 Groove history.
Each step bumps the patch version (VERSION, config/config.go, README.md,
CLAUDE.md), builds `go build -o gruvbox`, passes `go test ./...`, and updates
the session log below.

## How playback works (facts the design relies on)

- A song section is `{Name, Pattern, Repeats (bars), Mutes}`. Each section
  start calls `switchPattern`, which resets voices, LFOs and the step counter,
  so every section starts at step 0 of its pattern.
- Patterns are at most 64 steps (4 bars at 1/16). Track lengths can differ.
- Step locks are applied on every step, active or not, and do not latch: the
  next step restores the track value. A lock on every step is a ramp.
- `Pattern.State` (stored sound) is used when that slot plays; a slot with no
  State follows the track's live sound. Selecting a slot with State recalls it.
- 8 pattern slots per project.

## 1. Hold parts (alpha.42) — done

- `Track.Hold bool` (`json:"hold,omitempty"`). An undoable edit, no audio.
- An **H** chip left of M/S in the grid name column, and a track menu item.
- `RandomiseGroove` skips held tracks (pattern and sound). If anything is
  held, BPM and swing are kept; if a held track plays notes (Acid, Dual), the
  key is kept so new lines fit. The status line lists what was held.
- `RandomiseGrooveParts(p, r, part)` rerolls only drums (+ sampler) or only
  the 303s/synths; the other group counts as held.
- UI: a ▾ button beside Randomise all with Randomise all / drums only / 303s
  only; the same three in the ≡ menu.

## 2. Grow into a track (alpha.43) — done

The original arrangement is recorded below. The alpha.63 session log covers
the current 14-section arrangement.

From the current pattern (the "peak"), fill the other 7 slots with related
patterns and lay out a song. One undoable edit; confirm first if any other slot
or the song already has content. Turns song mode on so Play plays the track.

Derived slots (source stays where it is; the others take the remaining slots
in song order):

| Slot | What changes |
|---|---|
| Intro | kick + closed hats only; others empty |
| Build | everything but snare/clap/crash; 303s with a steady low cutoff lock |
| Riser | 4 bars (tiled to 64 steps): cutoff ramp on every step (low → a bit above the peak), a snare roll getting denser (¼ → ⅛ → 1/16 → 1/16 rising), kick drops out on the last beat |
| Peak | the source, untouched |
| Fill | one bar: the source's last bar, with a drum fill on the last beat (toms if present, else snare) |
| Breakdown | no kick/snare/clap/toms/open hats; hats thinned to offbeats; only the lead synth, locked longer decay, lower cutoff, more echo/reverb mix; crash once per 4 bars |
| Peak 2 | source with a mutated synth line, locked extra accent sweep, drive and accent; a few ghost hats |
| Fill 2 | one bar of Peak 2 with the fill |

**No stored sounds (State) in derived slots.** Song mode calls
`FollowPattern`, which recalls a slot's State into the track; slots without
State then play whatever was recalled last. So every sound change is a step
lock on every step; derived slots copy the source's State only if it has one.
`TestFollowingAGrownSongKeepsTheSound` guards this.

Arrangement (Short ≈ 2 min / Full ≈ 4 min at 128 BPM; Full doubles the
lengths of Intro, Build, Peak, Breakdown, Peak 2, Outro):
Intro 8 · Build 8 · Riser 4 · Peak 15 + Fill 1 · Breakdown 8 · Riser 4 ·
Peak 2 15 + Fill 2 1 · Outro (Intro slot) 8.

Notes:
- The fill bar is taken from where the source would be at that bar
  (`(bars-1)*resolution % len`), so it lines up with 1/2/4-bar patterns.
- Riser bars = min(64, 4·resolution)/resolution.
- Locks are absolute values: after a big sound change, Grow again to rebase
  the build/riser/breakdown locks.
- Tests: arrangement validity, slot contents per role, ramps monotonic, fill
  alignment, riser length for odd resolutions, seed repeatability, drums-only
  and 303-only projects, undo. A WAV writer renders the whole track.

## 3. Jam mode (alpha.44) — done

An optional toggle while playing: every 8 bars (4 or 8) a gentle change
(mutate one part, drop/return a part, nudge a cutoff), applied as a normal
edit so undo history keeps every step. Off by default.

## 4. Groove history (alpha.45) — done

The last 20 Randomise results (seed + label + project snapshot of the slot)
in a strip/menu; star to keep favourites (saved in settings). Picking one
restores it as an undoable edit.

## 5. Varied mixes (alpha.89) — done

Step 4, the last, of the DJ plan the user approved on 2026-12-23. `PickMixStyle`
chooses a `MixStyle` and `PlanMix` prepares it; `groove/mix_style.go` holds the
timing, faders and weights. The Mix style menu starts at blends only.

- **Blend:** as before, to the last decimal of its measurements.
- **Bass-kill blend:** a `BassKill` touch for the 2 bars before the swap.
- **Echo-out cut:** lands on bar 5 of 8, with an `EchoOut` touch.
- **Breakdown mix:** kick out on bar 5, new melody and key on 9, kick and bass on 13.

## 6. Next ideas — not agreed yet

- **Ambient / deep minimal techno** as a style, which the user wants at some point:
  mellow, with long holds. Look at slower Auto fader glides (now 8 to 16 bars) too.
- **Keep last** still holds 16 bars. With Auto faders on every bar is unique, so
  64 bars would need 64 free pads and there are at most 63.

## Session log

- 2026-11-06: plan written.
- 2026-11-06, alpha.42: Hold parts done. `Track.Hold`, H chip (holdLeft 124),
  H key, track menu item; `RandomiseGrooveParts` + `GroovePart`
  (`AllParts`/`DrumParts`/`SynthParts`), `RerolledTracks`; ▾ menu beside
  Randomise all and a ≡ → Randomise submenu; Ctrl+Shift+R drums, Ctrl+Alt+R
  303s. Random draws happen in the same order as before, so unheld results
  are unchanged.
- 2026-11-06, alpha.43: Grow into a track done (`groove/grow.go`,
  `desktop/grow.go`). Song tab button, Patterns menu, Ctrl+G; card with
  Short/Full (remembered per run) naming replaced slots. Measured on
  renders (`GRUVBOX_GROW_WAVS`): >1 kHz energy climbs intro → build →
  riser, breakdown 5–12 dB down. Note: RenderWAV's tail (1 s in the test)
  shifts a bar grid computed from file length.
- 2026-11-06, alpha.44: Jam mode done. `Player.BarClock()` (render-side,
  bars since Play; `barsPlayed` counted in `advanceBar`, stored per block).
  `groove.Jam(p, r, *JamState)`: vary (two steps of one part; drum
  downbeats kept; synth notes move to neighbouring scale notes), drop/return
  (never the kick or the last synth; max 2 out; only returns its own drops),
  nudge (303 cutoff/resonance/decay/env within `jamRanges`, leaning to the
  middle). Desktop `desktop/jam.go`: Perform tab toggle + every 4/8/16,
  J key; moves land 1/8 bar early; skipped under a slider drag or open card.
- 2026-11-06, alpha.45: Groove history done. `groove/history.go`:
  `GrooveSnapshot` (tempo, swing, key, per-track pattern + sound; matched
  by kind in order), `CaptureGroove`, `RestoreGroove` (respects Hold like
  randomise), `Load/SaveFavourites` (atomic write).
  `desktop/history.go`: drawer "Groove history" (▾ menu, Ctrl+H) with
  Recent (20, this run, incl. the startup groove) and Favourites at
  `<data root>/favourite-grooves.json`, written only on star/unstar.
- All four features are done.
- 2026-11-07, alpha.46 (user: "the variations are a bit small … it doesn't
  evolve much"; startup should use the newer drums):
  - New grooves have ten tracks: `NewProject`'s six plus `ExtraKinds`
    (Clap, Rimshot, Tom, Crash), colours 6, 7, 2, 5. `NewProject` itself
    stays six. Each style has `extras` (play chance, level, recipe); a
    part that does not play keeps its sound and an empty pattern.
    `shapeDrumPart`: crash keeps only its first hit (plays from the start
    only in loops of 32+ steps); tom hits fall through the key per bar
    (notes 36–48). Randomise all uses the same recipes.
  - Jam: `JamState.Amount` (`JamGentle` = old behaviour, `JamEvolving`
    UI default, `JamWild`), `Moves` and `Rising()` (a 12-change wave: six
    building, six releasing). A change is 1 / 1–2 / 2–3 moves, each on a
    different track (`touched`). New moves: `jamRewrite` (another drum
    family, never the current one via `closestFamily`; kick only when
    Wild), `jamRephrase` (a new phrase in one bar or the end of bar 1,
    octave-matched by `registerShift`, locks kept), `jamBringIn` (silent
    tracks, building only unless Wild), `jamSwapSound` (drum bank sound),
    drum decay/tone and FX mix nudges. Drops mostly while releasing,
    returns while building. Crash is never varied (one hit per loop).
  - `GRUVBOX_JAM_WAVS=<dir> go test ./groove -run TestWriteJams` renders
    96 bars at each amount with a change log.
- 2026-11-07, alpha.47 (user: the extras were "the same ones each time …
  dual synth never gets placed"): layouts are drawn from the pool.
  `GrooveStyle.layout` (`layoutRecipe`: backbeat weights snare/clap/both,
  `dual` chance for the second voice, `optional` weights for Open Hat,
  Rimshot, Tom, Crash) and `GrooveStyle.dual` (recipes `dualCounter`,
  `dualStab`, `dualPad` (hold: notes ring to the next), `dualLayer`
  (action "Layer": `layerLead` doubles the first synth an octave down,
  min note 24)). `chooseLayout`: 303 lead, Kick, Closed Hat; second voice;
  backbeat; 2–4 optional (2 most often; crash only for 32+ steps); 1–2
  silent from the rest (spare synth at half weight). Tracks in
  `trackOrder`; synth colours 0, 1, then the first colour no drum uses.
  `partRecipe.level` sets Dual levels (.28–.36, measured 1–7 dB under the
  lead, like the second 303 at about −4 dB). Randomise all keeps the
  layout and uses `playChance` (clap/snare by backbeat weights when both
  exist, optional drums by weight) and the style's Dual recipes; layers
  are redone after every lead is written. `ExtraKinds` is gone.
  Grow fix: the falling tom fill clamped flat for high toms (pitch ≥ 190);
  the ramp is now clamped first and always falls.
- Possible follow-ups: Grow variants (another arrangement shape, an 8-bar
  breakdown riser), Jam moves that change pattern length or swing,
  naming/renaming favourites, a ride pattern family for the crash track.
- **2026-11-07 (alpha.51):** Pattern banks. Grow now writes the other seven pads of the source's bank (`GrowSlots`), and Variation wraps within the bank (`NextInBank`). See `PATTERN_BANKS_PLAN.md`.

- **Alpha.63:** The Randomise menu adds **Randomise lineup**. It replaces
  tracks exclusive to the current slot, with chances for additional synth
  voices including Duals in different roles. Held tracks, sampler tracks,
  tracks with edits elsewhere, and tracks referenced by song mute overrides
  are kept intact. Ctrl+R still rerolls within the existing lineup.
- **Alpha.63:** Grow uses the same seven pads for a 14-section song. Intro
  and Build introduce layers via section mutes, Rebuild and Riser 2 drop
  the kick when other parts are available, and Outro and Outro tail strip
  back to percussion. The source is the first drop. The second varies
  the synths and hats and adds a downbeat crash if one is available.
  Risers share a length of one to four bars within the 64-step limit of
  the finest audible grid and cut triggers together before each drop.
- **2026-12-19 (alpha.64)** Manual layer changes, downbeat publication, generation preferences and full lineup recall. See the development guide for the new Jam controls.
- **2026-12-20 (alpha.65)** Live mutes use beat deadlines. Drop returns only unheld Jam mutes. See docs/DEVELOPMENT.md for routing and capture boundaries.
- **2026-12-20 (alpha.66)** Conductor gestures run on downbeats and pause automatic Jam. Keep last records the bar transforms. Manual Jam and mute edits remain undoable.
- **2026-12-22 (alpha.72)** User: Jam changes were jarring, mostly loud (toms went high and stood above everything, a minimal kick became a tight loud one). Measured over 40 grooves: a sound swap was 6 dB or more louder one time in ten and 16 dB at worst; nudges and new phrases reached +12. Causes: `jamSwapSound` drew from the whole bank at the same fader, and kept a tom's `tune` but not its `pitch`.
  - Swaps now pick from the nearer half of the bank (`similarSounds`), go half way when Evolving (`morphSound`), and are loudness-matched. Steady moves (vary, nudge, rewrite, rephrase) are redone once, then trimmed, past `jamSteadyDB` (2 dB). `jamSeat` keeps a new part 6 dB under the kick.
  - Tests: `groove/loudness_test.go`.
- **2026-12-22 (alpha.73)** User: "balance new grooves the same way". `Balance` (`groove/loudness.go`) trims a new part only when it is more than 3 dB from its usual place (kick 1.5), so styles keep their character. Over 160 grooves before: SH-101 parts spanned 24 dB, hats 22, clap 21, the 303 lead 24; toms had a median 2 dB under the kick. The places are those medians, with toms moved to 8.5 dB under. It measures at the level the style gives, not the fader, so a fader the user moved still counts.
- **2026-12-22 (alpha.75)** User plays Jam as background music and asked for three things: sliders that move by themselves, an occasional return to the original groove, and mixing into saved grooves of a similar style. Agreed order: alpha.75 Auto faders and Conductor, alpha.76 return to theme (melody first, then drums), alpha.77 auto-mix (Save as projects, favourites and marked new grooves, 16 bars, bass and key swapped together).
  - Faders: `groove/drift.go`. Glides of 8 to 16 bars, two or three at once, leaning with `Rising()`. An overlay (`MacroValues.Over`) rather than edits, because eight edits a bar would flush the 64 undo steps in seconds. Drifting controls stay inside `jamRanges` and levels only dip.
  - Conductor: `PickGesture`, on 8-bar phrases, waiting up to three phrases for the wave to turn.
  - Measured over 40 grooves with every fader at its loudest: the mix rises 0.2 dB (median) and 1.3 dB at most on Evolving, 1.9 dB on Wild. One part alone can rise 4.8 dB (Evolving) or 6.5 dB (Wild), over at least 8 bars.
- **2026-12-22 (alpha.76)** Return to theme (`groove/theme.go`, `desktop/jam_theme.go`). User's choice: melody first, then drums at the next change. Notes only, so the jam's sounds carry on.
  - Returns do not advance `Moves`, so with 12 or 24 changes a return falls at the start of a build. A return with nothing to bring back is skipped and the change is used for a variation.
  - The theme lives in the undo history. Undoing a hand edit takes it out of the theme, and undoing a jam change leaves the theme alone.
  - Measured in three 160-bar jams: the mix moved 1 dB or less at each of the 9 returns. A return takes 20 to 90 ms to prepare, against 250 ms available at 120 BPM.
- **2026-12-22 (alpha.77)** User liked alpha.75 and .76 ("this is awesome so far") and asked for a more aggressive Auto, perhaps ×2 to ×4. Each Auto got a pace. It multiplies speed, not depth: travel is already 70% on Wild, so a multiplied depth would pin the faders at their ends. Furthest travel lifts the mix 2.4 dB at most (40 grooves). At ×4 the Conductor first starved Jam of its turns, so it now waits for a Jam change between moves.
- **2026-12-22 (alpha.78)** Auto-mix (`groove/mix.go`, `desktop/mix.go`, `desktop/mix_files.go`). User's choice: a mix of well-liked saved grooves (Save as projects and favourites) and new ones, with the new ones marked so they can be kept.
  - Old and new parts are separate tracks, so nothing is morphed and other pads cannot be harmed. Bass, kick, toms and key change on one downbeat; before that only untuned drums change.
  - Loudness: the whole new groove is shifted to within 1.5 dB of the old one, by trims. A groove keeps that much of its own level, or a chain of mixes would freeze at the first one's.
  - Measured bar by bar over 16 mixes: never more than 0.5 dB above the louder groove or 1.9 dB below the quieter one (`TestMixStaysLevelThroughout`).
  - `recent` puts off grooves played lately, and the one playing is never picked. New grooves sit at their style's usual tempo where the 10% allows, which pulls a long run back to normal tempos.
  - Found on the way: tracks added during playback started off the beat, synced echoes clicked on a tempo change, and Keep last refused after a lineup change. All fixed.
  - Follow-ups: bring in samplers from saved projects; mix from a chosen folder.
- **2026-12-23 (alpha.79)** User on alpha.78's mixes: "not as smooth as a real DJ and the one thing that is easy to notice is bpm changes". Agreed four steps, with a listen after each: alpha.79 smoother mixes, alpha.80 recording the set, alpha.81 DJ touches (bass kill and so on, sparingly, following Jam's amount), alpha.82 varied mixes. An energy curve over the whole set was offered and not chosen.
  - Causes: the whole tempo difference (up to 10%) glided across in 16 bars, parts swapped outright, and the fill sent every loop back to its first bar.
  - Tempo: steady in the mix, then half a BPM every 8 bars. `grabRing` forgets its bars at a tempo change, hence few steps and not a glide.
  - Fades: `groove/deck.go`. All of the old groove now leaves at the drop, as it has faded by then. Nearly every groove is a 303 lead that carries the low end plus one second part, so that second part is what comes in early (never a "layer", which doubles the lead an octave down).
  - Measured over 16 mixes: never more than 0.5 dB above the louder groove or 1.3 dB below the quieter one (alpha.78: 0.5 and 1.9).
- **2026-12-23 (alpha.80)** The user called alpha.79's mixes smooth and, ten minutes in, was "amazed". Step 2 of 4: record the set (`groove/set_recorder.go`, `desktop/set_recording.go`).
  - It records Render's output, not the sound card, so it is exact. The ring holds 24 s, as a sleeping disk can take ten to wake.
  - The track list is for pointing at a moment ("at 14:02 it jarred") as much as for names. It never replaces an older list, because the dialog only asks about the WAV.
  - An early end keeps its message on screen until it is closed: these recordings run with nobody there.
  - Next: alpha.81 DJ touches. Note each touch in the track list.
- **2026-12-23 (alpha.81)** Step 3 of 4: DJ touches (`groove/touch.go`, `desktop/touch.go`), as agreed: sparing, bolder with Jam's amount, ending on Jam's change or Auto's Drop.
  - A touch that is nearly due comes a little early if there is a Drop to land on. Otherwise a gap could follow two bars after a Drop that had nothing.
  - The roll plays at 0.75: a kick that comes more often made it 1.7 dB louder. No touch is now more than 1 dB louder than the plain mix in any beat.
  - Not measured by ear yet. If they are too rare or too frequent, change `TouchGap`; if a kind is unwelcome, its weights in `touchChoices`.
- **2026-12-23 (alpha.84)** Vocal drops (`groove/vox.go`, `desktop/vox.go`), the user's idea: voice samples from their own local AI tool, "sparingly added in here and there" and changed with effects. Their folder is `samples/vox` in the audio folder: 150 takes of 50 lines, 0.4 to 4.1 seconds, dry, mono, all with the same peak.
  - Each line is rendered with its effect on a goroutine, so Render only adds a finished buffer. It comes after the live bus (to speak into a touch's silence) and before Grab.
  - Levels are against `GrooveLoudness`, which is -26 to -22 LUFS in 12 random grooves: soft -8 LU, medium -4, loud 0. Chosen by reasoning, not by ear. If medium is wrong, change `VoxLevels`.
  - `effects.Reverb` damping shortens the whole tail and does not darken it, hence `voxRoom`.
  - Jam makes no changes during a mix, so lines there lead up to `MixSwap`.
- **2026-12-23 (alpha.87)** The user on the vocals: "a bit loud on anything other than soft", and so short that they "come from nowhere and are gone". They now sort takes into folders: `deadpan` (150 short) and `long` (20 lines of 6 to 11 seconds, two to five sentences each).
  - Levels are now -12, -8 and -5 LU, so medium is the old soft. The key in `jam.json` is new (`vocals_volume`), so an old setting does not end up quieter than the user chose.
  - What makes a random line belong is repetition and preparation, not the words: `VoxRecede` after a change, `VoxApproach` before a Drop, `VoxVerse` for lines with pauses. One in four short lines at a change is still said once.
  - Folders get equal turns. By file count, `long` would be heard once in nine.
  - Five of the 150 short takes have a real pause and become verses of two bars.
  - Not heard by the user yet: answer levels (-4 and -8 LU), and whether every short line should be answered this often.
- **2026-12-23 (alpha.88)** Cued and running states on the buttons, the user's idea; see `UI_REDESIGN_PLAN.md`. Their verdict: "Just right".
- **2026-12-23 (alpha.89)** Varied mixes, step 4 of 4, and lower toms.
  - A second part is mixed to sit well under the lead. Alone in a breakdown it left a hole of up to 24 dB, so `bareMelody` measures it and turns it up until the rest lands. Now at most 14 dB under the grooves (RMS, 12 mixes), 11 in a bass kill, and no style is more than 0.5 dB above them.
  - A cut keeps the mix open for 4 bars after it lands: ending there would let go of the faders and the echo an eighth of a bar early.
  - Toms: the user found a root pitch over 150 Hz too noticeable. Only pitches the app chooses are limited, by octaves so the sound keeps its character. Notes in a pattern can still take a tom up to an octave above its root. Saved grooves with high toms are left alone, so a mix can still bring one in.
- **2026-12-23** Verdicts: the DJ touches are "fantastic", with nothing out of place so far, and the long vocals are great; the user runs vocals at ×4. Leave both as they are.
- **2026-12-23 (alpha.90)** Jam every 32 or 64 bars and Conductor moves of 32, at the user's request (64 for the Conductor was too much: over a minute of snare roll in a Rise): with all that varies now, a groove can be held longer.
  - Touches and vocals landed only on Jam's changes and would have gone quiet, so from 32 bars they may also land on 16-bar phrases (`jamLanding`). At ×4 and 64 bars there are at least 5 of each in 200 bars.
  - Auto Conductor used to wait for a Jam change between moves, and a move wiped out a change that was due. From 32 bars the change is kept (`jam.owed`) and made at the next phrase after the Drop.
- **2026-12-23 (alpha.91)** Vocal hooks: the user's idea of using a sample a few times to tie things together after a mix or a new jam. The user agreed to the plan (tease, bridge, callback) before it was built.
  - Two in three mixes have one, once two other lines have been heard since the last. With everything on (vocals ×4, mixes every 64 bars): 2 hooks and 6 other lines in 520 bars. To change how often, see `hookRest` and the odds in `hookTick`.
  - The hook of a long line is the sentence nearest to 2 seconds. On the user's own takes the tease is 0.2 to 0.7 s and the hook 0.4 to 3.8 s; all of the 70 tried have room to come from afar in a blend. A cut is shorter, so a long one is said there only once.
  - Lines without a gap near the end are called back whole (21 of 50 short ones).
  - Not heard by the user yet.
- **2026-12-24 (alpha.92)** Groove history in date order, at the user's request. A mix's groove kept the date it was made, so `addRecent` now stamps when it was heard. Favourites are sorted only for display; the file keeps the order they were added.
- **2026-12-24** Verdicts: DJ touches "amazing", nothing to adjust; vocals "100x better" with the hooks; Jam every 64 bars gives a track time to breathe and leaves room for the Conductor, touches and live sliders. Leave all of these as they are. Hooks may become a little more frequent, but the user wants to listen longer before deciding: do not change `hookRest` or the odds in `hookTick` until they say so.
- **Where things stand (2026-12-24):** everything up to alpha.92 is pushed. The DJ plan is complete. No verdict yet on the varied mixes (alpha.89): ask before tuning. If a style is unwelcome or too frequent, change `mixWeights`. Section 6 has what may come next.
