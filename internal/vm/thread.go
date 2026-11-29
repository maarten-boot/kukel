package vm

import "github.com/maarten-boot/kukel/internal/value"

// thread is the execution state of one line of execution: its value stack,
// frames and try handlers. A VM runs one thread at a time (vm.th); what
// the threads share (globals, classes, caches, I/O) stays in the VM.
// (docs/future.md §16.4, step 1: for now a VM has exactly one thread.)
type thread struct {
	stack    []value.Value
	sp       int // first free stack entry
	frames   []frame
	handlers []handler

	loops       []*generator // the generators of the handlers of for-each loops (handler.loop)
	loopClosing int          // catch is closing the generators of loops an exception leaves

	// How a task waits (unwinds): execs counts the executions running on
	// the thread (execute), calls the calls from Go into Kukel (call);
	// entryCalls is calls when the outermost execution began. A wait
	// leaves the Go stack only from that execution's own instructions
	// (execs == 1 and calls == entryCalls); elsewhere the task waits in
	// place.
	execs, calls, entryCalls int
	task                     *Task // the task whose thread this is (nil until tasks are used)

	// armed: the task was woken with something for the Go function that
	// parked (Resumed). It holds only for the first Go call after the
	// wake, the one that runs again: then disarm drops what it did not
	// take, so that no later wait gets it.
	armed bool
}

// newThread returns a thread with an empty stack of n entries.
func newThread(n int) *thread {
	return &thread{stack: make([]value.Value, n)}
}
