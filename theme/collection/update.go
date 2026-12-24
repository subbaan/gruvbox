//go:build ignore

// Update rebuilds schemes.txt, the colour themes built into Gruvbox, from an
// archive of github.com/tinted-theming/schemes:
//
//	curl -Lo schemes.tar.gz https://codeload.github.com/tinted-theming/schemes/tar.gz/refs/heads/spec-0.11
//	go run theme/collection/update.go schemes.tar.gz
//
// Run it in the project root. The archive is read in memory, not unpacked.
package main

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"log"
	"os"
	"path"
	"sort"
	"strings"

	"github.com/subbaan/gruvbox/theme"
)

func main() {
	log.SetFlags(0)
	if len(os.Args) != 2 {
		log.Fatal("usage: go run theme/collection/update.go <schemes.tar.gz>")
	}
	f, err := os.Open(os.Args[1])
	check(err)
	defer f.Close()
	unzipped, err := gzip.NewReader(f)
	check(err)
	archive := tar.NewReader(unzipped)
	var lines []string
	commit, licence := "", ""
	for {
		header, err := archive.Next()
		if err == io.EOF {
			break
		}
		check(err)
		if header.Typeflag == tar.TypeXGlobalHeader {
			commit = header.PAXRecords["comment"]
			continue
		}
		_, name, _ := strings.Cut(header.Name, "/") // the archive's top folder
		base16 := path.Dir(name) == "base16" && (path.Ext(name) == ".yaml" || path.Ext(name) == ".yml")
		if header.Typeflag != tar.TypeReg || !base16 && name != "LICENSE" {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(archive, theme.MaxSchemeBytes+1))
		check(err)
		if !base16 {
			licence = string(data)
			continue
		}
		scheme, err := theme.Parse(data)
		if err != nil {
			log.Fatalf("%s: %v", name, err)
		}
		slug := strings.TrimSuffix(path.Base(name), path.Ext(name))
		fields := []string{slug, scheme.Variant, scheme.Name, scheme.Author, strings.Join(scheme.Palette[:], "")}
		for i, field := range fields {
			fields[i] = strings.Join(strings.Fields(field), " ")
		}
		lines = append(lines, strings.Join(fields, "\t"))
	}
	if len(lines) == 0 || commit == "" || licence == "" {
		log.Fatal("this is not a GitHub archive of tinted-theming/schemes")
	}
	sort.Strings(lines)
	var out strings.Builder
	fmt.Fprintf(&out, "# Base16 colour schemes from %s\n# Commit %s. Made by theme/collection/update.go: do not edit.\n#\n", theme.GitHubSource, commit)
	for _, line := range strings.Split(strings.TrimSpace(licence), "\n") {
		out.WriteString(strings.TrimSpace("# "+line) + "\n")
	}
	out.WriteString("#\n# file name, variant, name, author, base00 to base0F\n")
	out.WriteString(strings.Join(lines, "\n") + "\n")
	check(os.WriteFile("theme/collection/schemes.txt", []byte(out.String()), 0o644))
	fmt.Printf("%d themes from commit %s\n", len(lines), commit)
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
