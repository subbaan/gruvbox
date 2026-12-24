package theme

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCollectionIsWholeAndLabelledRight(t *testing.T) {
	if !strings.Contains(collectionText, "Permission is hereby granted") {
		t.Fatal("the collection lost its licence")
	}
	light, lines := 0, 0
	for line := range strings.Lines(collectionText) {
		if !strings.HasPrefix(line, "#") {
			lines++
		}
	}
	for id, entry := range collection() {
		if err := entry.Scheme.Validate(); err != nil || !validID.MatchString(id) {
			t.Errorf("%s: %v", id, err)
		}
		if entry.Scheme.Light() != (entry.Scheme.Variant == "light") {
			t.Errorf("%s is labelled %s", id, entry.Scheme.Variant)
		}
		if entry.Scheme.Light() {
			light++
		}
	}
	if n := len(collection()); n != lines || n < 300 || light < 50 || light > n-50 {
		t.Fatalf("%d themes from %d lines, %d of them light", n, lines, light)
	}
}

func TestLibraryPrefersYourCopyAndSkipsBrokenFiles(t *testing.T) {
	library := Library{Dir: t.TempDir()}
	if err := library.Select("github-dracula"); err != nil {
		t.Fatalf("a built-in theme cannot be chosen: %v", err)
	}
	built, err := library.Selected()
	if err != nil || built.Scheme.Name != "Dracula" {
		t.Fatalf("got %q: %v", built.Scheme.Name, err)
	}
	all, err := library.List()
	if err != nil {
		t.Fatal(err)
	}
	own := built
	own.Scheme.Name, own.Revision = "Dracula, newer", "abc"
	if err := library.Save(own); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(library.Dir, "local-broken.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := library.Selected(); err != nil || got != own {
		t.Fatalf("a downloaded theme does not replace the built-in one: %v", err)
	}
	again, err := library.List()
	if err == nil || !strings.Contains(err.Error(), "local-broken") {
		t.Fatalf("a broken theme file was not reported: %v", err)
	}
	if len(again) != len(all) {
		t.Fatalf("%d themes, then %d", len(all), len(again))
	}
}
