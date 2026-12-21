package property

import (
	"os"
	"testing"

	"github.com/skudra-go/ant/internal/track"
)

// The runs hold few rows, and the tracker makes the entries of a small load at
// once. Here every load that can wait does, as that is the path with more to get
// wrong; the other suites use the usual one.
func TestMain(m *testing.M) {
	track.PostponeMin = 1

	os.Exit(m.Run())
}
