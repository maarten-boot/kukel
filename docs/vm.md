# The Kukel virtual machine and bytecode

This document specifies how Kukel programs are compiled and executed: the
values, the program image, the execution model of the stack machine, every
instruction, how the compiler translates the language's constructs, the
`.kkc` file format and what the loader guarantees.

It describes bytecode format version **13** (introduced in kukel v1.6). The language
itself is described in [reference.md](reference.md), its grammar in
[syntax.ebnf](../syntax.ebnf).

Contents:

1. [Overview](#1-overview)
2. [Values](#2-values)
3. [The program image](#3-the-program-image)
4. [Execution model](#4-execution-model)
5. [Instruction set](#5-instruction-set)
6. [How the compiler translates programs](#6-how-the-compiler-translates-programs)
7. [The .kkc file format](#7-the-kkc-file-format)
8. [Loading: the verifier and run-time guards](#8-loading-the-verifier-and-run-time-guards)

---

## 1. Overview

```
source files ──loader (lexer, parser)──▶ syntax trees ──compiler──▶ program image ──VM──▶ run
                                                                           │    ▲
                                                               Encode      ▼    │ Decode + Verify
                                                                       .kkc file
```

| Package | Role |
|---|---|
| `cmd/kukel` | the command: `run`, `check`, `build`, `exec`, `disasm`, ... (uses `VM.Run`) |
| `internal/lexer`, `internal/parser`, `internal/ast` | source text to syntax trees |
| `internal/loader` | reads the program's files and the modules they use (`use`), in compile order |
| `kukel` (repository root) | the public Go API for embedding ([embedding.md](embedding.md)) |
| `internal/token`, `internal/diag` | token kinds and source positions; the error type all stages share |
| `internal/compiler` | name resolution, the language's rules, constant evaluation, code generation; the prelude |
| `internal/bytecode` | instructions, the program image, `.kkc` encoding and decoding, the verifier, the disassembler |
| `internal/vm` | the stack machine |
| `internal/value` | run-time values and the semantics of the operators |
| `internal/builtins` | built-in functions |
| `internal/native`, `internal/modules/...` | modules written in Go (`db`, `encoding`, `events`, `fs`, `json`, `p9`, `re`, `strings`, `term`, `time`, `toml`, `utf8`, `uuid`, `worker`, `zmq`) and their native classes |

The compiler checks everything the language requires at compile time; the
VM checks the rest at run time and turns every failure into a Kukel
exception. A program image from the compiler, or from a `.kkc` file that
passed the verifier, cannot crash the VM (section 8).

---

## 2. Values

A value is a small struct: a kind, 64 bits of payload (the bits of a bool,
int or float; a string's length) and a reference to an object (a vector,
map, ...; a Go interface value, two words). Numbers, booleans and strings
made from existing bytes never allocate a box.

| Kind | Payload | Notes |
|---|---|---|
| nil | — | the zero value; slots and data members start as nil |
| bool | 0 or 1 | |
| int | int64 | arithmetic wraps around |
| float | IEEE-754 bits | |
| decimal | a coefficient that fits in an int64 and a `*decScale` (its scale, a pointer into a fixed table), or a `*decBig` (a `math/big` coefficient and the scale) | base 10, exact; the first form does not allocate (`internal/value/decimal.go`) |
| string | length; a `*byte` to its first byte, or the `*strBuf` of a concatenation | immutable bytes; see below |
| vector | `*VectorObj` (a slice) | shared, mutable |
| map | `*MapObj` | insertion-ordered; keys normalized so 1, 1.0 and 1d are one key |
| function | `*bytecode.Function` | a top-level or static member function |
| closure | `*ClosureObj` | function + captured cells + `this` |
| builtin | `*BuiltinObj` | a Go function (a built-in, or a function of a native module) |
| class | `*ClassObj` | run-time class (section 4.7) |
| object | `*ObjectObj` | class + data member slots; an object of a native class holds a Go value instead (`State`), one of a Kukel class derived from a native class both |
| bound method | object + method | the value of `p->m` |
| *iterator* | internal | state of a for-each loop, only in hidden slots |
| *cell* | internal | a captured variable, only in slots (section 4.8) |
| *internal* | internal | a pending exception, only in hidden slots (section 4.9) |

The last three never reach a Kukel program.

**Strings** are immutable. A string made from Go (a literal, `str`, a
built-in's result) points at its bytes, so making the value does not
allocate. A concatenation result lives in a growable buffer (`strBuf`):
concatenating onto the string that ends at the buffer's end appends to the
buffer, so `s += x` in a loop does not copy `s` each time; other strings in
the buffer are prefixes of it and never change. A string sent to a worker
is copied out of the buffer (`value.Detached`), since the buffer belongs to
its interpreter.

The operators' semantics
(arithmetic, comparison, equality, truthiness, conversion to text) are in
`internal/value` and shared by the VM and the compiler's constant
evaluation; [reference.md](reference.md) describes them.

---

## 3. The program image

`bytecode.Program` is what the compiler produces, what a `.kkc` file holds,
and what the VM runs:

| Part | Contents |
|---|---|
| `Globals` | the global slots: name and kind (variable, function, built-in, class, native) and, for functions and classes, an index into `Funcs` or `Classes`. A *native* global is a function, static member function or class of a module written in Go, named by its qualified name (`json::encode`, `time::Time::parse`, `time::Time`). Names of a module's top-level names are qualified (`geometry::hypot`) |
| `Classes` | name (`module::Class` for a class of a module), base class index (a base always comes before its derived classes) or the qualified name of a native base class (`Native`), own data members, own static data members, own member functions (name, static flag, function index or −1 if declared but not defined) |
| `Funcs` | all functions: top-level functions, member functions, function literals, and the `<init>` functions of files other than the program's first (below) |
| `Init` | the function that runs the global initializers: those of the program's first file itself, and for each run of initializers of another file (a module, a second program file) a call of that file's `<init>` function in `Funcs`, so that positions name the right file |
| `Main` | the global index of `main` |

A **function** (`bytecode.Function`) has:

| Field | Meaning |
|---|---|
| `FuncName`, `File`, `Line` | for traces: `main`, `Shape::area`, `main/fn@12` |
| `NumParams`, `NumOptional`, `HasRest` | required parameters, optional ones (with defaults), a rest parameter |
| `NumSlots` | parameters + locals + hidden slots (slot numbers are reused by sibling blocks) |
| `MaxStack` | the deepest the operand stack gets above the slots |
| `Code` | the instructions (section 5) |
| `Consts` | constants: nil, booleans, ints, floats, strings |
| `Lines` | (pc, line) pairs: from that pc on, the code belongs to that source line. A pair the compiler marks `Cont` continues its line (the dispatch of a `switch`, after the body): the debugger does not stop there (not in files) |
| `SlotNames` | names of the slots, for the disassembler (`i/w`: a slot two blocks share) |
| `Locals` | for the debugger: each named parameter and local with its slot and the code where it is in scope, from after its initialization to the end of its block; set by the compiler, not in files (the debugger runs from source) |
| `Upvalues` | for a function literal: where each captured cell comes from (section 4.8) |
| `NumCaches` | the number of inline cache slots its member instructions use (section 4.10) |
| `Tables` | the jump tables of its `SWITCH_TABLE` instructions: the first int and a target per int (section 6.8) |
| `Saved` | in a copy the debugger made: the instructions its `BREAK`s replaced, by pc (section 4.12); never in files |
| `Index` | its position in `Funcs` (−1 for `Init`); not stored in files |

The **prelude** is Kukel source compiled in front of every program. It
defines class `Error` (data members `message`, `kind`, `trace`; constructor
`Error(message = nil, kind = nil)`), which the VM uses for runtime errors.

---

## 4. Execution model

### 4.1 State

A VM holds a **thread** (`internal/vm/thread.go`), the state of the code
it is running:

- the **value stack**, a growing array of values (it starts with 1024
  entries and doubles when a call needs more);
- the **frames**, one per active call (at most 10000: a deeper call raises
  `StackOverflowError`);
- the **handlers** of the active `try` blocks and of the `for`-each loops
  over generators (sections 4.9 and 4.14);

and what all code of the program shares:

- the **globals**, one value per global slot;
- the **classes**, built from the image at start (section 4.7), with their
  static data members;
- the **inline caches** of every function (section 4.10);
- standard input, output and error, a random source and the start time
  (for the built-ins).

Several VMs may run the same program image: everything a VM changes lives
in the VM. A VM has a main thread, and a thread for each task (module
`task`, section 4.15), run one at a time.

### 4.2 Frames and the stack

```
                      ┌──────────────┐
                      │ operands ... │  ← sp (top)
                      ├──────────────┤
 base + NumSlots      │              │
                      │ slots        │  parameters, locals, hidden slots
 base                 ├──────────────┤
 base − 1             │ callee       │  the function (or class, or receiver) being called
                      ├──────────────┤
                      │ caller's     │
                      │ operands ... │
```

A frame records: the function, its next instruction (`ip`, saved while it
calls another function), `base`, the number of arguments actually passed
(`argc`), the object `this` (or none), the closure being run (or none) and
whether it is a constructor call.

Instructions address slots relative to `base` and the operand stack
relative to `sp`. Statements leave the operand stack empty; only
expressions use it.

### 4.3 Calling convention

To call, the caller pushes the callee, then the arguments, and executes a
call instruction with the argument count. For a Kukel function:

1. The argument count is checked: at least `NumParams`, and at most
   `NumParams + NumOptional` unless `HasRest` (else `ArgumentError`, e.g.
   `f expects 1 to 3 arguments, got 0`).
2. With a rest parameter, arguments beyond the named ones are collected
   into a new vector, which goes into the rest parameter's slot (an empty
   vector when there are none).
3. Slots from the last argument up to `NumSlots` are set to nil.
4. A frame is pushed with `base` = the first argument's position.

Missing optional arguments are filled in by the callee's own code: its
prologue has, for each optional parameter `i`, `JUMP_IF_ARG i` over the code
of the default value (section 6.5). So a default runs only when the
argument is missing, and may use the parameters before it.

**Named arguments** (`box(2, label: "crate")`) are turned into positional
ones by the compiler, which knows the callee's parameters. An optional
parameter that such a call skips gets the *absent* marker (`ABSENT`, a nil
that Kukel code never sees), and the call instruction is preceded by
`NAMED_CALL`. That makes the new frame start at the function's second
entry, `NamedEntry`: a copy of the prologue (after the body) with
`JUMP_IF_GIVEN`, which counts an absent argument as missing, instead of
`JUMP_IF_ARG`; it then jumps to the code after the first prologue. Calls
without `ABSENT` run exactly as before. `ABSENT`, `NAMED_CALL` and
`JUMP_IF_GIVEN` go to the dispatch loop's `default` case (section 4.14),
so the loop has no code for them: such a call costs about 120 ns more than
a call that gives every argument by place.

Returning (`RETURN`, `RETURN_NIL`) drops the frame's slots, its operands and
the callee, and pushes the result where the callee was. A constructor
frame returns its object instead of the returned value.

What a call instruction calls:

| Callee | Effect |
|---|---|
| function | a frame without `this` |
| closure | a frame with the closure's cells and its `this` |
| bound method | the method on the bound object (a static method without `this`) |
| built-in | the Go function runs at once; its result replaces callee and arguments |
| bound method of a native class | the same, with the object as `this` (the Go function reads its Go value, `State`) |
| class | `TypeError` (use `new`) |
| anything else | `TypeError: cannot call ...` |

**Built-ins** (and member functions of native classes) receive their
arguments as a view of the stack (no copy).
They must not keep that slice after returning. A built-in can call back
into Kukel (`sort` calls its comparator): that runs a nested execution on
top of the same stack (section 4.9 explains how exceptions cross it).

### 4.4 Program start

1. Functions, built-ins, classes and native names are bound to their global
   slots (built-ins and native names by name); global variables are nil.
2. `Init` runs: the global initializers, in program order.
3. `main` is called, with one argument (a vector of the command-line
   arguments as strings) if it has any parameter.
4. If `main` returns an int, that is the exit code; else 0. An uncaught
   exception gives exit code 1; `exit(code)` ends the program at once with
   `code`.

### 4.5 Globals, locals and constants

Globals live in the VM's global array, addressed by index. Locals and
parameters live in slots. Constants (`const`) do not exist
at run time: the compiler puts their values into the code.

### 4.6 Statics and member functions

A static data member is a slot in its class's `Statics`. A static member
function is an ordinary function (a value of kind function, `LOAD_FUNC`).
A non-static member function is a function that runs with `this` set.

### 4.7 Classes and objects

At start the VM builds a run-time class for each class of the image, base
classes first:

- **data member slots**: the base class's, followed by the class's own, so
  a data member has the same slot in every derived class;
- **method table**: a copy of the base class's table, with the class's own
  member functions added or overriding (so all member functions are
  virtual, and finding one is a single lookup);
- **constructor**: the class's own non-static member function named like
  the class (for `geometry::Circle`, the part after the last `::`:
  `Circle`), or else the base class's constructor (inherited), or none;
- **statics**: the class's own static data members, all nil.

An object is its class plus an array of data member slots (all nil when
created). `new C(args)` (`NEW`) creates the object, puts it in the callee's
place and calls the constructor with `this` = the object; without a
constructor it takes no arguments. The constructor's frame returns the
object; for an `Error` (or an object of a class derived from it), that
`RETURN` first checks that `message` and `kind` are strings or nil, else
it throws a `TypeError` from the constructor's frame.

**Native classes** (written in Go, package `internal/native`) are not in the
image: a native global names them, and the VM uses the run-time class the
Go module built once, shared by all programs. Such a class has no data
members and no statics. Its member functions are Go functions:
`CALL_METHOD`, `GET_MEMBER`, `GET_MEMBER_L` and bound methods run them
like built-ins, with the object; a static one is a built-in (`p->parse` gives it). Its
constructor is a Go function that `NEW` runs at once to fill in the
object's Go value, after which `NEW` leaves the object (there is no
constructor frame). A native class without a constructor cannot be used
with `new`; its objects come from its module's functions.

**Deriving from a native class** (Kukel v0.9): a class of the image may
name a native base class by its qualified name (`Class.Native`). The VM
finds the run-time class as it finds native globals, and the derived class
starts from its method table; it adds data members of its own (the native
class has none). An object of the derived class has both its data member
slots and the Go value, which the native constructor sets: when the class
has no constructor of its own, `NEW` runs the native one; else the derived
constructor calls it with `CALL_NATIVE` (`Base::Base(...)`), as it calls
any member function written in Go of its base non-virtually. Before that, a
member function written in Go raises a `ValueError` ("the ... part of this
... object is not set up") instead of finding no Go value. Only a native
class with a constructor can be a base class. Go code that takes an object
of a native class (`native.Args.Object`, `Class.Is`) also takes objects of
classes derived from it, once their Go part is set up: before that,
`Args.Object` raises the same `ValueError` and `Class.Is` reports false.
If the program's native base class is not available when the VM is set
up, it refuses the program ("class X: its base class Y is not available
(a module written in Go is missing)").

Go code reaches the interpreter through `value.Env` (the VM): output and
input, `Call` to call a Kukel function (a nested execution, section 4.3),
`Local` for state a module keeps per interpreter (the `events` module keeps
its event loop there, `fs` its open files), and `Thrown` to get the value
of a Kukel exception that `Call` returned as an error. When the program
ends, `VM.End` ends each such value that has a method `End() error`: `fs`
writes out and closes the files the program did not close. `kukel` calls
it after `main` (also after `exit` or an uncaught exception; a failure is
reported with exit code 1), a worker when its function returns, and the
Go API in `Interp.Close`; the VM itself knows nothing of files.

**Several VMs** can run one program image at once: the image is not
changed while it runs (inline caches belong to the VM), and each VM has its
own globals, stack, classes, output state and native-module state. The
`worker` module uses this: `worker::start` makes a new VM for the running
program on its own goroutine (`VM.Start` runs the global initializers, then
any function), and `startfile` one for another program. VMs share only
immutable values (strings, the native classes); messages between them are
copies. Workers write to the parent's output through `VM.ShareOutput`,
which puts a lock around it. `VM.Run` (what `kukel run` and `exec` use)
flushes and closes that output when `main` returns, so workers still
running write nothing more; a Go program that embeds Kukel does the same
with `Interp.Close`, which also cancels the workers.

### 4.8 Closures and cells

A local that a function literal captures lives in a **cell**: a small heap
object holding one value. Its slot holds the cell, and the frame reads and
writes it with `LOAD_CELL`/`STORE_CELL`. Locals that are not captured stay
plain slots.

`CLOSURE f` builds a closure of function `f`. For each entry of
`f.Upvalues` it takes a cell either from a slot of the current frame
(`FromLocal`) or from the current closure's own cells, which passes cells
through several levels of nesting. The closure also keeps the current
`this`. Inside the literal, `LOAD_UPVALUE`/`STORE_UPVALUE i` use cell `i`.

`NEW_CELL` makes a new cell each time a declaration runs. That is how every
loop iteration gets its own variables (section 6.6).

### 4.9 Exceptions

`TRY_PUSH kind, handler` registers a **handler**: the current frame, the
handler's address and the current stack depth. `TRY_POP` removes the
innermost one. A frame may only return with no handlers of its own left
(the verifier checks this; the VM also drops leftovers as a safety net).

A **throw** (`THROW`, `RETHROW`, or a runtime error in any instruction or
built-in):

1. A runtime error becomes an `Error` object with `message` and `kind`;
   `THROW` of anything but an `Error` object (of class `Error` or derived)
   throws a `TypeError` instead, so every thrown value is an `Error` object.
   When an `Error` object is thrown for the first time, its `trace` is set (a vector of strings `"f (file:line)"`,
   innermost first) and, if its `kind` is nil or empty, `kind` becomes its class's
   name. Throwing it again keeps the original trace.
2. The innermost handler is taken out. The frames above its frame are
   dropped, the stack depth is restored, and execution continues at the
   handler with one value pushed:
   - a **catch** handler (kind 0) gets the thrown value;
   - a **finally** handler (kind 1) gets the *pending exception* (an internal
     value with the value and its trace), which `RETHROW` throws again
     unchanged after the finally code.
3. Without a handler, the exception ends the run: `Run` returns it, and
   `kukel` prints `kind: message` with the trace.

A built-in that calls Kukel code starts a nested execution. That execution
only uses handlers registered by its own frames. An exception it does not
catch returns to the built-in as an error, then continues from the
built-in's call in the outer execution. So an exception thrown in a `sort`
comparator can be caught by the caller of `sort`.

`exit(code)` (and the step limit and cancellation) raise **fatal** exceptions,
which skip all handlers: `finally` blocks do not run.

Closing a generator (section 4.14) raises a third kind, the **closing**
exception: catch handlers do not see it (they are taken out and skipped),
finally handlers run as for any exception, and it stops at the
generator's own frame. A handler of a `for`-each loop over a generator
(registered by `ITER_INIT`) is taken out on the way like the others: it
closes that generator, and the exception goes on. A close that throws is
ignored there, as `with`'s is (section 6.9), unless what it throws is
fatal.

### 4.10 Inline caches

`CALL_METHOD`, `CALL_METHOD_V`, `GET_MEMBER`, `GET_MEMBER_L` and
`SET_MEMBER` each have a cache slot (an operand). The slot remembers the
class of the last object the instruction saw, and what it found there: the
member function for the call instructions, the data member's slot for the
others. The next time an object of the same class comes along, the lookup
is skipped. (`GET_MEMBER` or `GET_MEMBER_L` of a member function, which
makes a bound method, is not cached.) The caches belong to the VM, not to
the image.

### 4.11 Limits

| Limit | Value |
|---|---|
| nested calls | 10000 (`StackOverflowError`) |
| constants, slots, globals, cache slots per function | 65536 (u16 operands) |
| functions of a program, member functions of a class | 65536 (compile error beyond) |
| nesting of expressions and statements in the source | 1000 levels (compile error beyond) |
| arguments of one call | 65535 (compile error; with spread arguments, an `ArgumentError` at run time) |
| elements of a vector literal, entries of a map literal | 65535 (compile error beyond) |
| captured variables of one function literal | 65536 (compile error beyond) |
| data members of a class (inherited ones included), and static data members of a class | 65535 (compile error beyond) |
| classes of a program | 65536 (compile error beyond) |
| lines with code in one function (line table entries) | 65536 (compile error beyond) |
| values of a jump table | 65536 (a switch that would need more compares case by case) |
| `switch` statements with a jump table in one function | 65536 (compile error beyond) |
| optional parameters of one function | 255 |
| code per function, `MaxStack` | 16 MiB and 2<sup>20</sup> (what a `.kkc` file holds; the compiler refuses bigger functions) |
| slots per function (also hidden ones) | 65536 (compile error beyond) |
| step limit | off; when set (tests, or a Go program that embeds Kukel: per call from Go), backward jumps, calls of Kukel functions and thrown exceptions are counted, and exceeding it is fatal |
| cancellation | off for `kukel run`; `VM.Cancellable` gives a `Canceller` that any goroutine can use to stop the program at its next step (a fatal `CancelledError`); waiting Go functions watch `Env.Done()`. The Go API (`kukel.New`) makes every interpreter cancellable |

### 4.12 The debugger

`kukel debug` runs a copy of the program (`bytecode.Debuggable`): each
function gets its own copy of its code, in which the first instruction of
each source line (each entry of `Lines` not marked `Cont`) is replaced by `BREAK`, with the
replaced instruction kept in `Function.Saved`. `BREAK` calls the VM's
`Debug` hook, if it has one, with the frame's `ip` at the line's start, and
then runs the saved instruction. The hook looks at the frames
(`Frames`: function, line and pc of each call; `Vars`: the captured
variables of one, then the parameters and locals in scope at its pc, by
`Locals`, so that of two with one name the later is the one the code
sees) and decides whether to stop; while it reads
commands the program waits. Before it writes, it flushes the program's
output with `FlushOutput` (through the lock workers share it with). An
error from the hook stops the program (quitting is an `exit`; `kukel
dap`'s terminate cancels the program and returns the fatal
`CancelledError`, which no `try` catches). A second hook, `DebugUncaught` (Kukel v0.27),
runs when an exception is thrown that no `try` of the program catches (a
`finally` does not count), before the frames are dropped: the debugger
stops there, at the line that threw, and an error the hook gives ends
the program instead.

A program that is not being debugged contains no `BREAK`, so the debugger
costs nothing then (the extra case in the dispatch loop measured within
the noise, 1 to 2%). Workers share the copy but have no hook: their `BREAK`s
run the saved instruction at once, so only the main interpreter stops. A
`.kkc` file never holds a `BREAK`: the verifier refuses one.

---

Tasks (section 4.15): `Frames` gives the calls of the task that runs;
`CurrentTaskInfo`, `TaskList` (each task's state and calls, from its
thread), `TaskAlive` and `InTask` (run a function with another task's
thread as the VM's, so that `Frames`, `Vars`, `SetVar` and expressions look
at it, while the program is stopped) are for the debugger, whose `step`,
`next` and `finish` stay in the task of the stop.

### 4.13 Profiling

`kukel profile` and the Go API's `Profile` (TODO.md Q78) sample the
program: while an interpreter is profiled (`VM.StartProfile` with a
`Profiler`, until `StopProfile`; `PauseProfile` and `ResumeProfile` leave
out the time between the Go API's calls), a goroutine of the `Profiler`
sets a flag of each running interpreter every interval (a millisecond).
The VM looks at it where it already looks for a step limit or a
cancellation (`step`: backward jumps, calls that take the slow path,
throws; the fast call path then takes the slow one), at each return
(after the frame is gone: the sample is on the caller's call, so the time
of returning from a deep recursion shows on the recursive call; one test of
`watched` per return, which measured no slower), and after every call
of a Go function (`callBuiltin`, `invokeGo`, a native constructor in
`newObject`). There it records its frames (functions and lines), as a
sample that weighs the time since the one before, so the time of a Go
function and of waiting goes to the line that called it. With `CPU`, the
time spent waiting is taken off: a Go function that waits (for time, a
message, an event, input) calls `native.Wait`, which tells the VM when the
wait begins and ends (`WaitStart`, `WaitEnd`: nothing to do unless it is
profiled with `CPU`); the next sample weighs the time since the one before
less the waits meanwhile. As each sample weighs the time it stands for, a
sampler that runs late (with `GOMAXPROCS=1` it waits for the VM's
goroutine to be preempted, about every 20 ms) gives fewer samples but the
same times.

With tasks (section 4.15), a sample is of the thread that runs; the
Profiler also adds its time to the tasks of that interpreter by the
function they run (`Profiler.Tasks`, a list in the report). When the
scheduler waits because every task waits (`idle`), that time is a wait
as well: with `CPU` it is left out of the next sample; else it is a
sample on the stack of the task the wait was for (the one woken), at the
call it waits in, as a Go function's wait shows on the line that waits
(`idleProfile`).

The samples go into a call tree: a node is a function at a line, under
its caller's node, and has the time and count of the samples that ended
there. A sample walks the tree from its interpreter's root, or, in a
task, from a root of the interpreter's tasks that run the same function
(so that the pprof format can give each sample its task, as the label
`task`); the frames
that are as at the sample before (the same function at the same
instruction) keep their nodes, so a stack seen before costs neither memory
nor a lookup per frame (after a switch to another task, the walk starts
again), and deep recursion does not copy its stack. The
pprof format gets the stacks back from the tree (`Profiler.Samples`), the
text report reads the tree itself (a function's total is the time under
its outermost nodes on each path).

Calls are counted exactly: of Kukel functions in a slice by the
function's index, of built-ins and Go functions in a short list whose
often called entries move to the front. The counts go to the `Profiler`
at each sample and when the profiling pauses or stops, so a report
written while an interpreter runs (a worker, a Go API call) has its calls
up to its latest sample, and says so. Workers started by a profiled
interpreter are profiled with the same `Profiler`, as `worker N: f`.
Package `internal/profile` writes the text report and the pprof format.

A generator's steps count as calls of its function, and the time of a
step goes under the code that asked for the value (section 4.14).

Not profiling costs one test: `step` returns at once when `watched` is
false (no step limit, canceller or profiler: one flag instead of the two
tests it had), and the call paths test `prof`. Both fields come last in
`VM`: moving the others shifted the speed of the dispatch loop by several
percent. Within a loop, samples are taken where it jumps back, so the
time of its body shows on the loop's line.

### 4.14 Generators

A function whose body has a `yield` (TODO.md Q86) is compiled with
`GENERATOR` after its prologue (the default values of missing arguments,
and the cells of captured parameters): a call runs that far as any call
does, then `GENERATOR` keeps the frame in a **generator** and returns it
instead of running the body. The generator is an object of the prelude's
class `Generator` (made a native class when the VM starts: it has no
constructor, and its member functions `next`, `send`, `done`, `close`
and `iter` are written in Go); its Go value holds the frame while it is suspended:
the function, `ip`, `argc`, `this`, the closure, the slots and operands,
and the frame's try handlers (their stack depths relative to its base).

A **step** puts the frame back on top of the stack, with the generator in
the callee's place below its slots, and its handlers back on the handler
list, and runs it until:

- `YIELD`: the frame's slots, operands and handlers go back into the
  generator, the frame is dropped, and the value is the step's result;
  `YIELD_VALUE` (a `yield` that gives a value, `local x = yield v;`) does
  the same and notes it, so the next step starts with the value it was
  sent (`send(x)`; `nil` from `next()` and `for`) pushed on the frame's
  operands;
- `GEN_RETURN` (its `return;`, and the end of its body): the frame is
  dropped, and the generator is done;
- an exception leaves the body: it is done, and the exception goes on
  from the instruction that asked for the step.

Where the step runs depends on who asks:

- `ITER_NEXT` of a `for`-each loop (Kukel v0.35) runs it **in the loop's
  own dispatch loop**, as a call runs: the generator's frame goes on top
  (with the loop's `ip` already past the `ITER_NEXT`), and `YIELD` drops it
  and pushes the value (and the count, for two names) for the loop, which
  goes on; `GEN_RETURN` makes the loop go on at its `end`. An exception
  that leaves the frame (`catch` dropping frames) ends the generator. This
  is about a third faster than a nested execution (a step costs about 70 ns,
  a few times a call);
- `next()`, closing, and a generator written in Go run it in an execution
  of its own (as a built-in's call of Kukel code is, section 4.9), which
  `YIELD` and `GEN_RETURN` end.

A step of a generator that is running (its own body asks it for a value)
is a `ValueError`; of a done one gives nothing (`next(x)` gives `x`).
Each step counts as a call for the step limit and the frame limit, so a
recursion of generators (a tree walked with nested loops) is bounded by
both; nothing else is kept between steps.

**Closing** a suspended generator runs its frame again with the closing
exception (section 4.9) at its `yield`: its finally handlers, and so its
`finally` blocks and `with` statements, run, its catch blocks do not, and
the generator is done. A `YIELD` while it is being closed is a
`ValueError` (thrown at that `yield`). Closing one that has not started,
or has ended, does nothing. `close()` closes it; so does a `for`-each loop
that is left before the generator's end (`ITER_CLOSE` on every way out,
and the loop's handler on the exception path, section 6.7). A generator
that is dropped while suspended is not closed: Go has no finalizers that
would run its `finally` blocks at a known time.

A generator written in Go (`native.Generator`, as `fs::File::iter`, or
`Interp.Generator` of the Go API) has no frame: a step calls its Go
function (a value sent to it is dropped), and closing it only marks it
done.

**`yield from x;`** compiles to a `for`-each loop over `x` (a hidden
iterator slot, its handler, `ITER_CLOSE` on the way out) whose body yields
each value with `YIELD_VALUE` and hands what was sent for it to
`ITER_SEND`, which keeps it in the loop's iterator: the next `ITER_NEXT`
starts `x`'s step with it (an iterator of a vector, map or string drops
it). Closing the outer generator leaves the loop by the closing exception,
so its handler closes `x`; nothing else is new:

```
outer() {                        GENERATOR
    yield from inner();          LOAD_GLOBAL inner; CALL 0; ITER_INIT; STORE_LOCAL (iterator)
                           top:  ITER_NEXT (iterator), 1, end
                                 YIELD_VALUE                       (a step ends here)
                                 ITER_SEND (iterator)              (what was sent goes to inner)
                                 JUMP top
                           end:  ITER_CLOSE (iterator)
}                                GEN_RETURN
```

**In the dispatch loop** the generators cost almost nothing: `ITER_NEXT`
of something that is not a vector, map or string iterator and `YIELD`
each call a function outside the loop and reload the loop's state from
the top frame (as calls do); `GENERATOR`, `GEN_RETURN`, `ITER_CLOSE`,
`YIELD_VALUE` and `ITER_SEND` (and those of named arguments, `ABSENT`,
`NAMED_CALL` and `JUMP_IF_GIVEN`) go to the loop's `default` case, and `ITER_INIT` of an object to its error
path, which hand the instruction to the code for generators outside the
loop instead of raising an error. The loop is measurably faster with less
code in it: when the Go compiler takes it for a "big" function, it stops
inlining small functions into it, and unrelated programs ran 20 to 40%
slower (the first version of generators; and again with named arguments,
when one more condition in `JUMP_IF_ARG` made unrelated programs 30 to
40% slower: the Go compiler then kept many more of the loop's values on the
stack instead of in registers); so `CLOSURE` and `MAKE_MAP`,
whose cost is their allocation, run in functions of their own. Pointers in
the handler records cost another 10% (the garbage collector's write
barriers at every `TRY_PUSH`): handlers of loops keep the index of their
generator in a list of the VM instead.

### 4.15 Tasks

Module `task` (reference.md §11, docs/future.md §16) runs functions as
**tasks** in one VM, taking turns: each task has a thread of its own
(stack, frames, handlers; section 4.1), and the VM runs one at a time
(`internal/vm/task.go`). The program's main thread is task 0. A task's
stack starts at 16 values and grows as the main thread's does: a task
that waits takes about 1.3 KB (`TestTaskMemory`; with 64 values it was
3 KB), and 10^6 tasks spawned and joined take 1.8 s and 1.4 GB.

A task gives way only where it waits. A Go function that must wait (a
channel's `recv`, `task::sleep`, `join`) calls `Park`, puts the task in
its wait list, and returns `ErrPark`. The VM leaves the task at the call
instruction, with the stack as before it (as for an exception, `fail`), and
runs the next ready task. When the task is woken (`Wake`, with a value or
an exception), it runs that call instruction again: the Go function is
called again with the same arguments, and `Resumed` gives it what the wake
delivered. So no instruction needs to know about waiting, and a wait in a
`for` loop over a generator written in Go (a channel's `iter`) works the
same way through `ITER_NEXT`.

A task leaves its execution at a park (`ErrPark` goes up to `runTask`)
only from the instructions of its thread's outermost execution
(`thread.execs` is 1, and no call from Go into Kukel is between:
`thread.calls`; `unwinds`). Elsewhere a Go function under it would lose
its place: main (whose caller is Go), and any task inside a call from Go
(a `sort` comparator, a generator's `next()`, an event handler,
`Env.Call`; also a Go function that Go calls, in `call`). Such a task
**waits in place** (`waitHere`): its `execute` (or `call`) runs the other
tasks itself (`runTask`, each in an `execute` of its own thread that
returns at its next park) until the task is woken and its turn comes,
then runs its call instruction again. With no ready task, it waits for the
first timer or the end of an `Await` (below); with neither, its wait ends
in a `DeadlockError`. Only timers and `Await`s that could make a task run
count (`canWake`): not those of waits that are over (dropped from the
timer heap as they come to its top, and all of them when the heap
doubles: `WakeAt`), nor those of tasks waiting in place under it. A fatal exception in a task (exit, the step limit,
cancellation) ends the waiting one too.

The Go stacks of tasks that wait in place nest: one woken while another
waits in place above it can run again only after that other's wait has
ended. Until then the upper `waitHere` sets it aside (`Task.inPlace`), and
puts it back at the front of the run queue when it returns; if nothing
else can run, the upper task's wait ends in a `DeadlockError` that names
the tasks under it. That takes two tasks waiting inside calls from Go at
once; main counts as one (it always waits in place, at the bottom).

**Waits of Go functions** (`time::sleep`, `readline`, ...) go through
`native.Await(env, busy, fn, drop)`, which the VM implements
(`internal/vm/await.go`). With no other task, `fn` runs at once, as
before. Else the task parks and `fn` runs on
a goroutine; its end goes through a channel (`VM.async`) to the
scheduler, which takes it while it switches tasks (`poll`) or waits for it
when no task is ready (`idle`), and wakes the task. `fn` must not touch
what the program can reach. `busy` (`native.Busy`) makes a second task
that wants the same resource (standard input) wait until the first has
taken what its `fn` got: the resource stays held from the end of `fn`
until the woken task's call takes the end (`Task.holds`, freed in
`disarm`), so that no task runs in between on a resource whose state is
half done (a line read but not taken, an accept not cleared). `drop`
gets a result whose task was cancelled meanwhile. When the program ends
(`End`), the ends still in the channel go to their `drop`, and an `fn`
that ends later sends nothing (`VM.ended`). What
woke a task holds only for the first Go call after the wake, the one that
runs again (`thread.armed`; a function that must not redo what it did
before its `Await`, such as starting a program, asks `native.Resumed`
first): `callBuiltin`, `invokeGo` and a generator
written in Go drop what that call did not take (`disarm`), so no later
wait gets it.

## 5. Instruction set

An instruction is a one-byte opcode followed by its operands, all
little-endian: **u16** for indexes and counts, **u32** for jump targets.
Jump targets are absolute offsets in the function's code.

In the table, *Pops* and *Pushes* are the number of operand stack values
an instruction takes and leaves. They are written in terms of its operands
(`argc`, `n`). For `ITER_NEXT`, *Pushes* applies when the loop goes on; at
the end it pushes nothing and jumps. A test checks this table against the
code: the numbers, names, operands and stack effects.

| # | Instruction | Operands | Pops | Pushes | Effect |
|---|---|---|---|---|---|
| 0 | `NOP` | | 0 | 0 | nothing |
| 1 | `CONST` | k:u16 | 0 | 1 | push `Consts[k]` |
| 2 | `NIL` | | 0 | 1 | push nil |
| 3 | `TRUE` | | 0 | 1 | push true |
| 4 | `FALSE` | | 0 | 1 | push false |
| 5 | `POP` | | 1 | 0 | drop the top value |
| 6 | `DUP` | | 1 | 2 | `a` → `a a` |
| 7 | `DUP2` | | 2 | 4 | `a b` → `a b a b` |
| 8 | `LOAD_LOCAL` | slot:u16 | 0 | 1 | push the slot |
| 9 | `STORE_LOCAL` | slot:u16 | 1 | 0 | pop into the slot |
| 10 | `LOAD_GLOBAL` | global:u16 | 0 | 1 | push the global |
| 11 | `STORE_GLOBAL` | global:u16 | 1 | 0 | pop into the global |
| 12 | `ADD` | | 2 | 1 | `a + b` (also joins two strings) |
| 13 | `SUB` | | 2 | 1 | `a - b` |
| 14 | `MUL` | | 2 | 1 | `a * b` |
| 15 | `DIV` | | 2 | 1 | `a / b` (`ZeroDivisionError` for integer 0) |
| 16 | `MOD` | | 2 | 1 | `a % b` (`ZeroDivisionError` for integer 0) |
| 17 | `BITAND` | | 2 | 1 | `a & b` (ints) |
| 18 | `BITOR` | | 2 | 1 | `a \| b` (ints) |
| 19 | `BITXOR` | | 2 | 1 | `a ^ b` (ints) |
| 20 | `SHL` | | 2 | 1 | `a << b` (`RangeError` unless 0 ≤ b ≤ 63) |
| 21 | `SHR` | | 2 | 1 | `a >> b`, arithmetic (`RangeError` unless 0 ≤ b ≤ 63) |
| 22 | `NEG` | | 1 | 1 | `-a` |
| 23 | `NOT` | | 1 | 1 | true if `a` is false (nil, false, 0, 0.0), else false |
| 24 | `BITNOT` | | 1 | 1 | `~a` (ints) |
| 25 | `EQ` | | 2 | 1 | `a == b` |
| 26 | `NE` | | 2 | 1 | `a != b` |
| 27 | `LT` | | 2 | 1 | `a < b` (`TypeError` unless numbers or strings) |
| 28 | `LE` | | 2 | 1 | `a <= b` |
| 29 | `GT` | | 2 | 1 | `a > b` |
| 30 | `GE` | | 2 | 1 | `a >= b` |
| 31 | `INC` | | 1 | 1 | `a + 1` (numbers; for `++`) |
| 32 | `DEC` | | 1 | 1 | `a - 1` (numbers; for `--`) |
| 33 | `JUMP` | target:u32 | 0 | 0 | continue at `target` |
| 34 | `JUMP_IF_FALSE` | target:u32 | 1 | 0 | pop; jump if it is false |
| 35 | `JUMP_IF_TRUE` | target:u32 | 1 | 0 | pop; jump if it is true |
| 36 | `JUMP_IF_ARG` | n:u16, target:u32 | 0 | 0 | jump if argument `n` was passed (`n` < the frame's argument count) |
| 37 | `CALL` | argc:u16 | argc+1 | 1 | call the value below the `argc` arguments (section 4.3) |
| 38 | `CALL_V` | | 2 | 1 | like `CALL`, with the arguments in a vector (spread calls) |
| 39 | `RETURN` | | 1 | 0 | return the top value |
| 40 | `RETURN_NIL` | | 0 | 0 | return nil |
| 41 | `MAKE_VECTOR` | n:u16 | n | 1 | a new vector of the top `n` values (the deepest first) |
| 42 | `APPEND` | | 2 | 1 | `v x` → `v`, with `x` appended to vector `v` |
| 43 | `EXTEND` | | 2 | 1 | `v w` → `v`, with the elements of vector `w` appended (`TypeError` if `w` is not a vector) |
| 44 | `MAKE_MAP` | n:u16 | 2*n | 1 | a new map of `n` key/value pairs (`k1 v1 k2 v2 ...`); a later equal key replaces an earlier one |
| 45 | `INDEX_GET` | | 2 | 1 | `x i` → `x[i]` (vector element, string byte, map value or nil) |
| 46 | `INDEX_SET` | | 3 | 1 | `x i v` → `v`, after `x[i] = v` |
| 47 | `ITER_INIT` | | 1 | 1 | `x` → an iterator over vector, map or string `x`; a generator, or the generator an object's `iter()` gives, gets a loop handler too (section 6.7; `TypeError` otherwise) |
| 48 | `ITER_NEXT` | slot:u16, n:u16, end:u32 | 0 | n | advance the iterator in `slot` (a generator: run its next step); push 1 or 2 values (section 6.7), or jump to `end` |
| 49 | `LOAD_THIS` | | 0 | 1 | push `this` (nil without one) |
| 50 | `LOAD_MEMBER` | field:u16 | 0 | 1 | push data member slot `field` of `this` |
| 51 | `STORE_MEMBER` | field:u16 | 1 | 0 | pop into data member slot `field` of `this` |
| 52 | `GET_MEMBER` | name:u16, cache:u16 | 1 | 1 | `p` → `p->name`: a data member, else a bound method (a static method: its function), else `MemberError` |
| 53 | `SET_MEMBER` | name:u16, cache:u16 | 2 | 1 | `p v` → `v`, after `p->name = v` (data members only) |
| 54 | `CALL_METHOD` | name:u16, argc:u16, cache:u16 | argc+1 | 1 | call `p->name(args)` on the object below the arguments (a static method without `this`) |
| 55 | `CALL_METHOD_V` | name:u16, cache:u16 | 2 | 1 | like `CALL_METHOD`, with the arguments in a vector |
| 56 | `CALL_DIRECT` | func:u16, argc:u16 | argc+1 | 1 | call `Funcs[func]` with `this` = the value below the arguments (non-virtual: `Base::m(...)`) |
| 57 | `LOAD_FUNC` | func:u16 | 0 | 1 | push `Funcs[func]` as a function value (static member functions) |
| 58 | `LOAD_STATIC` | class:u16, slot:u16 | 0 | 1 | push a static data member |
| 59 | `STORE_STATIC` | class:u16, slot:u16 | 1 | 0 | pop into a static data member |
| 60 | `NEW` | argc:u16 | argc+1 | 1 | a new object of the class below the arguments; runs the constructor (section 4.7) |
| 61 | `NEW_V` | | 2 | 1 | like `NEW`, with the arguments in a vector |
| 62 | `TRY_PUSH` | kind:u16, handler:u32 | 0 | 0 | register a handler (kind 0: catch, 1: finally) at `handler` (section 4.9) |
| 63 | `TRY_POP` | | 0 | 0 | remove the innermost handler |
| 64 | `THROW` | | 1 | 0 | throw the popped value, which must be an `Error` object (else a `TypeError` is thrown instead) |
| 65 | `RETHROW` | | 1 | 0 | throw the popped pending exception again (after a finally block) |
| 66 | `NEW_CELL` | slot:u16 | 1 | 0 | pop into a new cell in `slot` |
| 67 | `LOAD_CELL` | slot:u16 | 0 | 1 | push the value in `slot`'s cell |
| 68 | `STORE_CELL` | slot:u16 | 1 | 0 | pop into `slot`'s cell |
| 69 | `LOAD_UPVALUE` | index:u16 | 0 | 1 | push the value of the closure's cell `index` |
| 70 | `STORE_UPVALUE` | index:u16 | 1 | 0 | pop into the closure's cell `index` |
| 71 | `CLOSURE` | func:u16 | 0 | 1 | push a closure of `Funcs[func]` (section 4.8) |
| 72 | `CMP_JUMP` | cmp:u16, target:u32 | 2 | 0 | `a b`: compare; jump if the result equals the wanted one (below) |
| 73 | `INC_LOCAL` | slot:u16 | 0 | 0 | `slot = slot + 1` (statement `i++`) |
| 74 | `DEC_LOCAL` | slot:u16 | 0 | 0 | `slot = slot - 1` |
| 75 | `SWITCH_TABLE` | table:u16, miss:u32 | 1 | 0 | `x`: jump to the target of `x` in the function's jump table `table`, else to `miss` (below) |
| 76 | `ADD_LOCAL` | slot:u16 | 1 | 0 | `x`: `slot = slot + x` (statement `local += x`) |
| 77 | `CALL_NATIVE` | class:u16, name:u16, argc:u16 | argc+1 | 1 | `this args`: call the member function written in Go named by string constant `name` of the native class in global `class`, on `this` (`Base::m(...)` and `Base::Base(...)` for a native base) |
| 78 | `BREAK` | | 0 | 0 | the start of a source line in code the debugger copied: the debug hook, then the instruction it replaced (section 4.12) |
| 79 | `ARITH_LK` | op:u16, slot:u16, k:u16 | 0 | 1 | push `slot op Consts[k]`, where `op` is the opcode of `ADD` to `SHR` (below) |
| 80 | `CMP_JUMP_LK` | cmp:u16, slot:u16, k:u16, target:u32 | 0 | 0 | compare `slot` with `Consts[k]`; jump as `CMP_JUMP` does |
| 81 | `INDEX_LL` | x:u16, i:u16 | 0 | 1 | push `x[i]`, of the locals in slots `x` and `i` (`LOAD_LOCAL x; LOAD_LOCAL i; INDEX_GET`) |
| 82 | `GET_MEMBER_L` | slot:u16, name:u16, cache:u16 | 0 | 1 | push the member `name` of the local in `slot`, as `GET_MEMBER` (`LOAD_LOCAL slot; GET_MEMBER name, cache`) |
| 83 | `ARITH_LL` | op:u16, a:u16, b:u16 | 0 | 1 | push `a op b`, of the locals in slots `a` and `b`, as `ARITH_LK` |
| 84 | `CMP_JUMP_LL` | cmp:u16, a:u16, b:u16, target:u32 | 0 | 0 | compare the locals in slots `a` and `b`; jump as `CMP_JUMP` does |
| 85 | `ARITH_K` | op:u16, k:u16 | 1 | 1 | `x`: push `x op Consts[k]`, as `ARITH_LK` |
| 86 | `CMP_JUMP_K` | cmp:u16, k:u16, target:u32 | 1 | 0 | `x`: compare `x` with `Consts[k]`; jump as `CMP_JUMP` does |
| 87 | `GENERATOR` | | 0 | 0 | return a generator that runs the rest of the function from the next instruction, a step at a time (section 4.14) |
| 88 | `YIELD` | | 1 | 0 | `x`: the generator's step ends and gives `x`; the next step goes on after it |
| 89 | `ITER_CLOSE` | slot:u16 | 0 | 0 | the loop with the iterator in `slot` is left: if it walks a generator, remove its handler and close it (nothing for a vector, map or string) |
| 90 | `GEN_RETURN` | | 0 | 0 | the generator ends (its `return;` and the end of its body): drop the frame; a `for`-each loop goes on at its end |
| 91 | `YIELD_VALUE` | | 1 | 1 | `x`: as `YIELD`; the next step goes on after it with the value sent to it (`send`; `nil` for `next` and `for`) pushed |
| 92 | `ITER_SEND` | slot:u16 | 1 | 0 | `x`: the next step of the generator the loop with the iterator in `slot` walks gets `x` (`yield from`; dropped for a vector, map or string) |
| 93 | `ABSENT` | | 0 | 1 | push the absent marker: the argument of an optional parameter that a call with named arguments skips (section 4.3) |
| 94 | `JUMP_IF_GIVEN` | n:u16, target:u32 | 0 | 0 | as `JUMP_IF_ARG`, but an `ABSENT` argument counts as missing (in the prologue at `NamedEntry`) |
| 95 | `NAMED_CALL` | | 0 | 0 | the next instruction, a `CALL`, `CALL_DIRECT` or `NEW` whose arguments hold `ABSENT`, makes the call; the new frame starts at its function's `NamedEntry` |

`CMP_JUMP`'s `cmp` operand is the comparison in its low byte (0 `<`,
1 `<=`, 2 `>`, 3 `>=`, 4 `==`, 5 `!=`), plus 0x100 to jump when the
comparison holds (without it: jump when it does not). It is `LT` (and the
others) followed by `JUMP_IF_TRUE` or `JUMP_IF_FALSE` in one instruction.

`ARITH_LK` and `CMP_JUMP_LK` (Kukel v0.22) take their left operand from a
local slot and their right one from the constants: `LOAD_LOCAL slot;
CONST k; SUB` is `ARITH_LK SUB, slot, k`, and `LOAD_LOCAL slot; CONST k;
CMP_JUMP cmp, target` is `CMP_JUMP_LK cmp, slot, k, target`. They behave
exactly as those instructions would, errors included.

Kukel v0.26 (format version 8) added more of the same, for the patterns that
programs run most (counted on typical programs: sorting, a sieve, a
tokenizer, linked lists, an interpreter, float arithmetic):

| Instruction | Is | Source |
|---|---|---|
| `INDEX_LL x, i` | `LOAD_LOCAL x; LOAD_LOCAL i; INDEX_GET` | `v[i]` |
| `GET_MEMBER_L slot, name, cache` | `LOAD_LOCAL slot; GET_MEMBER name, cache` | `p->next` |
| `ARITH_LL op, a, b` | `LOAD_LOCAL a; LOAD_LOCAL b; op` | `a * b` |
| `CMP_JUMP_LL cmp, a, b, target` | `LOAD_LOCAL a; LOAD_LOCAL b; CMP_JUMP cmp, target` | `i < n` |
| `ARITH_K op, k` | `CONST k; op` | `x * y + 1` |
| `CMP_JUMP_K cmp, k, target` | `CONST k; CMP_JUMP cmp, target` | `s[i] >= '0'` |

They too behave exactly as the instructions they replace. Since Kukel
v0.27 they also do compound assignments: `x -= 1` for a local is
`ARITH_LK SUB, x, 1; STORE_LOCAL x`, `x *= y` is `ARITH_LL MUL, x, y;
STORE_LOCAL x`, and `v[i] *= 2` and `p->n -= 1` take `ARITH_K` (the
statement `x += e` for a local stays `ADD_LOCAL`). On a loop of such
assignments to locals this took 25 to 30% less CPU time, on one to vector
elements and data members 10%.

The compiler's switch `Fuse` (on) controls exactly these: `ARITH_LK`,
`CMP_JUMP_LK`, the v0.26 forms above, `ADD_LOCAL`, `INC_LOCAL`,
`DEC_LOCAL`, and the dispatch of a `switch` (section 6.8: a `CMP_JUMP_LK`
per case, and a tag that is a local read where it is, without a hidden
slot). Without it the compiler emits the plain instructions they stand
for. The tests run every program of `tests/run` also with it off
(`tests/run/fused.kkl` uses each form, with the errors each can raise),
and expect the same output and exit code. `kukel run`, `build` and
`disasm` take `-nofuse` as their first option, to compare.

A fused instruction has the line of its operator. The compiler fuses only
where that leaves no line without code that has code without `Fuse` (the
debugger stops on the same lines): a local it reads must be on the
operator's line, and the line before it must already have code or be the
operator's line (for `local r =` with `a + 1;` on the next line, the
first line would have none).

`SWITCH_TABLE`'s table (`Function.Tables`) maps the ints `min`, `min+1`,
... to code offsets, or to none. An int `x` in that range with a target
jumps there; any other value jumps to `miss`. A float with an integral
value counts as that int, as `==` would have it (`2.0 == 2`). A backward
jump counts as a step, as for `JUMP`.

**Errors**: arithmetic, comparison and indexing raise the errors described
in the reference (`TypeError`, `ZeroDivisionError`, `RangeError`); member
instructions raise `TypeError` for a value that is not an object and
`MemberError` for an unknown member; call instructions raise
`ArgumentError`, `TypeError` and `StackOverflowError`, and `CALL_NATIVE`
also `MemberError` for a name its native class has no member function
for. Every error becomes
an exception (section 4.9).

**Fast paths**: arithmetic and comparisons on two ints (also in
`ARITH_LK`, `ARITH_LL`, `ARITH_K`, `CMP_JUMP` and the `CMP_JUMP_` forms), `INC_LOCAL`, `ADD_LOCAL` on two
ints, and member instructions (also `GET_MEMBER_L`) with a cache hit avoid the general code. So
do the most common calls (Kukel v0.22): `CALL` of a function or closure
written in Kukel, and `CALL_METHOD` whose cache holds the receiver's
method, with the number of arguments it takes, no rest parameter, room on
the stack, fewer than `MaxFrames` frames and room in the frame list, no
step limit to count and no cancellation asked for (a program that can be
cancelled, as every one the Go API runs, still takes them). They behave
exactly like the general code.

---

## 6. How the compiler translates programs

The listings below are real compiler output (`kukel disasm`), shortened;
`kukel disasm -nofuse` gives the code without `Fuse` (section 5).

### 6.1 Names and slots

The compiler resolves every name while it generates code. In order: a
local (innermost block first), a parameter, a captured
variable of an enclosing function, a member of the current class
(inherited ones too; not constructors), a top-level name of the file's
program or module, a built-in. `m::x` is a top-level name of module `m`
when the file uses `m`. Anything else is a compile error. The result
decides the instruction:

| Name is | Read | Write |
|---|---|---|
| local, parameter | `LOAD_LOCAL` | `STORE_LOCAL` |
| the same, captured by a literal | `LOAD_CELL` | `STORE_CELL` |
| a captured variable inside a literal | `LOAD_UPVALUE` | `STORE_UPVALUE` |
| a data member of `this` | `LOAD_MEMBER` | `STORE_MEMBER` |
| a static data member | `LOAD_STATIC` | `STORE_STATIC` |
| a member function | `LOAD_THIS; GET_MEMBER` (bound) or `LOAD_FUNC` (static) | error |
| a global variable, function, class or built-in (also `m::x` of a module) | `LOAD_GLOBAL` | `STORE_GLOBAL` (variables only) |
| a constant | `CONST`/`NIL`/`TRUE`/`FALSE` with its value | error |

Parameters take slots 0, 1, ... in order, then locals.
A block's locals get the next free slots and give them back at the end of
the block, so sibling blocks share slots. Hidden slots (named in
parentheses by the disassembler) hold a switch value, a for-each iterator,
a pending exception, or a temporary value (below).

Modules need nothing from the VM. The loader puts each module before the
files that use it, and the compiler compiles all of them into one program
image: a module's names become ordinary globals with qualified names, and
its global initializers come first in `Init`. A `.kkc` file therefore
holds the program together with all its modules.

### 6.2 Expressions and the stack depth

An expression leaves exactly one value; a statement leaves none (the
compiler checks this after every statement). The compiler tracks the depth
after each instruction (`bytecode.StackUse`) and records the maximum as
`MaxStack`. Where paths join, it sets the depth explicitly (for example
after `cond ? a : b`).

An expression statement is the expression and `POP`, except for
assignments and `++`/`--` to variables, which then skip keeping their
value: `x = 1;` is `CONST 1; STORE_LOCAL x`, and `i++;` on a plain local is
one `INC_LOCAL`. (`INDEX_SET` and `SET_MEMBER` always leave the value, so
`v[i] = x;` and `p->x = 1;` end with `POP`.)

A binary arithmetic operation whose left operand is a local (not in a
cell) and whose right one is a value known when compiling (a literal, or
the name of a constant, also a module's) is one `ARITH_LK`: `n - 1` is
`ARITH_LK SUB n, 1`. With two locals it is one `ARITH_LL` (`a * b`), with
any other left operand and such a right one, the left operand and one
`ARITH_K` (`x * y + 1`). Likewise `v[i]` with two locals is one `INDEX_LL`,
and `p->x` with `p` a local one `GET_MEMBER_L`. The compiler does this only
where it leaves every line that has code without it with code (section 5,
after the table of these instructions): a local must be on the line of
the operator, for one.

### 6.3 Conditions

`if`, `while`, `for` and `do` compile their condition into jumps, never
into a boolean. A comparison becomes one `CMP_JUMP`, or one
`CMP_JUMP_LK` when it compares a local (not in a cell) with a value known
when compiling (`n < 2`, `i < MAX`, `p != nil`), one `CMP_JUMP_LL` for two
locals (`i < n`), and its left operand and one `CMP_JUMP_K` for another
left operand and a known value (`s[i] >= '0'`); `&&`, `||` and `!` become
jumps between their operands:

<!-- disasm exact f
f(a, b) {
    if (a && !b) return 1;
}

main() {}
-->
```
if (a && !b) return 1;          0  LOAD_LOCAL    0  ; a
                                3  JUMP_IF_FALSE -> 20
                                8  LOAD_LOCAL    1  ; b
                               11  JUMP_IF_TRUE  -> 20
                               16  CONST         0  ; 1
                               19  RETURN
```

Where a value is needed (`return a || b;`), `&&` and `||` jump to `TRUE`
or `FALSE`, so they always give a boolean.

### 6.4 Assignments

`x[i] op= y` evaluates `x` and `i` once: `DUP2` keeps them for the store.
For `x[i]++` and `p->x++` used as a value, the old value is kept in a
temporary slot:

<!-- disasm f
f(v, i) {
    v[i] += 1;
    return v[i]++;
}

main() {}
-->
```
v[i] += 1;                      LOAD_LOCAL v; LOAD_LOCAL i; DUP2; INDEX_GET
                                ARITH_K ADD 1; INDEX_SET; POP
return v[i]++;                  LOAD_LOCAL v; LOAD_LOCAL i; DUP2; INDEX_GET
                                DUP; STORE_LOCAL (temp); INC; INDEX_SET; POP
                                LOAD_LOCAL (temp); RETURN
```

`INDEX_SET` and `SET_MEMBER` leave the assigned value, so `a = v[i] = b`
needs nothing extra.

`x += e` as a statement, with `x` a local (not in a cell) and no
assignment or `++`/`--` inside `e`, is `e; ADD_LOCAL x`; `i++` and `i--` as
statements are `INC_LOCAL i` and `DEC_LOCAL i`. Other compound
assignments to a local, with a known value or a local on the right, are
`ARITH_LK` or `ARITH_LL` and `STORE_LOCAL` (`x -= 1`, `x *= y`). Without
`Fuse` (section 5) all of these are the plain instructions: `CONST 1; ADD`
and `LOAD_LOCAL x; ...; STORE_LOCAL x`.

### 6.5 Functions

A function's code starts with its **prologue**, one parameter after the
other: for an optional parameter `i`, `JUMP_IF_ARG i` over the code of its
default value; for a captured parameter, `LOAD_LOCAL i; NEW_CELL i` to put
it in a cell (so a later default sees the cell). Every function ends with
`RETURN_NIL`.

<!-- disasm exact defs
defs(a, b = a * 2, rest..) {
    return [a, b, rest..];
}

main() {}
-->
```
defs(a, b = a * 2, rest..) {     0  JUMP_IF_ARG   1 -> 17
    return [a, b, rest..];        7  ARITH_LK      MUL a, 2
}                                14  STORE_LOCAL   1  ; b
                                 17  LOAD_LOCAL    0  ; a
                                 20  LOAD_LOCAL    1  ; b
                                 23  MAKE_VECTOR   2
                                 26  LOAD_LOCAL    2  ; rest
                                 29  EXTEND
                                 30  RETURN
```

A call with spread arguments builds a vector with `MAKE_VECTOR`, `APPEND`
and `EXTEND`, then uses `CALL_V`, `CALL_METHOD_V` or `NEW_V`.

A function with optional parameters has a second copy of its prologue
after its body, its `NamedEntry`, for calls with named arguments that skip
one (section 4.3). Such a call pushes `ABSENT` in its place. Named
arguments in the order of the parameters are pushed as they are
evaluated; in another order, they are evaluated into hidden slots first,
as they are written, then loaded in the order of the parameters. Here
`box`'s named entry is at 40, and both calls skip `depth`:

<!-- disasm exact box main
box(w, depth = 1, label = "box") {
    return [w, depth, label];
}

main() {
    box(2, label: "crate");
    box(label: "a", w: 3);
}
-->
```
box(w, depth = 1,                 0  JUMP_IF_ARG   1 -> 13
    label = "box") {              7  CONST         0  ; 1
                                 10  STORE_LOCAL   1  ; depth
                                 13  JUMP_IF_ARG   2 -> 26
                                 20  CONST         1  ; "box"
                                 23  STORE_LOCAL   2  ; label
    return [w, depth, label];    26  LOAD_LOCAL    0  ; w
                                 ...
}                                39  RETURN_NIL
                                 40  JUMP_IF_GIVEN 1 -> 53
                                 47  CONST         0  ; 1
                                 50  STORE_LOCAL   1  ; depth
                                 53  JUMP_IF_GIVEN 2 -> 66
                                 60  CONST         1  ; "box"
                                 63  STORE_LOCAL   2  ; label
                                 66  JUMP          -> 26

main() {
    box(2, label: "crate");       0  LOAD_GLOBAL   2  ; box
                                  3  CONST         0  ; 2
                                  6  ABSENT
                                  7  CONST         1  ; "crate"
                                 10  NAMED_CALL
                                 11  CALL          3
                                 14  POP
    box(label: "a", w: 3);       15  LOAD_GLOBAL   2  ; box
                                 18  CONST         2  ; "a"
                                 21  STORE_LOCAL   0  ; (temp)
                                 24  CONST         3  ; 3
                                 27  STORE_LOCAL   1  ; (temp)
                                 30  LOAD_LOCAL    1  ; (temp)
                                 33  ABSENT
                                 34  LOAD_LOCAL    0  ; (temp)
                                 37  NAMED_CALL
                                 38  CALL          3
                                 41  POP
}                                42  RETURN_NIL
```

### 6.6 Loops

The test of a `while` or `for` loop comes after the body (Kukel v0.8): the
loop starts with a jump to it, and then each iteration takes one jump, back
from the test to the body:

<!-- disasm f
f(n) {
    local s = 0;

    for (local i = 0; i < n; i++) {
        if (i == 2) continue;
        s += i;
    }
    return s;
}

main() {}
-->
```
for (local i = 0; i < n; i++) {     6  CONST 0; STORE_LOCAL i
    if (i == 2) continue;          12  JUMP -> 42
    s += i;                        17  CMP_JUMP_LK unless i == 2 -> 33
}                                  28  JUMP -> 39            (continue)
                                   33  LOAD_LOCAL i; ADD_LOCAL s
                                   39  INC_LOCAL i
                                   42  CMP_JUMP_LL if i < n -> 17
```

`break` and `continue` are jumps, patched once the loop's end and its
continue point are known (for `for`, the update; for `while` and `do`, the
condition at the bottom). Labels name which loop or statement they mean.

**Fresh variables per iteration**: a `local` declaration in a loop body
runs `NEW_CELL` each time if a literal captures it, so each iteration's
closures get their own cell. For a captured `for (local i ...)` variable,
the compiler adds `LOAD_CELL i; NEW_CELL i` just before the update: the next
iteration gets a new cell that starts with the current value.

**Peephole pass**: when a function's code is complete, a pass rewrites it
in place without moving instructions: a jump to an unconditional `JUMP`
goes straight to that jump's target, and a `JUMP` to a `RETURN` or
`RETURN_NIL` becomes that instruction (the bytes after it become `NOP`s,
which never run). Every loop still has a backward jump, which counts a
step.

### 6.7 For-each

<!-- disasm f
f(m) {
    for (local k, v in m) println(k, v);
}

main() {}
-->
```
for (local k, v in m) ...           LOAD_LOCAL m; ITER_INIT; STORE_LOCAL (iterator)
                              top:  ITER_NEXT (iterator), 2 -> end
                                    STORE_LOCAL v; STORE_LOCAL k
                                    ...body...
                                    JUMP top
                              end:  ITER_CLOSE (iterator)
```

`ITER_NEXT` pushes two values (index and element; key and value; index and
byte; a count from 0 and the value of a generator) for two names, one for
one name (the element of a vector, the key of a map, the byte of a
string, the value of a generator). A vector is walked while the index is
below its current length; a map over a snapshot of its keys, skipping keys
deleted since.

A generator, or an object whose member function `iter()` gives one
(`ITER_INIT` calls it; anything else it gives is a `TypeError`), is
walked a step at a time (section 4.14), and closed however the loop is
left. `ITER_INIT` registers a **loop handler** for it, which closes it when
an exception leaves the loop (section 4.9). The other ways out run
`ITER_CLOSE`, which removes the handler and closes the generator: at
`end`, where `break` and the generator's end jump, and before a `return`,
or a `break` or `continue` to an outer statement, as the `finally` copies
of section 6.9 are placed (innermost first). For a vector, map or string
`ITER_CLOSE` does nothing and there is no handler. A generator that has
ended is closed already, so `ITER_CLOSE` at the end of its loop only
removes the handler.

### 6.8 Switch

The body comes first and the dispatch after it, because `case` labels may
sit anywhere inside the body:

<!-- disasm f
f(x) {
    switch (x) {
    case 1:
        return "one";
    case 2:
    case 3:
        println("two or three");
    default:
        println("other");
    }
    println("after the switch");
}

main() {}
-->
```
switch (x) {                     JUMP dispatch
  case 1: return "one";      L1: CONST "one"; RETURN
  case 2: case 3: ...        L2: ...
  default: ...               L3: ...
}                                JUMP end
                       dispatch: CMP_JUMP_LK if x == 1 -> L1
                                 CMP_JUMP_LK if x == 2 -> L2
                                 CMP_JUMP_LK if x == 3 -> L2
                                 JUMP L3            (default; without one: fall to end)
                            end:
```

A tag that is not a local (not in a cell) is evaluated first and kept in
a hidden slot, which the dispatch reads: `switch (v[0])` starts with
`LOAD_LOCAL v; CONST 0; INDEX_GET; STORE_LOCAL (switch); JUMP dispatch`,
and its cases are `CMP_JUMP_LK if (switch) == 1 -> L1`. A local needs no
copy: nothing runs between the jump and the dispatch.

When there are at least 4 cases, all with int values, and the range from
the smallest to the largest holds at most twice as many values as there are
cases, the dispatch is one jump through a table instead (Kukel v0.8). With
a fourth case, `case 5:` (`L4`), the switch above becomes:

<!-- disasm f
f(x) {
    switch (x) {
    case 1:
        return "one";
    case 2:
    case 3:
        println("two or three");
    case 5:
        println("five");
    default:
        println("other");
    }
    println("after the switch");
}

main() {}
-->
```
                       dispatch: LOAD_LOCAL x; SWITCH_TABLE t, miss -> L3
                                 (table t: 1 -> L1, 2 -> L2, 3 -> L2, 5 -> L4; none for 4)
```

The `CMP_JUMP_LK` cases and the tag read in place come with `Fuse` (Kukel
v0.26). Without it, every tag goes to the hidden slot, and each case is
`LOAD_LOCAL (switch); CONST 1; EQ; JUMP_IF_TRUE L1`.

The dispatch has the line of the `switch`, but its entry in `Lines` is
marked `Cont`: the debugger stops on that line once, before the tag.

### 6.9 Try, catch and finally

A `finally` block is copied onto every way out of the try: the normal end,
the end of the catch block, every `break`, `continue` or `return` that
leaves it, and a catch-all handler that runs it and rethrows:

<!-- disasm g
g(f) {
    try {
        return f();
    } catch (e) {
        return e;
    } finally {
        println("done");
    }
}

main() {}
-->
```
try { return f(); }            TRY_PUSH finally -> F
catch (e) { return e; }        TRY_PUSH catch -> C
finally { println("done"); }   LOAD_LOCAL f; CALL 0; STORE_LOCAL (temp)
                               TRY_POP; TRY_POP; <println("done")>
                               LOAD_LOCAL (temp); RETURN         (return through finally)
                               ...
                            C: STORE_LOCAL e                     (the catch handler got the value)
                               LOAD_LOCAL e; STORE_LOCAL (temp)
                               TRY_POP; <println("done")>
                               LOAD_LOCAL (temp); RETURN
                               ...
                            F: STORE_LOCAL (exception)           (the pending exception)
                               <println("done")>
                               LOAD_LOCAL (exception); RETHROW
```

A `return` inside a try (or a loop over a generator, section 6.7)
computes its value first, keeps it in a temporary slot while the
`finally` copies (and `ITER_CLOSE`s) run, then returns it. A `break` or
`continue` removes the handlers of the try blocks it leaves (`TRY_POP`) and
runs their `finally` copies, innermost first.

### 6.10 Classes and closures

<!-- disasm f B::m N::add g B::get h
use strings;

class A { m(); }
A::m() { return 1; }

class B : A { x; B(); m(); get(); }
B::B() { x = 0; }
B::m() { return A::m() + 1; }
B::get() { return this->x + x; }

class N : strings::Builder { N(); add(x); }
N::N() { strings::Builder::Builder(); }
N::add(x) { return strings::Builder::add(x); }

f(b) { b->m(); }
g() { return new B(); }
h(p) { p->x = 2; }

main() {}
-->
```
b->m();          LOAD_LOCAL b; CALL_METHOD m, 0 (cache 0)          virtual call
A::m() + 1       LOAD_THIS; CALL_DIRECT A::m, 0; ARITH_K ADD 1     Base::m(...) on this
strings::Builder::add(x)
                 LOAD_THIS; LOAD_LOCAL x;                          the same for a native base
                 CALL_NATIVE 3, add, 1  ; strings::Builder          (global 3 is the class; the Go function by name)
new B()          LOAD_GLOBAL B; NEW 0
this->x, x       LOAD_MEMBER 0                                     a known data member: its slot
p->x = 2         LOAD_LOCAL p; CONST 2; SET_MEMBER x (cache 1)     by name, cached
```

<!-- disasm counter counter/fn@3
counter() {
    local n = 0;
    return fn() { return ++n; };
}

main() {}
-->
```
counter() {
    local n = 0;                 CONST 0; NEW_CELL n                (n is captured: it lives in a cell)
    return fn() { return ++n; }; CLOSURE counter/fn@3; RETURN
}
counter/fn@3:                    LOAD_UPVALUE n; INC; DUP; STORE_UPVALUE n; RETURN
                                 (upvalue 0: n, from the enclosing function's slot 0)
```

Each function literal becomes a function of its own (named
`<enclosing>/fn@<line>`), placed after the top-level and member functions in
`Funcs`. A local gets a cell when its name occurs anywhere inside a function
literal nested in its function. This is a safe over-approximation: at worst
a variable gets a cell it does not need.

### 6.11 Generators

<!-- disasm countdown
countdown(n, step = 1) {
    for (local i = n; i > 0; i -= step) yield i;
}

main() {}
-->
```
countdown(n, step = 1) {         JUMP_IF_ARG 1 -> G; CONST 1; STORE_LOCAL step
                              G: GENERATOR                          (the call returns here)
    for (local i = n; i > 0;     LOAD_LOCAL n; STORE_LOCAL i; JUMP test
         i -= step) yield i;  top: LOAD_LOCAL i; YIELD                (a step ends here)
                                 ARITH_LL SUB i, step; STORE_LOCAL i
                           test: CMP_JUMP_LK if i > 0 -> top
}                                GEN_RETURN                         (the generator is done)
```

A function is a generator function when its body has a `yield` outside
the function literals in it; `GENERATOR` comes after the prologue, so the
arguments are checked and the defaults computed when it is called, as for
any function. `return` in it takes no value (it is `GEN_RETURN`), `yield;` yields nil, and a
constructor cannot yield (compile errors).

---

## 7. The .kkc file format

All numbers are unsigned varints (`uv`, as in Go's `encoding/binary`) unless
noted; `str` is a `uv` length followed by that many bytes.

```
"KUKL"                       4 bytes: magic
uv   format version          13
uv   flags                   0 (1: a module, below)
uv   main                    global index of main
uv   n, then n globals       str name, byte kind (0 variable, 1 function, 2 built-in, 3 class, 4 native),
                             uv function or class index (0 for the others)
uv   n, then n classes       str name, uv base+1 (0: none), str native base ("": none),
                             uv n + str (own data members), uv n + str (own static data members),
                             uv n + methods: str name, byte static (0/1), uv function+1 (0: not defined)
function                     the init function
uv   n, then n functions     Funcs, in order
u32  CRC-32 (IEEE) of everything before it, little-endian
```

A function:

```
str  name, str file, uv line
uv   required, uv optional, byte rest (0/1), uv named entry (NamedEntry; 0: none)
uv   slots, uv max stack, uv cache slots
uv   n + str                 slot names
uv   n + upvalues            str name, byte from-local (0/1), uv index
uv   n + bytes               code
uv   n + constants           byte tag: 0 nil, 1 false, 2 true,
                               3 int (a zigzag varint), 4 float (8 bytes, IEEE bits), 5 string (str),
                               6 decimal (str: its text, "12.50")
uv   n + line entries        uv pc, uv line
uv   n + jump tables         min (a zigzag varint), uv n + targets (uv target+1, 0: none)
```

**Versions**: the format version changes whenever the instruction set or the
layout changes (version 2: milestone 12's superinstructions and inline
cache slots; version 3: native globals; version 4: `THROW` takes only
`Error` objects; version 5: jump tables, `SWITCH_TABLE`, `ADD_LOCAL`;
version 6: native base classes, `CALL_NATIVE`; version 7: `ARITH_LK`,
`CMP_JUMP_LK`; version 8: `INDEX_LL`, `GET_MEMBER_L`, `ARITH_LL`,
`CMP_JUMP_LL`, `ARITH_K`, `CMP_JUMP_K`; version 9: generators,
`GENERATOR`, `YIELD`, `ITER_CLOSE`; version 10: `GEN_RETURN`, for steps
in the loop that walks the generator; version 11: `YIELD_VALUE`,
`ITER_SEND`, for `send` and `yield from`; version 12: named arguments,
`ABSENT`, `JUMP_IF_GIVEN`, `NAMED_CALL` and a function's named entry;
version 13: decimal constants, tag 6). `BREAK` came later
without a new version: it is only in the debugger's copy of the code, and a
file that holds one is refused. A reader refuses any version other
than its own, telling the user to compile the program again. Built-ins and
the names of native modules are referred to by name, so a program that uses
one the running `kukel` does not have is refused when the VM is set up to
run it (`kukel exec`), as is a program without the prelude's `Error` class;
`Decode` and `kukel disasm` accept such files. A program's modules written
in Kukel are inside the file (section 6.1).

**Modules compiled on their own** (`kukel build -module`) use the same
format with flags 1, and a different body:

```
str  name                    the module's name
str  header                  its declarations as Kukel source: function bodies and the
                             initializers of globals blanked out (their lines kept)
uv   n, then n globals       str name, byte kind: what global indexes in the code stand for
uv   n, then n classes       str name, uv n + str (data members, inherited ones first),
                             uv n + str (static data members)
uv   n, then n names         functions of other modules (and of the prelude) the code
                             refers to: index len(code)+i
uv   init                    the function (in the code) that initializes its globals
uv   n, then n functions     the module's own functions (definitions, literals, init)
u32  CRC-32 (IEEE)
```

A program that uses the module is compiled with the header in place of the
module's source: pass 1 gives the module's names, classes and member
functions their indexes as for a source module. Pass 2 then *links* the
code instead of compiling bodies: a definition goes into the slot of its
function, function literals and the init function after the others, and
every global, class and function index operand (`LOAD_GLOBAL`,
`STORE_GLOBAL`, `LOAD_STATIC`, `STORE_STATIC`, `CALL_DIRECT`, `CALL_NATIVE`,
`LOAD_FUNC`, `CLOSURE`) is rewritten by name. The program's init function calls the
module's init function (`LOAD_FUNC`, `CALL 0`, `POP`) where the module's
initializers would run. Data member indexes are not names: the data
members of the module's own classes, and of the classes whose static data
members its code reads, must be what they were when it was compiled, or
linking fails. A program with linked code is verified (section 5) like a
loaded one.

---

## 8. Loading: the verifier and run-time guards

`Decode` checks the magic, version and checksum, refuses counts larger than
the file or the limits (65536 items of any one kind), numbers above
2<sup>31</sup>−1 and flag bytes other than 0 and 1, and then runs `Verify`. A program that passes cannot
make the VM crash or read outside its data.

**The verifier checks:**

- globals, classes and methods refer to functions and classes that exist; a
  base class comes before its derived class, and a class with a native
  base has no other; `main` is a function;
  functions have their own index;
- per function: parameter, slot, stack and cache counts are in range;
- no `BREAK` (it belongs to the debugger's copies only);
- at most one `GENERATOR`, reached with an empty operand stack and no
  handlers; `YIELD`, `YIELD_VALUE` and `GEN_RETURN` only in a function
  that has a `GENERATOR`, and `GEN_RETURN` with no handlers left, as a return;
- every instruction is known and complete, and its operands are in range:
  constants, slots, globals, functions, classes and their statics, upvalues,
  cache slots, jump tables; member names are string constants; the
  operations of `ARITH_LK`, `ARITH_LL` and `ARITH_K` (`ADD` to `SHR`), the
  comparisons of `CMP_JUMP` and the `CMP_JUMP_` forms,
  `TRY_PUSH` kinds and `ITER_NEXT` counts are valid;
- each inline cache slot is used by one instruction only (as the compiler
  does), so one member name can never get the method found for another;
- jump targets, also those in jump tables, land on the start of an
  instruction;
- following every path from the start and from every handler:
  - the stack depth is the same at an instruction on all paths, never too
    low for what it pops, and never above `MaxStack`;
  - the number of registered handlers is the same on all paths, `TRY_POP`
    has one to remove, and returns happen with none left;
  - no path runs past the end of the code.

The compiler's output always passes. The test suite verifies every program
it compiles, which also checks the compiler's own bookkeeping.

**What only the VM can check** raises an `InternalError` exception instead
of crashing: a value of the wrong kind where an instruction expects a cell,
an iterator, a vector being built or a pending exception; `LOAD_MEMBER` or
`STORE_MEMBER` without `this` or beyond the object's data members;
`LOAD_UPVALUE`/`STORE_UPVALUE` outside a closure or beyond its cells;
`CLOSURE` capturing a slot that holds no cell, or an upvalue that is not
there; `TRY_POP` whose innermost handler belongs to another frame;
`YIELD` or `YIELD_VALUE` outside a step of its generator, `GENERATOR` in a running
generator's frame or a constructor's, or with a handler of its frame
registered (a loop's, which the verifier does not see), `ITER_CLOSE` of a generator whose
loop handler is not the innermost one (`ITER_SEND` on a slot that holds no
generator's iterator does nothing);
`CALL_NATIVE` of a global that is not a native class, or on an object that
is not of that class (the Go code would find a Go value of another type);
an unknown opcode. Inline caches cannot make the VM crash: an entry is only
trusted for the class and the kind of member it was filled for. A fatal
exception (the step limit, cancellation, `exit`) drops the try handlers of
the frames it leaves, so a VM can be used again afterwards (an embedded
interpreter is). `new` of a native class without a constructor is a
`TypeError`, also through a variable.

The fuzz tests (`make fuzz`) feed mutated files and arbitrary code to the
loader and run whatever it accepts under a step limit, looking for crashes.
`FuzzScheduler` (internal/modules/taskmod) makes programs of tasks that
send, receive, close, `alt`, pass, sleep, cancel, join and spawn on a few
channels, and checks that each ends (only as it may: normally, with a
`DeadlockError` or at the step limit), the same way twice, and that the
channels deliver only what was sent on them, once, and to each task in the
order the sends started.
