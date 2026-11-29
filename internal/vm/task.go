package vm

import (
	"container/heap"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/maarten-boot/kukel/internal/bytecode"
	"github.com/maarten-boot/kukel/internal/native"
	"github.com/maarten-boot/kukel/internal/value"
)

// Tasks (docs/future.md §16, TODO.md Q121): cooperative green threads in
// one VM. Each task has a thread of its own (stack, frames, handlers); the
// VM runs one at a time, on its goroutine, so the tasks share the heap
// without locks. A task runs until it waits: for a channel, a timer,
// another task (join) or its turn (yield).
//
// Waiting is parking. A Go function that must wait (task::Chan::recv, for
// example) calls Park, puts the task in its wait list, and returns ErrPark.
// The VM then leaves the task at the instruction that called the function.
// When something wakes the task (Wake, with a value or an error), the task
// runs that instruction again: the function is called again with the same
// arguments, and Resumed gives it what the wake delivered. Every function
// that parks must call Resumed first.
//
// The main thread (the program's, where Go calls in) is a task too
// (task 0, "main"). Other tasks run only while it waits or yields, and,
// with WaitTasks or task::wait(), when it ends.
//
// A task that cannot leave its instruction, because Go functions are on
// the Go stack under it (main, whose caller is Go; a sort comparator, a
// generator's next(), an event handler, Env.Call), waits in place
// (waitHere): it runs the other tasks itself, on top of its Go stack,
// until its turn comes. A task that waits in place under another can run
// again only when that one's wait has ended (the Go stacks nest): until
// then it is set aside, and if nothing else can run, the upper one's wait
// ends in a DeadlockError.

// ErrPark is what a Go function returns after Park: the task waits.
var ErrPark = native.ErrPark

type taskState uint8

const (
	taskReady   taskState = iota // in the run queue
	taskRunning                  // its thread is vm.th (a task that waits in place, running others, is taskParked)
	taskParked                   // waits for a Wake
	taskDone                     // ended: result or err
)

// Task is a task: a function running on a thread of its own.
type Task struct {
	vm    *VM
	id    int
	name  string
	th    *thread
	fn    value.Value
	args  []value.Value
	state taskState

	started bool          // fn has been called (its frame is on th)
	result  value.Value   // what fn returned
	err     *RuntimeError // the exception that ended it (not fatal: those end the program)
	joined  bool          // join has given result or err to someone
	joiners []waiter      // tasks waiting in join

	seq      uint64       // counts its waits: a wake for an older one is stale
	woken    bool         // Wake delivered wakeV/wakeErr; Resumed takes them
	wakeV    value.Value  //
	wakeErr  error        //
	cancel   bool         // Cancel asked; its next wait gives a CancelledError
	sampled  bool         // the profiler counted it (Profiler.Tasks)
	awaits   int          // fns of Await running for it (await.go)
	asked    bool         // Cancel was called: its CancelledError is not a failure to report
	waitsAll bool         // main waits in task::wait() for all other tasks
	inPlace  bool         // waits in place (waitHere), under the running task
	holds    *native.Busy // the resource of the Await that woke it, until it takes the end (completed)

	// Obj is the Kukel object of the task (set by the module task).
	Obj value.Value
}

// waiter is a parked task in a wait list, and the wait it parked for.
type waiter struct {
	t   *Task
	seq uint64
}

// sched is the VM's scheduler: made on first use.
type sched struct {
	main    *Task
	runq    []*Task
	head    int // runq[head:] is the queue
	timers  timerHeap
	live    int           // tasks that have not ended, main not counted
	pending int           // fns of Await running on goroutines (await.go)
	alive   map[int]*Task // the tasks that have not ended, by id, main not counted (for TaskList)
	inPlace []*Task       // the tasks that wait in place (waitHere), the innermost last
	limit   int           // when timers holds this many, the stale ones go (WakeAt)
	nextID  int           //
	failed  []*Task       // ended by an exception nobody joined (reported by End)
}

type timer struct {
	at  time.Time
	t   *Task
	seq uint64
	v   value.Value
}

type timerHeap []timer

func (h timerHeap) Len() int           { return len(h) }
func (h timerHeap) Less(i, j int) bool { return h[i].at.Before(h[j].at) }
func (h timerHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *timerHeap) Push(x any)        { *h = append(*h, x.(timer)) }
func (h *timerHeap) Pop() any {
	old := *h
	x := old[len(old)-1]
	old[len(old)-1] = timer{}
	*h = old[:len(old)-1]
	return x
}

