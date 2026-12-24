package elevation

import (
	"errors"
	"log"
	"slices"
	"testing"

	"github.com/waringer/DuxNav/internal/elevate"
)

// TestSystemDLLsFirst: helper and starter turn off DLLs from the folder of the
// program before anything else, also if Windows refuses.
func TestSystemDLLsFirst(t *testing.T) {
	oldDLLs, oldBlock, oldRun, oldOut, oldFlags := onlySystemDLLs, blockForeignJunctions, runProgram, log.Writer(), log.Flags()
	defer func() {
		onlySystemDLLs, blockForeignJunctions, runProgram = oldDLLs, oldBlock, oldRun
		log.SetOutput(oldOut)
		log.SetFlags(oldFlags)
	}()
	for _, fail := range []error{nil, errors.New("not known here")} {
		var got []string
		onlySystemDLLs = func() error { got = append(got, "dlls"); return fail }
		blockForeignJunctions = func() error { got = append(got, "junctions"); return nil }
		runProgram = func(string, string) error { got = append(got, "program"); return nil }
		newFS := func() elevate.FS { got = append(got, "fs"); return logFS{} }

		code := RunHelper([]string{pipePrefix + "none", "token"}, newFS)
		if want := []string{"dlls", "junctions", "fs"}; code != exitPipe || !slices.Equal(got, want) {
			t.Errorf("helper, %v: code %d, %q, want %q", fail, code, got, want)
		}
		got = nil
		code = RunStarter([]string{`C:\p.exe`, "x"})
		if want := []string{"dlls", "program"}; code != 0 || !slices.Equal(got, want) {
			t.Errorf("starter, %v: code %d, %q, want %q", fail, code, got, want)
		}
	}
}
