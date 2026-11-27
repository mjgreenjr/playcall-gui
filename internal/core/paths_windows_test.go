package core

import (
	"path/filepath"
	"testing"
)

// Windows keeps the config under %AppData% (roaming) and the state and log
// under %LocalAppData%, whatever HOME and the XDG variables say.
func TestDefaultPathsUsesAppData(t *testing.T) {
	roaming, local, home := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("APPDATA", roaming)
	t.Setenv("LOCALAPPDATA", local)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xdg"))
	p, err := DefaultPaths()
	if err != nil || p.ConfigDir != filepath.Join(roaming, "playcall") || p.CacheDir != filepath.Join(local, "playcall") {
		t.Errorf("got %+v, %v", p, err)
	}
}