// tasks gives the scheduler, making it (and main's task) on first use.
func (vm *VM) tasks() *sched {
	if vm.sched == nil {
		main := &Task{vm: vm, name: "main", th: vm.root, state: taskRunning, started: true}
		vm.root.task = main
		vm.sched = &sched{main: main, nextID: 1, alive: map[int]*Task{}}
		vm.async = make(chan awaited, 16)
		vm.ended = make(chan struct{})
	}
	return vm.sched
}

// CurrentTask gives the running task (main's when no other runs).
func (vm *VM) CurrentTask() *Task {
	s := vm.tasks()
	if vm.th.task != nil {
		return vm.th.task
	}
	return s.main
}

// Spawn makes a task that will call fn(args...), and puts it in the run
// queue: it runs when the running task waits or yields.
func (vm *VM) Spawn(fn value.Value, args []value.Value) *Task {
	s := vm.tasks()
	t := &Task{vm: vm, id: s.nextID, name: calleeName(fn), th: newThread(16), fn: fn, args: append([]value.Value(nil), args...)}
	t.th.task = t
	s.nextID++
	s.live++
	s.alive[t.id] = t
	s.push(t)
	return t
}

// calleeName names what a task runs, for its name and messages.
func calleeName(fn value.Value) string {
	switch fn.Kind() {
	case value.Function:
		return fn.Obj().(*bytecode.Function).FuncName
	case value.Closure:
		return fn.AsClosure().Fn.(*bytecode.Function).FuncName
	case value.BoundMethod:
		return fn.AsBoundMethod().Method.FullName()
	case value.Builtin:
		return fn.AsBuiltin().Name
	}
	return fn.Kind().String()
}

// ID is the task's number: 0 for main, then 1, 2, ... in the order made.
func (t *Task) ID() int { return t.id }

// Name is the name of the function the task runs ("main" for main).
func (t *Task) Name() string { return t.name }

// Done reports whether the task has ended.
func (t *Task) Done() bool { return t.state == taskDone }

// pushFront puts ts, which are ready, at the front of the run queue, in
// their order.
func (s *sched) pushFront(ts []*Task) {
	if len(ts) == 0 {
		return
	}
	s.runq = append(slices.Clone(ts), s.runq[s.head:]...)
	s.head = 0
}

func (s *sched) push(t *Task) {
	t.state = taskReady
	if s.head > 0 && s.head == len(s.runq) {
		s.runq, s.head = s.runq[:0], 0
	}
	s.runq = append(s.runq, t)
}

// pop gives the next task to run, or nil.
func (s *sched) pop() *Task {
	for s.head < len(s.runq) {
		t := s.runq[s.head]
		s.runq[s.head] = nil
		s.head++
		if t.state == taskReady {
			return t
		}
	}
	return nil
}

// unwinds reports whether a wait of the running task leaves the Go stack
// (ErrPark goes up to runTask): only when the Go function was called by
// an instruction of the outermost execution of a task other than main,
// with no Go function between (see thread.execs). Else it waits in place.
func (vm *VM) unwinds() bool {
	th := vm.th
	return th != vm.root && th.execs == 1 && th.calls == th.entryCalls
}

// Park makes the running task wait, and gives the number of this wait,
// for its wait lists and Wake. The Go function then returns ErrPark. A
// task that was cancelled, or that may not wait here, gets an error
// instead.
func (vm *VM) Park() (uint64, error) {
	t := vm.CurrentTask()
	if t.cancel {
		t.cancel = false
		return 0, vm.cancelled(t)
	}
	t.seq++
	t.state = taskParked
	t.woken, t.wakeV, t.wakeErr = false, value.NilValue, nil
	return t.seq, nil
}

func (vm *VM) cancelled(t *Task) error {
	return value.Errorf("CancelledError", "task %d (%s) was cancelled", t.id, t.name)
}

// Waiting reports whether t still waits in its wait seq (a wait list may
// hold older ones).
func (t *Task) Waiting(seq uint64) bool { return t.state == taskParked && t.seq == seq }

// Wake ends wait seq of t, which goes to the back of the run queue; the
// function it waited in gets v and err from Resumed. It reports false for
// a stale wait (t no longer waits in it).
func (vm *VM) Wake(t *Task, seq uint64, v value.Value, err error) bool {
	if !t.Waiting(seq) {
		return false
	}
	t.woken, t.wakeV, t.wakeErr = true, v, err
	vm.tasks().push(t)
	return true
}

// Resumed gives what woke the running task, if it was woken: true once
// after each wake, for the Go function that parked (called again), and
// only during that call (thread.armed).
func (vm *VM) Resumed() (value.Value, error, bool) {
	if vm.sched == nil || !vm.th.armed {
		return value.NilValue, nil, false
	}
	t := vm.CurrentTask()
	v, err, ok := t.wakeV, t.wakeErr, t.woken
	vm.disarm()
	return v, err, ok
}

