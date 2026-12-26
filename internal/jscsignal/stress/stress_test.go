//go:build linux && webkit2_41

package stress

import (
	"os"
	"testing"

	"mssh/internal/jscsignal"
)

var rounds, damaged int
var installError error

func TestMain(m *testing.M) {
	if os.Getenv("MSSH_TEST_WITHOUT_RELAY") == "" {
		installError = jscsignal.Install()
	}
	rounds, damaged = Run(10)
	os.Exit(m.Run())
}

func TestWebKitLeavesGoroutineStacksAlone(t *testing.T) {
	if installError != nil {
		t.Fatal(installError)
	}
	if rounds == 0 {
		t.Fatal("WebKit ran nothing")
	}
	if damaged > 0 {
		t.Errorf("a goroutine stack was overwritten %d times in %d rounds", damaged, rounds)
	}
	t.Logf("%d rounds", rounds)
}
