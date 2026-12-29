//go:build linux && webkit2_41

package jscsignal

/*
#cgo pkg-config: javascriptcoregtk-4.1
#cgo LDFLAGS: -lpthread
#define _GNU_SOURCE
#include <fcntl.h>
#include <jsc/jsc.h>
#include <pthread.h>
#include <signal.h>
#include <stdlib.h>
#include <unistd.h>
#include <ucontext.h>

static struct sigaction webkit;
static int suspendSignal, relaySignal;
static pthread_t mainThread;
static char *mainLow, *mainHigh;
static __thread volatile sig_atomic_t relaying;

static int onSystemStack(ucontext_t *context) {
	if (pthread_equal(pthread_self(), mainThread)) {
#if defined(__x86_64__)
		char *sp = (char *)context->uc_mcontext.gregs[REG_RSP];
#elif defined(__aarch64__)
		char *sp = (char *)context->uc_mcontext.sp;
#else
#error "unsupported architecture"
#endif
		return sp >= mainLow && sp < mainHigh;
	}
	return (context->uc_stack.ss_flags & SS_DISABLE) != 0;
}

static void onSuspend(int sig, siginfo_t *info, void *context) {
	if (info->si_code != SI_TKILL || info->si_pid != getpid()) return;
	if (relaying) return;
	if (onSystemStack(context)) {
		pthread_kill(pthread_self(), relaySignal);
		return;
	}
	webkit.sa_sigaction(sig, info, context);
}

static void onRelay(int sig, siginfo_t *info, void *context) {
	if (info->si_code != SI_TKILL || info->si_pid != getpid()) return;
	relaying = 1;
	webkit.sa_sigaction(suspendSignal, info, context);
	relaying = 0;
}

static int install(void) {
	suspendSignal = SIGRTMAX - 3;
	relaySignal = SIGRTMAX - 4;

	pthread_attr_t attributes;
	void *low;
	size_t size;
	if (pthread_getattr_np(pthread_self(), &attributes) != 0) return -1;
	int failed = pthread_attr_getstack(&attributes, &low, &size);
	pthread_attr_destroy(&attributes);
	if (failed) return -1;
	mainThread = pthread_self();
	mainLow = low;
	mainHigh = mainLow + size;

	struct sigaction standard = {0};
	standard.sa_handler = SIG_DFL;
	sigemptyset(&standard.sa_mask);
	if (sigaction(suspendSignal, &standard, NULL) != 0) return -1;

	char number[12];
	g_snprintf(number, sizeof number, "%d", suspendSignal);
	setenv("JSC_SIGNAL_FOR_GC", number, 1);
	g_object_unref(jsc_context_new());

	if (sigaction(suspendSignal, NULL, &webkit) != 0) return -1;
	if (!(webkit.sa_flags & SA_SIGINFO) || (webkit.sa_flags & SA_ONSTACK)) return -1;

	struct sigaction relay = {0};
	relay.sa_sigaction = onRelay;
	relay.sa_flags = SA_RESTART | SA_SIGINFO;
	sigemptyset(&relay.sa_mask);
	sigaddset(&relay.sa_mask, suspendSignal);
	sigaddset(&relay.sa_mask, relaySignal);
	if (sigaction(relaySignal, &relay, NULL) != 0) return -1;

	struct sigaction suspend = relay;
	suspend.sa_sigaction = onSuspend;
	suspend.sa_flags |= SA_ONSTACK;
	return sigaction(suspendSignal, &suspend, NULL);
}

static int keepChildSignalOnAlternateStack(void) {
	int gate[2];
	if (pipe2(gate, O_CLOEXEC) != 0) return -1;

	sigset_t all, before;
	sigfillset(&all);
	pthread_sigmask(SIG_SETMASK, &all, &before);
	pid_t child = fork();
	if (child == 0) {
		char byte;
		close(gate[1]);
		while (read(gate[0], &byte, 1) < 0) {}
		_exit(0);
	}
	pthread_sigmask(SIG_SETMASK, &before, NULL);
	close(gate[0]);
	if (child < 0) {
		close(gate[1]);
		return -1;
	}

	g_child_watch_source_new(child);
	struct sigaction action;
	int failed = sigaction(SIGCHLD, NULL, &action);
	if (!failed && !(action.sa_flags & SA_ONSTACK) && action.sa_handler != SIG_DFL) {
		action.sa_flags |= SA_ONSTACK;
		failed = sigaction(SIGCHLD, &action, NULL);
	}
	close(gate[1]);
	return failed;
}
*/
import "C"

import (
	"errors"
	"runtime"
)

func init() {
	runtime.LockOSThread()
}

func Install() error {
	if C.install() != 0 {
		return errors.New("could not take over WebKit's suspend signal")
	}
	if C.keepChildSignalOnAlternateStack() != 0 {
		return errors.New("could not move GLib's child signal to the alternate stack")
	}
	return nil
}
