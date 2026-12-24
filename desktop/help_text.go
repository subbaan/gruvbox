package desktop

// helpRow is one line of help: a key or a name, and what it does.
type helpRow struct{ name, text string }

// helpTopic is a titled group of rows. Topics of keys also make up the list
// under allShortcuts, so each key is written down once.
type helpTopic struct {
	title string
	intro string
	keys  bool
	rows  []helpRow
}

// helpSection is a page of the help window. tab names the editor tab that F1
// opens it from, if any.
type helpSection struct {
	title  string
	tab    string
	topics []helpTopic
}

const allShortcuts = "All shortcuts"

// helpSections is everything in the help window except allShortcuts. Keep it
// in step with UI.key, the shortcuts in UI.content and the table in README.md.
var helpSections = []helpSection{
	{title: "Start here", topics: []helpTopic{
		{title: "First steps", intro: "Gruvbox opens on a groove it has just made up. Press Space and it plays.", rows: []helpRow{
			{"Hear it", "Space plays and stops."},
			{"Get another", "Randomise lineup, in the top bar, picks new instruments and parts. Ctrl+R keeps the instruments and writes a new groove."},
			{"Protect a part", "Select a track and press H, or click the H beside its name. Randomising and Jam then leave it alone."},
			{"Change one part", "Select a track. G writes a new part that suits the groove. R finds a new sound."},
			{"Go back", "Ctrl+Z undoes anything. Ctrl+H lists the grooves you heard lately."},
			{"Keep it", "☆ Keep adds the groove to your favourites. Ctrl+S saves the whole project."},
		}},
		{title: "Things you might not expect", rows: []helpRow{
			{"An endless mix", "Press Live mix, the green button beside Play, and Gruvbox plays by itself for hours: it varies the groove, then mixes into new ones as a DJ would."},
			{"A whole track", "Ctrl+G grows the loop into a full arrangement, with an intro, a breakdown and two drops."},
			{"Sample yourself", "Ctrl+Shift+G takes the last bars you heard and puts them on pads, sliced and ready to play."},
			{"Record a set", "≡ → Record set… writes everything you hear to a WAV, for as long as you like, with a track list beside it."},
			{"Drop in a WAV", "Drag a WAV file onto the window to load it into a sampler."},
			{"Export stems", "≡ → Export WAV writes a loop, the whole song, or one file for each track."},
		}},
		{title: "Finding your way", rows: []helpRow{
			{"F1", "Opens this help at the page for the tab you are on. Press it again to close."},
			{"?", "The ? buttons explain the controls around them."},
		}},
	}},
	{title: "Steps and tracks", topics: []helpTopic{
		{title: "With the mouse", rows: []helpRow{
			{"Click a step", "Switches it on or off."},
			{"Right-click a step", "Selects it without changing it. Its settings are under Step on the right."},
			{"H, M and S", "Beside each track name: Hold, mute and solo. A held track is left alone by randomising and Jam."},
			{"Right-click a track", "Rename, duplicate, colour, move, render or remove it."},
		}},
		{title: "Tracks", keys: true, rows: []helpRow{
			{"↑  ↓", "Select a track"},
			{"H", "Hold: randomising and Jam leave the track alone"},
			{"M", "Mute"},
			{"S", "Solo"},
			{"G", "Fit groove: a new part that suits the groove"},
			{"R", "Randomise the sound"},
		}},
		{title: "Steps", keys: true, rows: []helpRow{
			{"←  →", "Move along the steps"},
			{"Enter", "Switch the step on or off"},
			{"Delete", "Clear the step"},
			{"A", "Accent"},
			{"L", "Slide into the next note"},
			{",  .", "Velocity down and up"},
			{"[  ]", "Previous and next page of 16 steps"},
			{"Ctrl+C  Ctrl+V", "Copy and paste a step. Pasting moves on to the next one."},
			{"K", "Lock mode: the control you move is set for the selected step only"},
		}},
	}},
	{title: "Piano roll", tab: "Piano roll", topics: []helpTopic{
		{title: "Notes", intro: "The piano roll shows the selected track's notes by pitch.", rows: []helpRow{
			{"Click", "Adds a note, or takes it away."},
			{"Drag the right edge", "Makes a note longer or shorter."},
			{"Shift+click", "Selects several notes. Drag one to move them together."},
			{"Octave − and +", "Shows lower or higher notes."},
		}},
		{title: "Selected notes", keys: true, rows: []helpRow{
			{"←  →  ↑  ↓", "Move the selected notes in time or pitch"},
			{"Delete", "Delete the selected notes"},
			{"Esc", "Clear the selection"},
		}},
	}},
	{title: "Grooves and patterns", topics: []helpTopic{
		{title: "How they fit together", rows: []helpRow{
			{"Pattern", "One loop for all tracks. There are 64, in banks A to H of eight. A pattern you choose while playing starts at the next bar."},
			{"Patterns menu", "Copies, duplicates and varies patterns, and stores a pattern's own sounds and mix."},
			{"▾ beside Randomise", "Randomises drums or synths only. Generation settings there choose the style, tempo and key."},
		}},
		{title: "New grooves", keys: true, rows: []helpRow{
			{"Ctrl+R", "Randomise all: a fresh groove in this pattern"},
			{"Ctrl+Shift+R", "Randomise the drums only"},
			{"Ctrl+Alt+R", "Randomise the synths only"},
			{"Ctrl+H", "Groove history: recent grooves and favourites"},
			{"Ctrl+N", "New groove: a new project with a fresh groove"},
		}},
		{title: "Patterns", keys: true, rows: []helpRow{
			{"1–8", "Select a pattern in the bank shown"},
			{"Alt+1–8", "Show bank A to H"},
			{"Ctrl+D", "Duplicate the groove to an empty slot"},
			{"Ctrl+Shift+C  V", "Copy and paste the selected track's pattern"},
			{"Ctrl+Shift+P", "Store the pattern's sounds and mix with it"},
			{"Ctrl+G", "Grow the pattern into a whole track"},
		}},
	}},
	{title: "Song", tab: "Song", topics: []helpTopic{
		{title: "Making a song", intro: "A song is a row of sections. Each plays a pattern for a number of bars.", rows: []helpRow{
			{"The quick way", "Grow into a track (Ctrl+G) makes a full arrangement from one pattern. Change it as you like afterwards."},
			{"By hand", "Add current pattern adds a section. Set its length and which tracks play."},
			{"From a jam", "Append to Song, in Perform, adds the last bars you heard."},
			{"Play it", "Choose Song in the top bar, then Play. Song is greyed out until there is a section to play."},
			{"Export it", "≡ → Export WAV writes the song, or one file for each track."},
		}},
	}},
	{title: "Mixer", tab: "Mixer", topics: []helpTopic{
		{title: "Levels", intro: "Every track side by side, with its level, pan, mute and solo.", rows: []helpRow{
			{"Loudness", "A limiter on the output keeps loud grooves from clipping."},
			{"Another kind of mix", "To blend one groove into the next, use the Mix row in Perform."},
		}},
	}},
	{title: "Perform", tab: "Perform", topics: []helpTopic{
		{title: "An endless mix", intro: "Live mix, the green button beside Play, plays by itself until you stop it.", rows: []helpRow{
			{"Start it", "Press Live mix or Ctrl+J. The groove keeps changing, and a new one is mixed in every few minutes."},
			{"Livelier or calmer", "Choose a Pace at the top of the Perform tab: Lively, Relaxed or Background."},
			{"Watch and join in", "The note on the Perform tab is green while it plays. The line at the top there says in plain words what you are hearing. Everything it does lights up there, and you can press any of it yourself."},
			{"Keep a groove", "Press ☆ Keep when you like what you hear. It is green while a new groove plays that is saved nowhere. Kept grooves can come back in a later mix."},
			{"Pause", "Space stops and starts it."},
			{"Stay on this groove", "Press J. The mix ends and the groove plays on, for you to work on."},
			{"End it", "Press Live mix again."},
		}},
		{title: "Your own kind of mix", intro: "Live mix uses these once Mix is set to anything but off. They are on the Perform tab and are remembered.", rows: []helpRow{
			{"1. Jam", "Choose how often it changes the groove, and how much: Gentle, Evolving or Wild."},
			{"2. Mix", "Scroll down to the Mix row. Choose new for grooves made on the spot, saved for your own projects and favourites, or both. Then choose how often."},
			{"3. Mix style", "Choose varied for cuts and breakdowns as well as blends."},
			{"4. Auto", "Press Auto beside Conductor, Hold FX and Live macros for builds, drops and moving filters."},
		}},
		{title: "Playing it yourself", rows: []helpRow{
			{"Conductor", "Builds tension, then drops back into the groove."},
			{"Mute pads", "Bring parts in and out on the beat."},
			{"Hold FX", "Effects that last while you hold the pad or its key."},
			{"Live macros", "One fader moves many controls. Click a name to choose which."},
			{"Pulsing outline", "The move is waiting for its bar. Solid means it is running."},
		}},
		{title: "Jam", keys: true, rows: []helpRow{
			{"Ctrl+J", "Start or end a Live mix"},
			{"J", "Switch Jam on or off"},
			{"D", "Thin out: drop a part"},
			{"B", "Build up: bring a part in"},
			{"N", "Make one Jam change now"},
			{"F", "Queue a drum fill, while playing"},
		}},
		{title: "Conductor, on the Perform tab", keys: true, rows: []helpRow{
			{"U", "Strip"}, {"I", "Build"}, {"O", "Rise"}, {"P", "Break"}, {"X", "Drop"},
		}},
		{title: "Hold FX, on the Perform tab", keys: true, rows: []helpRow{
			{"Hold Q", "Stutter"}, {"Hold W", "Beat repeat"}, {"Hold E", "Dub echo"}, {"Hold T", "Filter sweep"},
			{"Hold Y", "Tape stop"}, {"Hold Z", "Low cut"}, {"Hold C", "Loop roll"}, {"Hold V", "Echo out"},
		}},
	}},
	{title: "Sampler", tab: samplerTab, topics: []helpTopic{
		{title: "From sound to pads", rows: []helpRow{
			{"Get a sound", "Load a WAV, drop one on the window, record one, or Grab the last bars you heard."},
			{"Trim it", "Drag Start and End on the waveform. Scroll to zoom."},
			{"Slice it", "Slice at hits cuts where sounds begin, and each slice gets a pad."},
			{"Keep it in time", "Set its length in beats, then choose a Sync."},
			{"Your files are safe", "Edits are kept in the project. The WAV on disk never changes."},
		}},
		{title: "Pads, on the Sampler tab", keys: true, rows: []helpRow{
			{"Hold Q–I", "Pads 1 to 8 of the bank shown"},
			{"Hold A–K", "Pads 9 to 16 of the bank shown"},
			{"L", "Record what you play into the pattern"},
			{"Hold Z", "Reverse"}, {"Hold X", "Half speed"}, {"Hold C", "Freeze"}, {"Hold V", "Scramble the slices"},
		}},
		{title: "Grab", keys: true, rows: []helpRow{
			{"Ctrl+Shift+G", "Grab the last bars you heard, from any tab"},
		}},
	}},
	{title: "Files and general", topics: []helpTopic{
		{title: "Where things go", rows: []helpRow{
			{"Projects", "Documents/gruvbox in your home folder, unless you choose another place. Samples are saved inside the project."},
			{"Audio", "The gruvbox folder in your music folder: samples, recorded sets and exports."},
			{"Colours", "≡ → Appearance… has hundreds of themes, dark and light."},
		}},
		{title: "General", keys: true, rows: []helpRow{
			{"F1", "Open or close this help"},
			{"Space", "Play and stop"},
			{"Ctrl+Z", "Undo"},
			{"Ctrl+Shift+Z", "Redo. Ctrl+Y does the same."},
			{"Ctrl+S", "Save"},
			{"Ctrl+Shift+S", "Save as"},
			{"Ctrl+Tab", "Next tab. Ctrl+Shift+Tab goes back."},
			{"Esc", "Close a side panel or card, then leave lock mode"},
		}},
		{title: "If a key does nothing", rows: []helpRow{
			{"In a text box", "What you type goes into the box. Press Enter, or click an empty spot, to get the shortcuts back."},
		}},
	}},
}