// disarm drops what woke the running task (see thread.armed).
func (vm *VM) disarm() {
	if th := vm.th; th.armed {
		th.armed = false
		if t := th.task; t != nil {
			t.woken, t.wakeV, t.wakeErr = false, value.NilValue, nil
			if b := t.holds; b != nil {
				t.holds = nil
				vm.release(b)
			}
		}
	}
}

// WakeAt wakes t from wait seq at time at, with v.
func (vm *VM) WakeAt(t *Task, seq uint64, at time.Time, v value.Value) {
	s := vm.tasks()
	if len(s.timers) >= max(s.limit, 64) {
		// Drop the timers of waits that are over (a cancelled sleep, an alt
		// that a channel ended), so that alt with a long timeout in a loop
		// does not keep one each: as add does for wait lists.
		s.timers = slices.DeleteFunc(s.timers, func(tm timer) bool { return !tm.t.Waiting(tm.seq) })
		heap.Init(&s.timers)
		s.limit = 2 * len(s.timers)
	}
	heap.Push(&s.timers, timer{at: at, t: t, seq: seq, v: v})
}

// dropStale drops the first timers while their waits are over, so that
// they keep no one waiting for them (idle, and the deadlock checks).
func (s *sched) dropStale() {
	for len(s.timers) > 0 && !s.timers[0].t.Waiting(s.timers[0].seq) {
		heap.Pop(&s.timers)
	}
}

// Yield lets the other ready tasks run first: the running task goes to the
// back of the run queue. A Go function returns its error (ErrPark).
func (vm *VM) Yield() error {
	if _, _, ok := vm.Resumed(); ok {
		return nil
	}
	seq, err := vm.Park()
	if err != nil {
		return err
	}
	vm.Wake(vm.CurrentTask(), seq, value.NilValue, nil)
	return ErrPark
}

// Join waits for t to end, and gives its result, or throws the exception
// that ended it.
func (vm *VM) Join(t *Task) (value.Value, error) {
	if _, err, ok := vm.Resumed(); ok && err != nil {
		return value.NilValue, err // cancelled while waiting
	}
	cur := vm.CurrentTask()
	if t == cur {
		return value.NilValue, value.Errorf(value.ValueError, "task %d (%s) cannot join itself", t.id, t.name)
	}
	if t.state == taskDone {
		t.joined = true
		if t.err != nil {
			return value.NilValue, t.err
		}
		return t.result, nil
	}
	seq, err := vm.Park()
	if err != nil {
		return value.NilValue, err
	}
	t.joiners = append(t.joiners, waiter{cur, seq})
	return value.NilValue, ErrPark
}

// Cancel cancels t: a CancelledError in t at its next wait (at once if it
// waits now). A task that has not started ends without running.
func (vm *VM) Cancel(t *Task) {
	t.asked = true
	switch {
	case t.state == taskDone:
	case t.state == taskParked:
		vm.Wake(t, t.seq, value.NilValue, vm.cancelled(t))
	case !t.started && t != vm.tasks().main:
		vm.finish(t, value.NilValue, vm.wrap(vm.cancelled(t)).(*RuntimeError))
	default:
		t.cancel = true
	}
}

// WaitAll waits (in main) until all other tasks have ended.
func (vm *VM) WaitAll() error {
	if _, err, ok := vm.Resumed(); ok {
		return err
	}
	s := vm.tasks()
	cur := vm.CurrentTask()
	if cur != s.main {
		return value.Errorf(value.ValueError, "task::wait: only main can wait for all tasks (task %d (%s) is not main)", cur.id, cur.name)
	}
	if s.live == 0 {
		return nil
	}
	if _, err := vm.Park(); err != nil {
		return err
	}
	cur.waitsAll = true
	return ErrPark
}

// finish ends t with result or err, and wakes the tasks that wait for it.
func (vm *VM) finish(t *Task, result value.Value, err *RuntimeError) {
	s := vm.tasks()
	t.state, t.result, t.err = taskDone, result, err
	t.th, t.fn, t.args = nil, value.NilValue, nil
	s.live--
	delete(s.alive, t.id)
	for _, w := range t.joiners {
		vm.Wake(w.t, w.seq, value.NilValue, nil)
	}
	t.joiners = nil
	if err != nil && !t.joined && !(t.asked && err.Kind == "CancelledError") {
		s.failed = append(s.failed, t) // (not a task that ended as it was asked to)
	}
	if s.live == 0 && s.main.waitsAll {
		s.main.waitsAll = false
		vm.Wake(s.main, s.main.seq, value.NilValue, nil)
	}
}

