package main

import (
	"io/ioutil"
	"path/filepath"
	"testing"
)

func TestCacheErrors(t *testing.T) {
	dir := t.TempDir()
	corrupt := filepath.Join(dir, "corrupt.json")
	if err := ioutil.WriteFile(corrupt, []byte("[{"), 0600); err != nil {
		t.Fatal(err)
	}

	s := sls{activityCache: corrupt, gearCache: corrupt, locationCache: corrupt}
	if _, err := s.activities(); err == nil {
		t.Error("activities: no error for a corrupt cache")
	}
	if _, err := s.gears(nil); err == nil {
		t.Error("gears: no error for a corrupt cache")
	}
	if _, err := s.startLocations(nil); err == nil {
		t.Error("startLocations: no error for a corrupt cache")
	}

	var v []string
	if err := readCache(filepath.Join(dir, "missing.json"), &v); err != nil {
		t.Errorf("missing cache: %v", err)
	}
	if err := writeCache(filepath.Join(dir, "no-such-dir", "x.json"), v); err == nil {
		t.Error("no error for a failed write")
	}
}
