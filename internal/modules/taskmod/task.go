// Package taskmod is the native module "task": cooperative tasks (green
// threads) in one interpreter, and channels between them (TODO.md Q121,
// docs/future.md §16).
//
//	use task;
//	worker(ch, n) { for (local i = 0; i < n; i++) ch->send(i); ch->close(); }
//	main() {
//	    local ch = task::chan();
//	    local t = task::spawn(worker, ch, 3);
//	    for (local v in ch) println(v);   // 0 1 2
//	    t->join();
//	}
//
// A task runs until it waits (a channel, task::sleep, join, task::pass);
// then the next ready one runs, in the order they became ready. All run on
// the interpreter's goroutine: code between two waits is never interrupted
// by another task. The scheduler is in internal/vm (task.go); this module
// gives it its Kukel names, and holds the channels.
package taskmod

import (
	"fmt"
	"time"

	"github.com/maarten-boot/kukel/internal/native"
	"github.com/maarten-boot/kukel/internal/value"
	"github.com/maarten-boot/kukel/internal/vm"
)

// Task is the class of tasks (from task::spawn and task::current).
var Task = &native.Class{
	Name: "Task",
	Methods: map[string]value.NativeMethod{
		"join": taskMethod("join", 0, 0, func(m *vm.VM, t *vm.Task, a native.Args) (value.Value, error) { return m.Join(t) }),
		"cancel": taskMethod("cancel", 0, 0, func(m *vm.VM, t *vm.Task, a native.Args) (value.Value, error) {
			m.Cancel(t)
			return value.NilValue, nil
		}),
		"done": taskMethod("done", 0, 0, func(m *vm.VM, t *vm.Task, a native.Args) (value.Value, error) { return value.MakeBool(t.Done()), nil }),
		"id": taskMethod("id", 0, 0, func(m *vm.VM, t *vm.Task, a native.Args) (value.Value, error) {
			return value.MakeInt(int64(t.ID())), nil
		}),
		"name": taskMethod("name", 0, 0, func(m *vm.VM, t *vm.Task, a native.Args) (value.Value, error) { return value.MakeString(t.Name()), nil }),
	},
	Show: func(o *value.ObjectObj) string {
		if t, ok := o.State.(*vm.Task); ok {
			return fmt.Sprintf("task::Task(%d %s)", t.ID(), t.Name())
		}
		return "task::Task()"
	},
}

// Chan is the class of channels (from task::chan).
var Chan = &native.Class{
	Name: "Chan",
	Methods: map[string]value.NativeMethod{
		"send": chanMethod("send", 1, 1, func(m *vm.VM, c *channel, a native.Args) (value.Value, error) {
			return value.NilValue, c.send(m, a.V[0])
		}),
		"trysend": chanMethod("trysend", 1, 1, func(m *vm.VM, c *channel, a native.Args) (value.Value, error) {
			ok, err := c.offer(m, "trysend", a.V[0])
			return value.MakeBool(ok), err
		}),
		"recv":   chanMethod("recv", 0, 0, func(m *vm.VM, c *channel, a native.Args) (value.Value, error) { return c.recv(m) }),
		"close":  chanMethod("close", 0, 0, func(m *vm.VM, c *channel, a native.Args) (value.Value, error) { c.close(m); return value.NilValue, nil }),
		"closed": chanMethod("closed", 0, 0, func(m *vm.VM, c *channel, a native.Args) (value.Value, error) { return value.MakeBool(c.closed), nil }),
		"len": chanMethod("len", 0, 0, func(m *vm.VM, c *channel, a native.Args) (value.Value, error) {
			return value.MakeInt(int64(len(c.buf))), nil
		}),
		"cap": chanMethod("cap", 0, 0, func(m *vm.VM, c *channel, a native.Args) (value.Value, error) {
			return value.MakeInt(int64(c.cap)), nil
		}),
		"iter": chanMethod("iter", 0, 0, func(m *vm.VM, c *channel, a native.Args) (value.Value, error) {
			return m.NewGenerator("task::Chan::iter", func() (value.Value, bool, error) {
				v, more, err := c.next(m)
				return v, more, err
			})
		}),
	},
	Show: func(o *value.ObjectObj) string {
		if c, ok := o.State.(*channel); ok {
			return fmt.Sprintf("task::Chan(%d/%d)", len(c.buf), c.cap)
		}
		return "task::Chan()"
	},
}

