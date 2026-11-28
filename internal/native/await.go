package native

import (
	"errors"

	"github.com/maarten-boot/kukel/internal/value"
)

// Waiting while other tasks run (module task; docs/future.md §16.4, step
// 4). A Go function that waits (for time, input, the network, ...) does
// the waiting in Await:
//
//	v, err := native.Await(env, busy, func() (value.Value, error) { ... }, drop)
//
// When the program has no other task (or the wait is inside a call from
// Go, where a task cannot park), Await calls fn at once, as a plain wait
// (Wait). Else the task parks: fn runs on a goroutine of its own, the
// other tasks run meanwhile, and Await returns the VM's ErrPark, which the
// Go function returns as it is. When fn is done, the task runs its call
// again: the Go function is called again with the same arguments, and
// Await gives fn's result at once, without calling the new fn.
//
// So fn runs apart from the interpreter: it must not touch Kukel values
// that the program can reach, nor the arguments (they are a view of the
// interpreter's stack): take what it needs before. Values it makes (a
// string read) are fine. env.Done() may be taken before and watched.
//
// busy, if not nil, guards a resource that only one waiting task may use
// at a time (standard input, a connection): a second task waits until the
// first's fn is done, then its call runs again. drop, if not nil, gets a
// result nobody takes, because the task was cancelled meanwhile (a
// connection to close).
func Await(env value.Env, busy *Busy, fn func() (value.Value, error), drop func(value.Value)) (value.Value, error) {
	if e, ok := env.(awaitEnv); ok {
		return e.Await(busy, fn, drop)
	}
	defer Wait(env).Done()
	return fn()
}

// ErrPark is what a Go function returns when its task waits (the VM's
// vm.ErrPark): Await gives it, and the function returns it as it is.
var ErrPark = errors.New("the task waits")

// ErrFreed is what wakes a task that waited for a Busy resource: Await
// then tries again.
var ErrFreed = errors.New("the resource is free")

type resumer interface {
	Resumed() (value.Value, error, bool)
}

type awaitEnv interface {
	Await(busy *Busy, fn func() (value.Value, error), drop func(value.Value)) (value.Value, error)
}

// Resumed gives the result of the function's Await when its call runs
// again after the wait (ok), for a function that must not redo what it did
// before Await (start a program): it asks first, and returns v, err when
// ok. Await itself does the same for other functions.
func Resumed(env value.Env) (v value.Value, err error, ok bool) {
	if e, is := env.(resumer); is {
		if v, err, ok = e.Resumed(); ok && err == ErrFreed {
			return value.NilValue, nil, false
		}
	}
	return v, err, ok
}

// Busy marks a resource that a task's fn (Await) is using. Only the
// interpreter's goroutine uses it; the zero value is free.
type Busy struct {
	held    bool
	waiting []any
}

// Held reports whether a task's fn is using the resource.
func (b *Busy) Held() bool { return b.held }

// Hold marks the resource used (by the VM, when it starts fn).
func (b *Busy) Hold() { b.held = true }

// Queue adds w, a task that waits for the resource (the VM's).
func (b *Busy) Queue(w any) { b.waiting = append(b.waiting, w) }

// Release frees the resource and gives the tasks that waited for it.
func (b *Busy) Release() []any {
	w := b.waiting
	b.held, b.waiting = false, nil
	return w
}

// stdin is what the interpreter's standard input has read for a task:
// a line read on a goroutine is kept here until a readline takes it, so
// that a task cancelled while it waited loses nothing.
type stdin struct {
	Busy
	has  bool
	line string
	err  error
}

type stdinKey struct{}

func stdinOf(env value.Env) *stdin {
	return env.Local(stdinKey{}, func() any { return &stdin{} }).(*stdin)
}

// StdinLine reads a line of the interpreter's standard input as
// bufio.Reader.ReadString('\n') does (line and readErr), waiting in Await:
// readline and fs::stdin()->readline() share it. err is Await's (ErrPark,
// a cancellation): the Go function returns it as it is.
func StdinLine(env value.Env) (line string, readErr, err error) {
	s := stdinOf(env)
	if s.Held() || !s.has {
		r := env.Stdin()
		_, err := Await(env, &s.Busy, func() (value.Value, error) {
			line, err := r.ReadString('\n')
			s.line, s.err, s.has = line, err, true
			return value.NilValue, nil
		}, nil)
		if err != nil {
			return "", nil, err
		}
	} else if e, ok := env.(resumer); ok {
		// The wake of this task's own read, whose line is here; or of a
		// task that waited for the resource. A cancellation goes on.
		if _, err, ok := e.Resumed(); ok && err != nil && err != ErrFreed {
			return "", nil, err
		}
	}
	line, readErr = s.line, s.err
	s.has, s.line, s.err = false, "", nil
	return line, readErr, nil
}

// StdinPending takes what a readline of standard input read but no task
// took (see StdinLine), for a read of standard input that does not wait
// in Await. It fails while a task waits for standard input.
func StdinPending(env value.Env) (string, error) {
	s := stdinOf(env)
	if s.Held() {
		return "", value.Errorf(value.ValueError, "standard input is in use: a task waits for it")
	}
	if !s.has {
		return "", nil
	}
	line := s.line
	s.has, s.line, s.err = false, "", nil
	return line, nil
}

// StdinUnread gives back the part of what StdinPending gave that a read
// did not use.
func StdinUnread(env value.Env, rest string) {
	if s := stdinOf(env); rest != "" && !s.Held() {
		s.has, s.line, s.err = true, rest, nil
	}
}
