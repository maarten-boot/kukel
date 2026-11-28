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
}

// newThread returns a thread with an empty stack of n entries.
func newThread(n int) *thread {
	return &thread{stack: make([]value.Value, n)}
}