func init() {
	native.Register(&native.Module{
		Name: "task",
		Doc:  "cooperative tasks in one interpreter, and channels between them",
		Funcs: map[string]native.Func{
			"spawn":   spawn,
			"current": current,
			"pass":    pass,
			"sleep":   sleep,
			"chan":    newChan,
			"alt":     alt,
			"wait":    wait,
		},
		Classes: []*native.Class{Task, Chan},
	})
}

// machine gives the VM a function of this module runs in.
func machine(env value.Env) (*vm.VM, error) {
	m, ok := env.(*vm.VM)
	if !ok {
		return nil, value.Errorf(value.InternalError, "task: not an interpreter")
	}
	return m, nil
}

// object gives the Kukel object of t, making it the first time.
func object(t *vm.Task) value.Value {
	if t.Obj.IsNil() {
		t.Obj = Task.Object(t)
	}
	return t.Obj
}

func taskMethod(name string, min, max int, fn func(m *vm.VM, t *vm.Task, a native.Args) (value.Value, error)) value.NativeMethod {
	full := "task::Task::" + name
	return func(env value.Env, this *value.ObjectObj, args []value.Value) (value.Value, error) {
		a, err := native.Check(full, args, min, max)
		if err != nil {
			return value.NilValue, err
		}
		m, err := machine(env)
		if err != nil {
			return value.NilValue, err
		}
		t, ok := this.State.(*vm.Task)
		if !ok {
			return value.NilValue, a.Errorf(value.TypeError, "this object is not a task (tasks come from task::spawn and task::current)")
		}
		if t.VM() != m {
			return value.NilValue, a.Errorf(value.TypeError, "this task belongs to another interpreter")
		}
		return fn(m, t, a)
	}
}

func chanMethod(name string, min, max int, fn func(m *vm.VM, c *channel, a native.Args) (value.Value, error)) value.NativeMethod {
	full := "task::Chan::" + name
	return func(env value.Env, this *value.ObjectObj, args []value.Value) (value.Value, error) {
		a, err := native.Check(full, args, min, max)
		if err != nil {
			return value.NilValue, err
		}
		m, err := machine(env)
		if err != nil {
			return value.NilValue, err
		}
		c, ok := this.State.(*channel)
		if !ok {
			return value.NilValue, a.Errorf(value.TypeError, "this object is not a channel (channels come from task::chan)")
		}
		if c.vm != m {
			return value.NilValue, a.Errorf(value.TypeError, "this channel belongs to another interpreter (a worker? use its send and receive)")
		}
		return fn(m, c, a)
	}
}

// spawn is task::spawn(f, args...).
func spawn(env value.Env, args []value.Value) (value.Value, error) {
	a, err := native.Check("task::spawn", args, 1, -1)
	if err != nil {
		return value.NilValue, err
	}
	switch args[0].Kind() {
	case value.Function, value.Closure, value.BoundMethod, value.Builtin:
	default:
		return value.NilValue, a.TypeError(0, "a function")
	}
	m, err := machine(env)
	if err != nil {
		return value.NilValue, err
	}
	return object(m.Spawn(args[0], args[1:])), nil
}

// current is task::current().
func current(env value.Env, args []value.Value) (value.Value, error) {
	if _, err := native.Check("task::current", args, 0, 0); err != nil {
		return value.NilValue, err
	}
	m, err := machine(env)
	if err != nil {
		return value.NilValue, err
	}
	return object(m.CurrentTask()), nil
}

// pass is task::pass(): the other ready tasks run first (yield is a keyword).
func pass(env value.Env, args []value.Value) (value.Value, error) {
	if _, err := native.Check("task::pass", args, 0, 0); err != nil {
		return value.NilValue, err
	}
	m, err := machine(env)
	if err != nil {
		return value.NilValue, err
	}
	return value.NilValue, m.Yield()
}

// sleep is task::sleep(seconds): the task waits, the others run.
func sleep(env value.Env, args []value.Value) (value.Value, error) {
	a, err := native.Check("task::sleep", args, 1, 1)
	if err != nil {
		return value.NilValue, err
	}
	m, err := machine(env)
	if err != nil {
		return value.NilValue, err
	}
	if _, err, ok := m.Resumed(); ok {
		return value.NilValue, err
	}
	d, err := a.Seconds(0, "a time to sleep")
	if err != nil {
		return value.NilValue, err
	}
	if d == 0 {
		return value.NilValue, m.Yield()
	}
	seq, err := m.Park()
	if err != nil {
		return value.NilValue, err
	}
	m.WakeAt(m.CurrentTask(), seq, time.Now().Add(d), value.NilValue)
	return value.NilValue, vm.ErrPark
}

