//go:build linux && webkit2_41

package stress

/*
#cgo pkg-config: javascriptcoregtk-4.1
#include <jsc/jsc.h>

extern void goWatchStack(void);

static int run(int seconds) {
	JSCContext *context = jsc_context_new();
	gint64 end = g_get_monotonic_time() + seconds * G_USEC_PER_SEC;
	int rounds = 0;
	while (g_get_monotonic_time() < end) {
		g_object_unref(jsc_context_evaluate(context,
			"var a = []; for (let i = 0; i < 20000; i++) a.push({i, s: 'x' + i}); a.length", -1));
		for (int i = 0; i < 5; i++) goWatchStack();
		rounds++;
	}
	g_object_unref(context);
	return rounds;
}

static void onChildExit(GPid pid, gint status, gpointer exited) {
	*(int *)exited = 1;
	g_spawn_close_pid(pid);
}

static int runChildren(int seconds) {
	char *command[] = {"true", NULL};
	gint64 end = g_get_monotonic_time() + seconds * G_USEC_PER_SEC;
	int children = 0;
	while (g_get_monotonic_time() < end) {
		GPid pid;
		int exited = 0;
		if (!g_spawn_async(NULL, command, NULL, G_SPAWN_SEARCH_PATH | G_SPAWN_DO_NOT_REAP_CHILD,
				NULL, NULL, &pid, NULL)) return -1;
		g_child_watch_add(pid, onChildExit, &exited);
		while (!exited) {
			goWatchStack();
			g_main_context_iteration(NULL, FALSE);
		}
		children++;
	}
	return children;
}
*/
import "C"

import "unsafe"

const (
	watchFrom = 7000
	watchTo   = 1000
	pattern   = 0xA5
)

var overwritten int
var sink int

//export goWatchStack
func goWatchStack() {
	growStack()
	watchStack()
}

//go:noinline
func growStack() {
	var room [16 << 10]byte
	sink += int(room[sink&1023])
}

//go:noinline
func watchStack() {
	var here byte
	base := unsafe.Pointer(&here)
	for i := watchTo; i < watchFrom; i++ {
		*(*byte)(unsafe.Add(base, -i)) = pattern
	}
	for i := 0; i < 400_000; i++ {
		sink += i
	}
	for i := watchTo; i < watchFrom; i++ {
		if *(*byte)(unsafe.Add(base, -i)) != pattern {
			overwritten++
			return
		}
	}
}

func Run(seconds int) (rounds int, damaged int) {
	overwritten = 0
	rounds = int(C.run(C.int(seconds)))
	return rounds, overwritten
}

func RunChildren(seconds int) (children int, damaged int) {
	overwritten = 0
	children = int(C.runChildren(C.int(seconds)))
	return children, overwritten
}