// runTask runs t until it waits or ends. A fatal error ends the program:
// it is returned.
func (vm *VM) runTask(t *Task) error {
	prev := vm.th
	vm.th = t.th
	t.state = taskRunning
	t.th.armed = t.woken
	defer func() { vm.th = prev }()
	var r value.Value
	var err error
	if !t.started {
		th := t.th
		th.sp = 0
		vm.ensure(len(t.args) + 1)
		th.stack[0] = t.fn
		th.sp = 1 + copy(th.stack[1:], t.args)
		th.execs, th.entryCalls = 1, th.calls // a Go function it calls directly may wait (task::spawn(task::sleep, 1))
		err = vm.callValue(len(t.args))
		th.execs = 0
		switch {
		case err == ErrPark:
			return nil // not started: it calls fn again
		case err != nil:
			err = vm.wrap(err)
		case len(th.frames) == 0: // a Go function: done
			r = th.stack[th.sp-1]
		default:
			t.started = true
			r, err = vm.execute(0)
		}
	} else {
		r, err = vm.execute(0)
	}
	if err == ErrPark {
		return nil
	}
	if err != nil {
		re := err.(*RuntimeError)
		if re.Fatal {
			return re
		}
		vm.finish(t, value.NilValue, re)
		return nil
	}
	vm.finish(t, r, nil)
	return nil
}

// waitHere runs the other tasks while the running task waits in place
// (see the top of this file: main, or a task inside a call from Go),
// until it is woken and its turn comes; the instruction it waits at then
// runs again. Tasks that wait in place under it are set aside until it
// returns. When nothing can run and no timer is set, nothing could wake
// it: a DeadlockError in its wait.
func (vm *VM) waitHere() error {
	s := vm.tasks()
	me := vm.CurrentTask()
	me.inPlace = true
	s.inPlace = append(s.inPlace, me)
	var under []*Task // woken, but waiting in place under me
	defer func() {
		me.inPlace = false
		s.inPlace = s.inPlace[:len(s.inPlace)-1]
		s.pushFront(under)
	}()
	for {
		vm.poll()
		t := s.pop()
		switch {
		case t == me:
			me.state = taskRunning
			me.th.armed = me.woken
			return nil
		case t != nil && t.inPlace:
			under = append(under, t)
			continue
		case t != nil:
			if err := vm.runTask(t); err != nil {
				return err
			}
			continue
		}
		if s.canWake(me) {
			if err := vm.idle(); err != nil {
				return err
			}
			continue
		}
		if me.state == taskParked {
			vm.Wake(me, me.seq, value.NilValue, vm.deadlockOver(me, under))
			continue
		}
		return nil // (me is not waiting: nothing to do)
	}
}

// canWake reports whether a timer or the end of an Await could still make
// a task run that can run while me waits in place: me, or one that does
// not wait in place under me (those wait for me's wait to end anyway).
func (s *sched) canWake(me *Task) bool {
	s.dropStale()
	stuck := func(t *Task) bool { return t.inPlace && t != me }
	for _, tm := range s.timers {
		if tm.t.Waiting(tm.seq) && !stuck(tm.t) {
			return true
		}
	}
	pending := s.pending
	for _, t := range s.inPlace {
		if stuck(t) {
			pending -= t.awaits
		}
	}
	return pending > 0
}

// deadlockOver is the DeadlockError of me, which waits in place, when
// nothing can run but the tasks under it.
func (vm *VM) deadlockOver(me *Task, under []*Task) error {
	if len(under) == 0 {
		return vm.deadlock()
	}
	names := make([]string, len(under))
	for i, t := range under {
		names[i] = fmt.Sprintf("%d (%s)", t.id, t.name)
	}
	return value.Errorf("DeadlockError", "task %d (%s) waits inside a call from Go, and the tasks that could run (%s) wait in calls from Go under it: they go on only after its wait", me.id, me.name, strings.Join(names, ", "))
}

func (vm *VM) deadlock() error {
	s := vm.tasks()
	if s.live == 0 {
		return value.Errorf("DeadlockError", "main waits, and there is no other task that could wake it")
	}
	return value.Errorf("DeadlockError", "all tasks wait, and nothing can wake them (%d besides main)", s.live)
}

// fireTimers wakes the tasks whose time has come, and gives the first it
// woke (nil if none still waited).
func (vm *VM) fireTimers() (first *Task) {
	s := vm.sched
	now := time.Now()
	for len(s.timers) > 0 && !s.timers[0].at.After(now) {
		tm := heap.Pop(&s.timers).(timer)
		if vm.Wake(tm.t, tm.seq, tm.v, nil) && first == nil {
			first = tm.t
		}
	}
	return first
}