// wait is task::wait([code]): main waits until all other tasks have
// ended, then gives code (return task::wait(); in main).
func wait(env value.Env, args []value.Value) (value.Value, error) {
	if _, err := native.Check("task::wait", args, 0, 1); err != nil {
		return value.NilValue, err
	}
	m, err := machine(env)
	if err != nil {
		return value.NilValue, err
	}
	if err := m.WaitAll(); err != nil {
		return value.NilValue, err
	}
	if len(args) == 1 {
		return args[0], nil
	}
	return value.NilValue, nil
}

// ----------------------------------------------------------------------
// Channels

// channel is a task::Chan: a queue of at most cap values (0: a send waits
// for a receiver), with the tasks that wait to send or receive.
type channel struct {
	vm     *vm.VM
	cap    int
	buf    []value.Value
	closed bool
	recvq  []waiter // waiting receivers (alt too)
	sendq  []waiter // waiting senders, with their values
}

// waiter is a task waiting on a channel: a receiver (idx < 0), a receiver
// in alt (idx: the channel's place in alt's vector), or a sender with v.
type waiter struct {
	t   *vm.Task
	seq uint64
	idx int
	v   value.Value
}

// delivered is what a receiver gets for v: v, or for alt [idx, v].
func (w waiter) delivered(v value.Value) value.Value {
	if w.idx < 0 {
		return v
	}
	return value.MakeVector([]value.Value{value.MakeInt(int64(w.idx)), v})
}

// newChan is task::chan([capacity]).
func newChan(env value.Env, args []value.Value) (value.Value, error) {
	a, err := native.Check("task::chan", args, 0, 1)
	if err != nil {
		return value.NilValue, err
	}
	m, err := machine(env)
	if err != nil {
		return value.NilValue, err
	}
	n := int64(0)
	if a.Has(0) {
		if n, err = a.Int(0); err != nil {
			return value.NilValue, err
		}
		if n < 0 || n > 1<<30 {
			return value.NilValue, a.Errorf(value.ValueError, "the capacity %d is not from 0 to 2**30", n)
		}
	}
	return Chan.Object(&channel{vm: m, cap: int(n)}), nil
}

// add puts w in q, first dropping the waits that are over (alt leaves its
// wait in every channel it waited on) when q is full: so each wait is
// looked at about once (a look at every add made 100 000 tasks waiting on
// one channel take a minute).
func add(q []waiter, w waiter) []waiter {
	if len(q) >= 16 && len(q) == cap(q) {
		live := q[:0]
		for _, x := range q {
			if x.t.Waiting(x.seq) {
				live = append(live, x)
			}
		}
		clear(q[len(live):])
		q = live
	}
	return append(q, w)
}

// take gives the next value without waiting, if there is one: from the
// buffer (refilled from a waiting sender) or from a waiting sender.
func (c *channel) take(m *vm.VM) (value.Value, bool) {
	if len(c.buf) > 0 {
		v := c.buf[0]
		c.buf[0] = value.NilValue
		c.buf = c.buf[1:]
		for len(c.sendq) > 0 {
			w := c.sendq[0]
			c.sendq[0] = waiter{}
			c.sendq = c.sendq[1:]
			if m.Wake(w.t, w.seq, value.NilValue, nil) {
				c.buf = append(c.buf, w.v)
				break
			}
		}
		return v, true
	}
	for len(c.sendq) > 0 {
		w := c.sendq[0]
		c.sendq[0] = waiter{}
		c.sendq = c.sendq[1:]
		if m.Wake(w.t, w.seq, value.NilValue, nil) {
			return w.v, true
		}
	}
	return value.NilValue, false
}

// send is Chan::send(x): to a waiting receiver, else into the buffer, else
// the task waits until a receiver takes x.
func (c *channel) send(m *vm.VM, x value.Value) error {
	if _, err, ok := m.Resumed(); ok {
		return err // taken (or the channel was closed, or the task cancelled)
	}
	if ok, err := c.offer(m, "send", x); ok || err != nil {
		return err
	}
	seq, err := m.Park()
	if err != nil {
		return err
	}
	c.sendq = add(c.sendq, waiter{t: m.CurrentTask(), seq: seq, idx: -1, v: x})
	return vm.ErrPark
}

// offer gives x to a waiting receiver, else puts it into the buffer, and
// reports whether it could without waiting: Chan::trysend(x), and the
// first part of send. A closed channel is a ValueError of method.
func (c *channel) offer(m *vm.VM, method string, x value.Value) (bool, error) {
	if c.closed {
		return false, value.Errorf(value.ValueError, "task::Chan::%s: the channel is closed", method)
	}
	for len(c.recvq) > 0 {
		w := c.recvq[0]
		c.recvq[0] = waiter{}
		c.recvq = c.recvq[1:]
		if m.Wake(w.t, w.seq, w.delivered(x), nil) {
			return true, nil
		}
	}
	if len(c.buf) < c.cap {
		c.buf = append(c.buf, x)
		return true, nil
	}
	return false, nil
}

