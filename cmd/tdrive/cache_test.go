package main

import (
	"strings"
	"testing"
)

func TestCacheHelpTopics(t *testing.T) {
	for _, topic := range [][]string{{"cache"}, {"cache", "path"}, {"cache", "usage"}, {"cache", "clear"}} {
		key := canonicalHelpKey(topic)
		if _, ok := helpTopics[key]; !ok {
			t.Fatalf("missing help topic for %q (key %q)", topic, key)
		}
	}
	if !strings.Contains(helpTopics["cache"], "Settings > Storage") {
		t.Fatal("cache help should point to Settings > Storage")
	}
}

func TestCacheCommandsAreInMachineManifest(t *testing.T) {
	want := map[string]bool{"cache path": false, "cache usage": false, "cache clear": false}
	for _, spec := range machineCommands {
		if _, ok := want[spec.Name]; ok {
			want[spec.Name] = true
			if spec.NeedsDrive {
				t.Fatalf("%s must not need a drive", spec.Name)
			}
		}
	}
	for name, found := range want {
		if !found {
			t.Fatalf("%s missing from the machine manifest", name)
		}
	}
}

func TestCacheResultRejectsBadArguments(t *testing.T) {
	for _, args := range [][]string{nil, {"path", "extra"}, {"clear"}, {"clear", "photo-backup"}, {"bogus"}} {
		if _, err := cacheResult(args); err == nil {
			t.Fatalf("cacheResult(%q) succeeded", args)
		}
	}
}
