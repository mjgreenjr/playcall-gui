package core

import "testing"

func TestDefaultPathsFollowsXDG(t *testing.T) {
	cfg, cache, home := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("XDG_CACHE_HOME", cache)
	p, err := DefaultPaths()
	if err != nil || p.ConfigDir != cfg+"/playcall" || p.CacheDir != cache+"/playcall" {
		t.Errorf("got %+v, %v", p, err)
	}
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	p, err = DefaultPaths()
	if err != nil || p.ConfigDir != home+"/.config/playcall" || p.CacheDir != home+"/.cache/playcall" {
		t.Errorf("unset: got %+v, %v", p, err)
	}
}
