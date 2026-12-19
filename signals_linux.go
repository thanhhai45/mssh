//go:build linux

package main

/*
#include <signal.h>

static int javaScriptCoreSignal(void) {
	return SIGRTMAX - 3;
}

static void restoreDefault(int sig) {
	struct sigaction action = {0};
	action.sa_handler = SIG_DFL;
	sigemptyset(&action.sa_mask);
	sigaction(sig, &action, NULL);
}
*/
import "C"

import (
	"os"
	"strconv"
)

func moveJavaScriptCoreSignal() {
	if os.Getenv("JSC_SIGNAL_FOR_GC") != "" {
		return
	}
	sig := C.javaScriptCoreSignal()
	C.restoreDefault(sig)
	os.Setenv("JSC_SIGNAL_FOR_GC", strconv.Itoa(int(sig)))
}
