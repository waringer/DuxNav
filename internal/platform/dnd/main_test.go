package dnd

import (
	"os"
	"testing"

	"github.com/waringer/DuxNav/internal/testtemp"
)

// TestMain gives the tests a temp folder with long names (they compare
// paths below it with the ones the shell reports) and holds OLE for the
// whole run (holdOLE).
func TestMain(m *testing.M) {
	cleanup := testtemp.Setup()
	release := holdOLE()
	code := m.Run()
	release()
	cleanup()
	os.Exit(code)
}