// recv is Chan::recv(): the next value, waiting for one; nil once the
// channel is closed and empty.
func (c *channel) recv(m *vm.VM) (value.Value, error) {
	v, _, err := c.next(m)
	return v, err
}

// next is recv that also tells the end (closed and empty) apart: for a
// for-each loop over the channel.
func (c *channel) next(m *vm.VM) (value.Value, bool, error) {
	if v, err, ok := m.Resumed(); ok {
		if err != nil {
			return value.NilValue, false, err
		}
		if v.Kind() == value.Internal { // the end (closeMark)
			return value.NilValue, false, nil
		}
		return v, true, nil
	}
	if v, ok := c.take(m); ok {
		return v, true, nil
	}
	if c.closed {
		return value.NilValue, false, nil
	}
	seq, err := m.Park()
	if err != nil {
		return value.NilValue, false, err
	}
	c.recvq = add(c.recvq, waiter{t: m.CurrentTask(), seq: seq, idx: -1})
	return value.NilValue, false, vm.ErrPark
}

// closeMark is what a waiting receiver gets when the channel closes: the
// end of a for-each loop, nil for recv.
var closeMark = value.MakeInternal(struct{}{})

// close is Chan::close(): no more sends; the receivers waiting get the end
// (nil), the senders waiting a ValueError.
func (c *channel) close(m *vm.VM) {
	if c.closed {
		return
	}
	c.closed = true
	for _, w := range c.recvq {
		if w.idx < 0 {
			m.Wake(w.t, w.seq, closeMark, nil)
		} else {
			m.Wake(w.t, w.seq, w.delivered(value.NilValue), nil)
		}
	}
	for _, w := range c.sendq {
		m.Wake(w.t, w.seq, value.NilValue, value.Errorf(value.ValueError, "task::Chan::send: the channel was closed"))
	}
	c.recvq, c.sendq = nil, nil
}

// alt is task::alt(chans [, timeout]): the first value of any of the
// channels, as [index, value]; a closed channel gives [index, nil]. With
// a timeout (seconds) and no value by then, [nil, nil]; 0 does not wait.
func alt(env value.Env, args []value.Value) (value.Value, error) {
	a, err := native.Check("task::alt", args, 1, 2)
	if err != nil {
		return value.NilValue, err
	}
	m, err := machine(env)
	if err != nil {
		return value.NilValue, err
	}
	if v, err, ok := m.Resumed(); ok {
		return v, err
	}
	if args[0].Kind() != value.Vector {
		return value.NilValue, a.TypeError(0, "a vector of task::Chan")
	}
	elems := args[0].AsVector().Elems
	chans := make([]*channel, len(elems))
	for i, e := range elems {
		if !Chan.Is(e) {
			return value.NilValue, a.Errorf(value.TypeError, "element %d of argument 1 must be a task::Chan, not %s", i+1, native.TypeName(e))
		}
		if chans[i] = e.AsObject().State.(*channel); chans[i].vm != m {
			return value.NilValue, a.Errorf(value.TypeError, "element %d of argument 1 belongs to another interpreter", i+1)
		}
	}
	timeout := time.Duration(-1)
	if a.Has(1) && !args[1].IsNil() {
		if timeout, err = a.Seconds(1, "a usable timeout"); err != nil {
			return value.NilValue, err
		}
	}
	none := value.MakeVector([]value.Value{value.NilValue, value.NilValue})
	for i, c := range chans {
		w := waiter{idx: i}
		if v, ok := c.take(m); ok {
			return w.delivered(v), nil
		}
		if c.closed {
			return w.delivered(value.NilValue), nil
		}
	}
	if timeout == 0 {
		return none, nil
	}
	if len(chans) == 0 && timeout < 0 {
		return value.NilValue, a.Errorf(value.ValueError, "no channels and no timeout: it would wait for ever")
	}
	seq, err := m.Park()
	if err != nil {
		return value.NilValue, err
	}
	t := m.CurrentTask()
	for i, c := range chans {
		c.recvq = add(c.recvq, waiter{t: t, seq: seq, idx: i})
	}
	if timeout > 0 {
		m.WakeAt(t, seq, time.Now().Add(timeout), none)
	}
	return value.NilValue, vm.ErrPark
}
