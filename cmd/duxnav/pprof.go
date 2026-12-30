package main

import (
	"fmt"

	"github.com/waringer/DuxNav/internal/diag/pprofsrv"
	"github.com/waringer/DuxNav/internal/platform/instance"
)

// envPprof is the server of DUXNAV_PPROF (pprofsrv.Env); it runs until the
// program ends. The settings start their own one in the UI, unless the
// variable is set.
var envPprof pprofsrv.Server

// startPprof serves the pprof handlers on addr (loopback only). Problems
// are shown in a message box; DuxNav runs on without the server.
func startPprof(addr string) {
	if err := envPprof.Start(addr); err != nil {
		go instance.Alert(fmt.Sprintf("%s: %v", pprofsrv.Env, err)) //i18n:skip the settings with the language are not loaded yet
	}
}
