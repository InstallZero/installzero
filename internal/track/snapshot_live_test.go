package track

import (
	"context"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/InstallZero/installzero/internal/runner"
)

func TestSnapshotLive(t *testing.T) {
	if runtime.GOOS != "windows" || os.Getenv("IZ_LIVE") == "" {
		t.Skip("IZ_LIVE=1 on Windows")
	}
	shell, code := snapshotScript(true, t.TempDir())
	start := time.Now()
	res := runner.Local{}.Run(context.Background(), shell, code, "", 10*time.Minute)
	if res.Code != 0 {
		t.Fatalf("exit %d: %s", res.Code, res.Out)
	}
	s := parse(res.Out)
	t.Logf("snapshot took %s", time.Since(start).Round(time.Millisecond))
	for _, cat := range []string{"feature", "appx", "wsl", "program", "top"} {
		t.Logf("%-8s %d", cat, len(s[cat]))
	}
	for k := range s["feature"] {
		t.Logf("feature %s", k)
	}
	for k := range s["wsl"] {
		t.Logf("wsl %s", k)
	}
}
