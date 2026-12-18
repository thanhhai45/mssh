//go:build linux

package main

/*
#include <signal.h>
#include <stddef.h>

static void addOnStack(int sig) {
	struct sigaction action;
	if (sigaction(sig, NULL, &action) != 0) return;
	if (action.sa_handler == SIG_DFL || action.sa_handler == SIG_IGN) return;
	if (action.sa_flags & SA_ONSTACK) return;
	action.sa_flags |= SA_ONSTACK;
	sigaction(sig, &action, NULL);
}

static void fixSignalHandlers(void) {
	int signals[] = {SIGSEGV, SIGBUS, SIGFPE, SIGILL, SIGABRT, SIGPIPE, SIGCHLD, SIGUSR1, SIGUSR2, SIGXCPU, SIGXFSZ};
	for (unsigned i = 0; i < sizeof(signals) / sizeof(signals[0]); i++) addOnStack(signals[i]);
}
*/
import "C"

func fixSignalHandlers() {
	C.fixSignalHandlers()
}
