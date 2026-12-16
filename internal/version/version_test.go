package version

import (
	"strings"
	"testing"
)

func TestCurrentAndString(t *testing.T) {
	info := Current()
	if info.Version == "" || info.ReleaseURL == "" {
		t.Fatalf("empty version info: %+v", info)
	}
	if !strings.Contains(info.String(), info.Version) {
		t.Fatalf("String() should contain version: %s", info.String())
	}
}
