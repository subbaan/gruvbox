package theme

import (
	_ "embed"
	"strings"
	"sync"
)

// collectionText holds every Base16 scheme of the Tinted Theming collection
// and its licence. collection/update.go writes it.
//
//go:embed collection/schemes.txt
var collectionText string

// collection reads the built-in schemes once. Their IDs start with "github-",
// as those of downloaded themes do, so a theme chosen when it had to be
// downloaded is still found.
var collection = sync.OnceValue(func() map[string]Entry {
	entries := map[string]Entry{}
	for line := range strings.Lines(collectionText) {
		fields := strings.Split(strings.TrimSuffix(line, "\n"), "\t")
		if strings.HasPrefix(line, "#") || len(fields) != 5 || len(fields[4]) != 16*7 {
			continue
		}
		entry := Entry{
			ID:     "github-" + fields[0],
			Scheme: Scheme{Variant: fields[1], Name: fields[2], Author: fields[3]},
			Source: GitHubSource,
		}
		for i := range entry.Scheme.Palette {
			entry.Scheme.Palette[i] = fields[4][i*7 : i*7+7]
		}
		entries[entry.ID] = entry
	}
	return entries
})
