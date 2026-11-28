package vm

import (
	"time"

	"github.com/maarten-boot/kukel/internal/native"
	"github.com/maarten-boot/kukel/internal/value"
)

// Await implements native.Await: a Go function's wait, done on a
// goroutine while the other tasks run (docs/future.md §16.4, step 4).
func (vm *VM) Await(busy *native.Busy, fn func() (value.Value, error), drop func(value.Value)) (value.Value, error) {
	if v, err, ok := vm.Resumed(); ok && err != native.ErrFreed {
		return v, err // fn is done (or the task was cancelled)
	}
	s := vm.sched
	if s == nil || s.live == 0 && s.pending == 0 || vm.canPark() != nil {
		// No other task could run meanwhile (or the task cannot park
		// here, inside a call from Go): wait as before.
		if busy != nil && busy.Held() {
			return value.NilValue, value.Errorf(value.ValueError, "the resource is in use: a task waits for it")
		}
		defer native.Wait(vm).Done()
		return fn()
	}
	native.Flush(vm)
	seq, err := vm.Park()
	if err != nil {
		return value.NilValue, err
	}
	t := vm.CurrentTask()
	if busy != nil && busy.Held() {
		busy.Queue(waiter{t, seq})
		return value.NilValue, ErrPark
	}
	if busy != nil {
		busy.Hold()
	}
	s.pending++
	done := vm.async
	go func() {
		v, err := fn()
		done <- awaited{t: t, seq: seq, busy: busy, v: v, err: err, drop: drop}
	}()
	return value.NilValue, ErrPark
}

// awaited is the end of an fn of Await, sent to the VM's goroutine.
type awaited struct {
	t    *Task
	seq  uint64
	busy *native.Busy
	v    value.Value
	err  error
	drop func(value.Value)
}

// completed hands the end of an fn to its task (on the VM's goroutine),
// and lets the tasks that waited for its resource try again.
func (vm *VM) completed(a awaited) {
	vm.sched.pending--
	if !vm.Wake(a.t, a.seq, a.v, a.err) && a.err == nil && a.drop != nil {
		a.drop(a.v) // the task was cancelled meanwhile
	}
	if a.busy != nil {
		for _, w := range a.busy.Release() {
			w := w.(waiter)
			vm.Wake(w.t, w.seq, value.NilValue, native.ErrFreed)
		}
	}
}

// poll takes the ends of fns that have come, without waiting.
func (vm *VM) poll() {
	for {
		select {
		case a := <-vm.async:
			vm.completed(a)
		default:
			return
		}
	}
}

// idle waits, when no task is ready, for the end of an fn or the first
// timer. Cancelling the VM stops the wait.
func (vm *VM) idle() error {
	s := vm.sched
	var expired <-chan time.Time
	if len(s.timers) > 0 {
		d := time.Until(s.timers[0].at)
		if d <= 0 {
			vm.fireTimers()
			return nil
		}
		t := time.NewTimer(d)
		defer t.Stop()
		expired = t.C
	}
	vm.flush()
	select {
	case a := <-vm.async:
		vm.completed(a)
	case <-expired:
		vm.fireTimers()
	case <-vm.Done():
		return vm.Err()
	}
	return nil
}
