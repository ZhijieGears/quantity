// Package buildcache keeps the output of a slow build the tests need (data packages built from the archived sources,
// generated tables, tests/make) in the user's cache, keyed by the content of what the build reads, so that it runs
// once per change of its inputs and not in every test run (gremlins v0.7.0 runs the whole suite for each mutant:
// 28.9 s a run before, 1.8 s after, 13.9 s for the run that fills the cache).
package buildcache

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// Dir renames a finished build into place whole (rename is atomic within a file system,
// https://pubs.opengroup.org/onlinepubs/9799919799/functions/rename.html), so test processes running at once see it
// complete or not at all.
func Dir(root, name string, inputs []string, build func(dir string) error) (string, error) {
	key, err := hashInputs(root, name, inputs)
	if err != nil {
		return "", err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	base := filepath.Join(cache, "gears", "quantity-builds")
	dir := filepath.Join(base, name+"-"+key)
	if _, err := os.Stat(dir); err == nil {
		return dir, nil
	}
	if err := os.MkdirAll(base, 0o750); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(base, name+"-tmp")
	if err != nil {
		return "", err
	}
	if err := build(tmp); err != nil {
		_ = os.RemoveAll(tmp)
		return "", err
	}
	if err := os.Rename(tmp, dir); err != nil {
		_ = os.RemoveAll(tmp)
		if _, statErr := os.Stat(dir); statErr == nil {
			return dir, nil
		}
		return "", err
	}
	return dir, nil
}

func hashInputs(root, name string, inputs []string) (string, error) {
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%s\x00", name)
	fsys := os.DirFS(root)
	for _, in := range inputs {
		var files []string
		err := fs.WalkDir(fsys, filepath.ToSlash(in), func(path string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				files = append(files, path)
			}
			return err
		})
		if err != nil {
			return "", err
		}
		slices.Sort(files)
		for _, f := range files {
			b, err := fs.ReadFile(fsys, f)
			if err != nil {
				return "", err
			}
			_, _ = fmt.Fprintf(h, "%s\x00%d\x00", f, len(b))
			h.Write(b)
		}
	}
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}