// flush writes out buffered output before the VM waits, as the waits of
// modules do (native.Flush).
func (vm *VM) flush() {
	for _, w := range []io.Writer{vm.stdout, vm.stderr} {
		if f, ok := w.(interface{ Flush() error }); ok {
			f.Flush()
		}
	}
}

// RunTasks runs the tasks until all have ended (with WaitTasks, when main
// returns). Tasks that wait for ever give a DeadlockError.
func (vm *VM) RunTasks() error {
	if vm.sched == nil {
		return nil
	}
	s := vm.sched
	prev := vm.th
	vm.th = vm.root
	defer func() { vm.th = prev }()
	for s.live > 0 {
		vm.poll()
		t := s.pop()
		if t != nil {
			if err := vm.runTask(t); err != nil {
				return err
			}
			continue
		}
		s.dropStale()
		if len(s.timers) > 0 || s.pending > 0 {
			if err := vm.idle(); err != nil {
				return err
			}
			continue
		}
		return vm.wrap(vm.deadlock())
	}
	return nil
}

// reportFailed writes the exceptions that ended tasks nobody joined to w,
// once each.
func (vm *VM) reportFailed(w io.Writer) {
	if vm.sched == nil {
		return
	}
	for _, t := range vm.sched.failed {
		if !t.joined {
			t.joined = true
			fmt.Fprintf(w, "task %d (%s) failed: %s\n", t.id, t.name, t.err.Error())
		}
	}
	vm.sched.failed = nil
}

// VM is the interpreter the task belongs to.
func (t *Task) VM() *VM { return t.vm }

// TaskAlive reports whether task id has not ended (main always has
// not).
func (vm *VM) TaskAlive(id int) bool {
	if vm.sched == nil || id == 0 {
		return true
	}
	_, ok := vm.sched.alive[id]
	return ok
}

// TaskView is what a debugger shows of a task.
type TaskView struct {
	ID      int
	Name    string
	State   string       // "running", "ready", "waiting" or "not started"
	Current bool         // it is the task that runs now
	Frames  []DebugFrame // its calls, outermost first (none before it starts)
}

// CurrentTaskInfo gives the number and name of the task that runs, and
// false while the program has made no task (nor waited as one).
func (vm *VM) CurrentTaskInfo() (id int, name string, ok bool) {
	if vm.sched == nil {
		return 0, "", false
	}
	t := vm.CurrentTask()
	return t.id, t.name, true
}

// TaskList gives the tasks that have not ended, main first, then by
// number; nil while the program has made no task.
func (vm *VM) TaskList() []TaskView {
	s := vm.sched
	if s == nil {
		return nil
	}
	cur := vm.CurrentTask()
	seen := map[*Task]bool{}
	var ts []*Task
	add := func(t *Task) {
		if t != nil && !seen[t] && t.state != taskDone {
			seen[t] = true
			ts = append(ts, t)
		}
	}
	add(s.main)
	add(cur)
	for _, t := range s.runq[s.head:] {
		add(t)
	}
	for _, t := range s.alive {
		add(t)
	}
	slices.SortFunc(ts, func(a, b *Task) int { return a.id - b.id })
	out := make([]TaskView, len(ts))
	for i, t := range ts {
		state := map[taskState]string{taskReady: "ready", taskRunning: "running", taskParked: "waiting"}[t.state]
		switch {
		case t == cur:
			state = "running"
		case t == s.main && t.state == taskRunning:
			state = "waiting" // for a task it runs (main runs the others while it waits)
		case !t.started:
			state = "not started"
		}
		out[i] = TaskView{ID: t.id, Name: t.name, State: state, Current: t == cur, Frames: framesOf(t.th)}
	}
	return out
}

// InTask runs f with task id's thread as the VM's, so that Frames, Vars,
// SetVar and the debugger's expressions look at that task; for a debugger,
// while the program is stopped (in Debug or DebugUncaught). It reports
// false, without calling f, when there is no such task that has not ended.
func (vm *VM) InTask(id int, f func()) bool {
	var th *thread
	switch {
	case vm.sched == nil && id == 0:
		th = vm.th
	case vm.sched == nil:
		return false
	case vm.CurrentTask().id == id:
		th = vm.th
	case id == 0:
		th = vm.sched.main.th
	default:
		if t := vm.sched.alive[id]; t != nil {
			th = t.th
		}
	}
	if th == nil {
		return false
	}
	prev := vm.th
	vm.th = th
	defer func() { vm.th = prev }()
	f()
	return true
}
