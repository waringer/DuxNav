package job

import (
	"os"
	"testing"

	"github.com/waringer/DuxNav/internal/testtemp"
)

// TestMain gives the tests a temp folder with long names: they compare
// paths below it with the ones the helper resolved.
func TestMain(m *testing.M) {
	cleanup := testtemp.Setup()
	code := m.Run()
	cleanup()
	os.Exit(code)
}
