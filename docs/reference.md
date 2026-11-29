# The Kukel language

Kukel is a small, dynamically typed language with C-like syntax, classes,
closures, generators and exceptions. `kukel` compiles Kukel source (`.kkl` files) to
bytecode for a stack machine and runs it, or stores the bytecode in a `.kkc`
file to run later.

The formal grammar is in [`syntax.ebnf`](../syntax.ebnf); this document
describes what programs mean. How they are compiled and executed is
specified in [vm.md](vm.md). What stays working from one release to the
next is in [compatibility.md](compatibility.md).

```
// hello.kkl
main(args) {
    println("hello,", len(args) > 0 ? args[0] : "world");
}
```

```
$ kukel run hello.kkl -- Kukel
hello, Kukel
```

## Contents

1. [Running programs](#1-running-programs)
2. [Lexical structure](#2-lexical-structure)
3. [Values and types](#3-values-and-types)
4. [Programs and definitions](#4-programs-and-definitions)
5. [Statements](#5-statements)
6. [Expressions](#6-expressions)
7. [Functions and closures](#7-functions-and-closures)
8. [Classes and objects](#8-classes-and-objects)
9. [Exceptions](#9-exceptions)
10. [Built-in functions](#10-built-in-functions)
11. [Modules written in Go](#11-modules-written-in-go): db, encoding, events, fs, json, net, os, p9, process, re, strings, task, term, time, tk (with the build tag tk), toml, utf8, uuid, worker, zmq
12. [Modules written in Kukel](#12-modules-written-in-kukel): iter, logging, mail, proc

---

## 1. Running programs

| Command | What it does |
|---|---|
| `kukel run [-tasks wait\|end] a.kkl b.kkl [-- args]` | Compile the files as one program and run it; the arguments after `--` go to `main`. `-tasks wait`: when `main` returns, the program waits until its tasks ([task](#task)) have ended; `end` (the default) ends them with `main` |
| `kukel a.kkl [args]`, `kukel prog.kkc [args]` | The same as `kukel run a.kkl -- args` (`kukel exec` for a `.kkc` file): every argument after the file goes to `main`, also a `--`. So a script whose first line is `#!/usr/bin/env kukel` runs as a command (`./script a b`); a file whose name ends in `.kkl` or `.kkc`, or that is a regular file, is taken for this, a command name first |
| `kukel check a.kkl ...` | Compile only and report the errors; prints nothing when the program is fine |
| `kukel build [-o prog.kkc] a.kkl ...` | Compile to a bytecode file (default name: the first file with `.kkc`). `-o` naming a `.kkl` file or one of the source files is a usage error |
| `kukel build -module [-o m.kkc] m.kkl` | Compile module `m` on its own into `m.kkc`, which programs can use instead of `m.kkl` (see [Modules](#modules)). The file name must be the module's name (`util.kkl`, not `my-util.kkl`); a file with a NUL byte is refused. `-o` and `-module` (also `--module`) may come anywhere among the arguments |
| `kukel exec [-tasks wait\|end] prog.kkc [--] [args]` | Run a bytecode file (a first `--` is skipped; `-tasks` as for `run`). A module compiled on its own is not a program: `exec` and `disasm` refuse it |
| `kukel disasm prog.kkc` or `kukel disasm a.kkl ...` | Show the bytecode in readable form |
| `kukel run -nofuse ...`, `kukel build -nofuse ...`, `kukel disasm -nofuse ...` | Compile without the instructions that do the work of several (`-nofuse` comes first), to compare; see [docs/vm.md](vm.md) |
| `kukel repl [a.kkl ...]` | Read declarations and statements and run them as they come (see [The REPL](#the-repl)); with files, their declarations come first (`main` is not called) |
| `kukel debug a.kkl ... [-- args]` | Run the program under the debugger: breakpoints, stepping, values (see [The debugger](#the-debugger)) |
| `kukel profile [-o report.txt] [-pprof prof.pb.gz] [-cpu] a.kkl ... [-- args]` | Run the program as `run` does, then report where its time went: the functions and lines that took it, with call counts, also of workers (see [The profiler](#the-profiler)); `-pprof` also for `go tool pprof`; Ctrl-C stops the program and writes the report |
| `kukel dap` | The debugger for editors: the Debug Adapter Protocol on standard input and output, which an editor starts (see [docs/debugging.md](debugging.md): Visual Studio Code, Neovim, Helix, Emacs) |
| `kukel fmt [-w \| -l] [-strict \| -vertical] [-linelength n] a.kkl ...`, `kukel fmt [-strict \| -vertical] [-linelength n] -` | Format source files: indentation (4 spaces; `case` labels one level into the switch, their statements two) and the spaces between tokens (`{ }` becomes `{}`; a comment at the end of a line keeps its distance); line breaks and comments stay, at most one blank line in a row; CRLF line ends become LF (not inside a string or a `/* */` comment: those stay as written). A line that continues a statement outside brackets (`return c &&` and then `d;`) is indented one level more than the statement's first line. A line that starts with a closing bracket lines up with the line that opened it, also when more follows (`}, 1);` after `f(fn() {`); a comma at the end of a list stays, so a list with one item per line and its closing bracket on a line of its own formats as in Go. A statement that starts a line with `if`, `while`, `do`, `for`, `switch`, `try` or `with` (also after a label: `outer: for`, and with the label on a line of its own, where the blank line goes above the label) gets a blank line before it (above the comments right above it), except as the first statement of a block, after a label on its own line or a `case`, as the statement of `else` or a header without braces, or as the `while` of a `do`. The output is checked to give the same tokens and comments as the input; a file it cannot format safely is refused with an "internal error".  Prints the result, or rewrites the files (`-w`), or lists the files whose formatting differs (`-l`; `-w` and `-l` together are a usage error). A file with a syntax error or a NUL byte is left alone, and the exit code is 1. `kukel fmt -` formats standard input to standard output (for editors; with `-w`, `-l` or files it is a usage error). **`-strict`** also puts braces around the statement of each `if`, `else`, `for`, `while`, `do` and `with` that has none (not around the `if` of an `else if`, and not around a `local` declaration there, which is an error either way), and puts every function and member function definition on several lines: each statement of its blocks on a line of its own, also when it fits on one (`f() { return 1; }`); each top-level declaration (`use`, `global`, `const`, a class, a function) starts a line of its own too. Function literals get the braces but keep their lines, except one written on one line that a list inside it splits: then each of its statements and its `}` get a line of their own (`f(fn() { local w = [1, 2, 3, 4]; return w; });` becomes `f(fn() {`, the split `local w = [ ... ];`, `return w;` and `});` on lines of their own); an empty body stays `{}`. Comments stay where they are: a `{` goes before a comment between a header and its statement (`while (a) { // why`), and a `}` it adds after the comments at the end of the statement's line (on the next line after a `//` comment), so that they stay with the statement. A block written on one line that it puts on several gives a comment at the end of that line to the line of its `{` (`f() { return 1; } // why` becomes `f() { // why` and the rest); an `else` on the line after the `}` of its `if` (with nothing between) goes up to it: `} else {`. It also puts the arguments of a call, and the parameters of a function or member function definition, one per line when there are more than 3 of them, the elements of a vector or map literal when there are more than 3 of them or when it is longer than half of `-linelength` on one line (`[1, 2, 3]` stays, `[1, 2, 3, 4]` does not; a short literal inside a split one stays), and the arguments of a call, the parameters of a function or member function definition, or the elements of a vector or map literal when its line is longer than `-linelength` characters (120 by default; 20 to 1000; the outermost list of the line first, then what is still too long): a line break after the `(` and after each `,`, a `,` after the last item (syntax version 7), the `)` on a line of its own at the indentation of the line the list starts on, the items one level deeper; a call, vector or map literal that holds such a list among its items (not inside a function literal's body) gets its own items one per line too, and so on outward. Comments go with the item they are next to. Calls are `f(...)`, `p->m(...)`, `new C(...)` and `Base::m(...)`; the parameters of function literals and the declarations in a class stay. **`-vertical`** does all that `-strict` does, and puts one item per line in every call with 2 or more arguments, every definition with 2 or more parameters, and every vector and map literal with 2 or more elements (`println(x);`, `f();` and `[1]` stay). `-linelength` goes with `-strict` or `-vertical` (alone it is a usage error). The output is checked to differ from the input only by those braces, line breaks and commas |
| `kukel tokens a.kkl ...`, `kukel ast [-pos] a.kkl ...` | Show the tokens or the syntax tree of each file (for debugging; `-pos`, before the files, adds positions) |
| `kukel version` (also `-version`, `--version`) | Show the version (with the commit and the Go version), the bytecode format, the version of Unicode the module `utf8` knows, the modules written in Go, with the databases `db` can open (`db (SQLite, PostgreSQL, MySQL)`): a `kukel` built with tags may lack some (see the README), and the modules written in Kukel |
| `kukel help` (also `-h`, `-help`, `--help`) | Show the commands (`kukel` without a command shows them too, with exit code 2) |

A compile reports several errors at once, in the order of the source: the
first syntax error of each file, and otherwise the first error of each
definition, of each function and of each global initializer (at most 10
are shown, with a count of the rest). Errors in the definitions (names, classes, constants) are reported
without compiling the function bodies, whose errors could only be their
consequences.

The exit code is `main`'s result when it returns an int, else 0. A compile
error or an uncaught exception gives exit code 1; `exit(code)` ends the
program with that code. A wrong command line (an unknown command, a missing
file name, `-o` without a name or naming a source file, an option the
command does not have, such as `kukel fmt -d`: a file whose name starts
with `-` is given as `./-name`; `-` as a file anywhere but in `kukel fmt -`,
a `.kkc` file where source files go (only `exec` and `disasm` take one),
arguments after `kukel help` or `kukel version`) gives exit code 2.
Messages that are not about a place in the source start with `kukel:`
(`kukel: a.kkl: no such file or directory`). Output that cannot be
written (standard output on a full disk, say) is such an error, with exit
code 1: `kukel: write /dev/stdout: no space left on device`. The operating system keeps only the low 8 bits
of an exit code: `return 263` exits with 7, `return -1` with 255.

Files used as modules (`use name;`) are found next to the file that uses
them or through `KUKEL_PATH`; see [Modules](#modules).

A `.kkc` file starts with a format version; a file written by another
version of the format is refused (compile the program again). Files are
checked when they are loaded, so a damaged file gives an error instead of
running.

### The REPL

`kukel repl` reads the program piece by piece. A piece is either
declarations (functions, member function definitions, classes, `global`,
`const`, `use`) or statements, as in a function body; it ends when it parses
completely, so a piece can span several lines. A blank line ends a piece
that is still incomplete (and shows its error); the end of the input ends
the session. `readline()` in a piece reads the next line of the same
input. Files given to `kukel repl` that do not compile end it at once
(exit code 1). On a terminal it shows a banner and prompts (`>`, `...` for
more lines of a piece); with input from a pipe or file it shows neither.
A piece runs as soon as it is read: the initializers of its
global variables, or its statements. Every piece shares the program and its
state with the pieces before it:

```
> local n = 10
> sq(x) {
...     return x * x;
... }
> sq(n) + 1
101
```

- A statement without its final `;` gets one when that completes the
  piece. A line that is the header of an `if`, `else`, `while`, `for` or
  `with` (`if (x > 0)` alone) is not taken as a statement with an empty
  body: its statement comes on the next line. A definition's `{` goes on the line of
  its header (`f(x)` alone is a call).
- An `if` without an `else` waits for one more line. A line that starts
  with `else` joins it; an empty line (or the end of the input) runs it at
  once; any other line runs it and is then read as the next piece (or by
  a `readline()` in the `if`). Comment lines in between stay with the `if`.
  In the same way a `try` with a `catch` but no `finally` waits for a line
  that starts with `finally`.

```
> local x = 3
> if (x > 5) {
...     println("big");
... }
... else {
...     println("small");
... }
small
> if (x == 3) println("three")
... println("next")
three
next
```

- A `local` variable declared at the top level of a piece lives as long as
  the session: it is a global variable of the program (declared again, it
  is the same variable). Locals inside blocks are local as usual.
- When the last statement of a piece is an expression (not an assignment or
  `++`/`--`), its value is shown, unless it is `nil`; strings are quoted.
- A member function declared in a class can be defined in a later piece;
  until then, calling it is an error.
- A piece with a compile error adds nothing; a runtime error stops the piece
  but not the session. `exit(code)` ends the session with that code.
- `use name;` finds a module file in the current directory or through
  `KUKEL_PATH`. Positions in messages name the piece: `<input 3>:1:5`.
- A worker sees the global variables of the session with their initial
  values, as a worker of a program does; session `local`s are `nil` there.
- On a terminal the input line can be edited: the arrow keys, Home and
  End, Ctrl-A and Ctrl-E (start and end), Ctrl-K and Ctrl-U (delete to the
  end, to the start), Ctrl-W (the word before). Up and down go through the
  lines typed before, also in earlier sessions: the last 1000 are kept in
  `~/.kukel_history`, or in the file `KUKEL_HISTORY` names
  (`KUKEL_HISTORY=` keeps none; blank lines are not kept). Ctrl-C drops
  the line or the incomplete piece; Ctrl-D on an empty line ends the
  session. A program's `readline()` reads its line with the same editing
  (a line typed ahead goes to the program, not to the next prompt; the
  lines it reads are not kept), and Ctrl-C or Ctrl-D there is the end of
  its input. At other times while a piece runs, Ctrl-C stops `kukel`.

### The debugger

`kukel debug prog.kkl [-- args]` runs the program and stops before the
first line that runs, where it reads commands: the first line of `main`,
or of a global initializer when the program has one (also one of a
module). For this `shop.kkl`:

```
// A small shop: a cart of items and prices.
class Cart { items; Cart(); add(name, price); total(); }

Cart::Cart() {
    items = {};
}
Cart::add(name, price) {
    items[name] = price;
}
Cart::total() {
    local t = 0;

    for (local k, p in items) {
        t += p;
    }
    return t;
}

// The program.
main() {
    local cart = new Cart();
    cart->add("pen", 1.5);
    println(cart->total());
}
```

a session goes like this:

```
$ kukel debug shop.kkl
main at shop.kkl:21
   21      local cart = new Cart();
(kdb) b Cart::add
breakpoint 1 at shop.kkl:8
(kdb) c
breakpoint 1, Cart::add at shop.kkl:8
    8      items[name] = price;
(kdb) p name
"pen"
(kdb) p this->items
{}
(kdb) bt
*0 Cart::add (shop.kkl:8)
 1 main (shop.kkl:22)
(kdb) finish
main at shop.kkl:23
   23      println(cart->total());
(kdb) c
1.5
the program ended (exit code 0)
```

| Command | |
|---|---|
| `break file:line`, `break line`, `break function` (`b`) | Stop at that line (a line alone: of the file of the frame `frame` selected, else of the current one), or where a call of a function starts (`main`, `Shape::area`, `util::f`; once per call, also when a loop begins on its first line); a line without code moves the breakpoint to the next line with code. With `if condition` after it (`b 12 if i == 3`), only when the condition (an expression as `print` takes) holds there: one that `print` would refuse is refused here, and one that fails when checked (an unknown name, an index out of range) stops, with the error |
| `delete [n]` (`d`), `breaks` | Remove breakpoint `n`, or all; list them (with the function of a function breakpoint) |
| `continue` (`c`) | Run to the next breakpoint |
| `step` (`s`), `next` (`n`) | To the start of the next line: also into a call, or over calls. In a program with tasks, the next line of the same task (a breakpoint in another task still stops) |
| `finish` (`f`) | Until the current function has returned (to the next line of its caller); with tasks, in the same task |
| `print expression` (`p`) | The value of an expression without side effects: literals, names (a variable (parameter, local, captured), `this`, a data member of `this`, a static data member (`count` in a member function of its class, `C::count` anywhere), or a global (`count`, `util::count`; in a function of a module its own globals come first)), the operators, `?:`, indexing and members (`p v[i] + 1`, `p m["key"]`, `p this->items`, `p n > 0 ? "yes" : "no"`). Calls, assignments, `++`/`--`, `new` and function literals are refused: they could change the program. Constants (`const`) are not found: the compiler puts their values into the code. A long value is shortened: at most 100 elements of a vector or map and about 1000 characters, `…` for the rest; a byte of a string that is not part of valid UTF-8 shows as `\xNN` |
| `locals` | The variables of the frame: `this` in a member function, captured variables, then the parameters and locals in scope (of two with one name, the later one is the one the code sees). Static data members are not listed: `print` them |
| `backtrace` (`bt`), `frame n` | The calls, innermost first; look at frame `n` (for `print`, `locals`, `list` and `break line`). In a program with tasks, the calls of the task that runs, named first (`task 1 (worker):`) |
| `tasks` | The tasks of module `task` that have not ended, and where each is: `*1 worker: running, in busy (p.kkl:3)`, ` 0 main: waiting, in main (p.kkl:17)`, ` 3 worker: ready, in busy (p.kkl:3)`, ` 2 worker: not started`; the running one is marked `*` |
| `list [line]` (`l`) | The source around the current line, or around `line` |
| `quit` (`q`) | End the program, with exit code 0 (also the end of the input) |
| `help` (`h`) | The commands |

- It stops at the start of lines only (a line with several statements is
  one stop), also in global initializers and in event handlers.
- Looking never changes the program: `print` reads, it calls nothing.
  (`kukel dap`, the debugger for editors, can change values: see
  [docs/debugging.md](debugging.md).)
  A function shows the locals in scope where it is; one from a `.kkc`
  module, compiled without that information, shows all its slots, and a
  slot that two blocks share has both names (`i/w`).
- In a program with tasks (module `task`), where it stopped names the
  task: `busy at p.kkl:3, task 1 (worker)`.
- Only the main interpreter stops; workers run on. The program reads its
  input (`readline`) from the same input as the debugger.
- An exception that no `try` catches (a `finally` does not count) stops
  the program where it is thrown, before it ends: `uncaught Error: boom
  (continuing ends the program)`, then the line. `bt`, `frame`, `locals`
  and `print` show the state; `continue` (or `step`, `next`, `finish`)
  lets the program end as it would without the debugger, with the trace.
- When the program ends, `kukel debug` says so, with the exit code.

### The profiler

`kukel profile prog.kkl [-- args]` runs the program as `kukel run` does,
and then reports where its time went: which functions and lines, and how
often each function was called. For this `primes.kkl`:

```
use time;

// isPrime tests by dividing: slow on purpose.
isPrime(n) {
    for (local d = 2; d * d <= n; d++) {
        if (n % d == 0) {
            return false;
        }
    }
    return n > 1;
}

main() {
    local count = 0;

    for (local n = 0; n < 200000; n++) {
        if (isPrime(n)) {
            count++;
        }
    }
    time::sleep(0.1);                    // waiting counts too
    println(count, "primes");
}
```

the report (on standard error) is:

```
0.343 s in 231 samples, one every 1.48 ms on average (wall time, with waiting).
The time of built-ins and Go functions counts on the line that calls them.

Functions, by their own time (total: with the functions they call):
        own      %      total      %       calls  function
    0.228 s  66.6%    0.228 s  66.6%      200000  isPrime (primes.kkl:4)
    0.115 s  33.4%    0.343 s 100.0%           1  main (primes.kkl:13)

Lines, by their own time (the 4 slowest):
        own      %  line
    0.228 s  66.6%  primes.kkl:5  for (local d = 2; d * d <= n; d++) {
    0.102 s  29.6%  primes.kkl:21  time::sleep(0.1);                    // waiting counts too
    0.010 s   2.8%  primes.kkl:17  if (isPrime(n)) {
    0.003 s   1.0%  primes.kkl:16  for (local n = 0; n < 200000; n++) {

Built-ins and Go functions, by calls:
       calls  function
           1  println
           1  time::sleep
```

| Option | |
|---|---|
| `-o report.txt` | The report to that file instead of standard error |
| `-pprof prof.pb.gz` | Also the profile in Go's pprof format: `go tool pprof -http=: prof.pb.gz` shows it as a flame graph or a call graph, `-list isPrime` the source with the time of each line, `-top` the functions |
| `-cpu` | Running time only: the time spent waiting in `time::sleep`, `events::run()`, a worker's `receive` and `wait`, `readline` (also of `fs::stdin()`, pipes and terminals), and the waits of modules `zmq` and `p9` is left out. All other time counts, also the work of built-ins and Go functions (`sort`); so does the time of reading and writing files |

- It samples: every millisecond the VM notes where the program is, at
  the next point where it looks anyway (where a loop jumps back, at a
  call, after a built-in or Go function returns). The times are close for
  what runs long enough (a tenth of a second or more); the calls are
  counted exactly.
- Each sample weighs the time since the one before (with `-cpu`, less the
  waiting meanwhile), so the times add up also when samples come late:
  after a long built-in, or with `GOMAXPROCS=1` (one CPU), where they come
  about every 20 ms instead of every millisecond. The header gives the
  real average time between samples; with few samples the times are
  rougher.
- A function's own time is the time it was the innermost call; its total
  time adds what it called. A recursive function counts once in a stack.
  Deep stacks are kept whole.
- The time is wall time: waiting shows on the line that waits (above: the
  `time::sleep`), as does the time of a built-in or Go function (`sort` of
  a large vector): on the line that calls it.
- Lines: the time inside a loop shows on the loop's own line, where it
  jumps back (above: line 5 has the time of line 6 too); calls and
  built-ins show on their lines. For finer lines, move the work into a
  function.
- Workers are profiled too: their functions and Go functions are marked
  with the worker's name (`[worker 1: f]`), and a list gives the time of
  each interpreter. The percentages are then of the time of all
  interpreters together, which can be more than the wall time of the run
  (the list gives that too). A worker still running when the report is
  written has its calls counted up to its latest sample; the report says
  so. Event handlers show under the `events::run()` that runs them.
- Tasks (module `task`): a sample is of the task that runs, and a list
  gives the time of the tasks by the function they run (`main` for the
  program's `main`), with how many of them the samples saw (a task that
  ran between two samples is not seen). A time in which every task waits
  (for time, input, the network, ...) shows, as other waits do, on the
  line of the task that was waiting for what came; with `-cpu` it is left
  out. In the `-pprof` file each sample has the label `task`, the function
  its task runs (`main` for `main`), so that `go tool pprof -tagfocus
  task=serve` shows the tasks that run `serve` only, and `-tags` the time
  of each.
- The report also comes when the program fails or calls `exit`; the exit
  code is the program's. On Ctrl-C (SIGINT) the program is stopped (its
  workers too), the report (and the `-pprof` file) is written, and kukel
  ends as an interrupted program does (exit status 130 in a shell). A
  program that does not stop within a second, because it waits where it
  cannot be stopped (`readline`), gets its report while it waits.
- Profiling slows a program by up to about 10%; a program that is not
  profiled pays nothing for it.

## 2. Lexical structure

**Comments**: `// to the end of the line`, `# to the end of the line` (so a
first line `#!/usr/bin/env ...` is allowed) and `/* ... */` (not nested; a
`/*` without `*/` is an error).

**Identifiers**: ASCII letters, digits and `_`, not starting with a digit,
at most 255 characters; case matters. (Other characters, also UTF-8
letters, are an error outside strings and comments.)

**White space**: spaces, tabs, newlines, carriage returns, form feeds and
vertical tabs separate tokens.

**Nesting**: expressions and statements may nest at most 1000 levels deep
(parentheses, blocks, ...); deeper is a compile error.

**Keywords**: `break case catch class const continue default do else
false finally fn for global if in local new nil return static switch this
throw true try use while with yield`.

**Integers**: `42`, `1_000_000` (`_` only between digits), `0xFF_FF`,
`0b1010` (also `0X`, `0B`). A leading zero does not mean octal. Decimal literals go up to
9223372036854775807 (and `-9223372036854775808`); hexadecimal and binary
literals may use all 64 bits (`0xFFFFFFFFFFFFFFFF` is -1): at most 16 hex
or 64 binary digits, leading zeros included.

**Floats**: `1.5`, `1.`, `.5`, `2e10`, `1.5E-3`. A value beyond the float
range is an error; one too small to represent is 0.0 (`1e-400`). A number
literal is at most 255 characters long.

**Decimals**: `12.50d`, `3d`, `.5d`, `1_000.00d`, `1.5e3d` — a number in
base 10 with the suffix `d` (only base 10: `0x12d` is a hex int). Its
*scale*, the digits after the point, is that of the text less the
exponent, and at least 0: `12.50d` has scale 2, `1.5e3d` is `1500`. At
most 1000 significant digits and a scale of at most 1000. (Syntax version
12, Kukel v1.6.)

**Characters**: `'a'`, `'\n'`, `'\''` — one byte, whose value is an int (its
code): `'A'` is 65.

**Strings**: `"text"`, which may span lines. Escapes: `\n \t \r \0 \\ \" \'`,
`\x41` (one or two hex digits: a byte) and `\u{E9}` (one to six hex
digits: a character by its code, written as UTF-8, so `"caf\u{E9}"` is
`"café"` and `"\u{1F600}"` is four bytes). A code above `10FFFF` or a
surrogate (`D800` to `DFFF`) is an error, and so is `\u` in a character
literal, which is one byte. Any other escape is an error. (`\u{...}`:
syntax version 9, Kukel v0.37.)
Strings are sequences of bytes; UTF-8 text passes through unchanged, and
the module [`utf8`](#utf8) counts and cuts it by character. (A raw
NUL byte in the source ends its line, as if the rest were a comment;
`kukel fmt` and `kukel build -module` refuse such a file.)

---

## 3. Values and types

| Type | `typeof` | Examples |
|---|---|---|
| nil | `"nil"` | `nil` |
| bool | `"bool"` | `true`, `false` |
| int | `"int"` | `42`, `-7`, `'a'` (64-bit, wrapping around) |
| float | `"float"` | `1.5`, `1e300` (64-bit IEEE) |
| decimal | `"decimal"` | `12.50d`, `decimal("0.1")` (base 10, exact; keeps its scale) |
| string | `"string"` | `"hello"` (immutable bytes) |
| vector | `"vector"` | `[1, "two", [3]]` |
| map | `"map"` | `{"a": 1, 2: "b"}` |
| function | `"function"` | `main`, `fn(x) { return x; }`, `p->method`, `println` |
| class | `"class"` | `Point` |
| object | `"object"` | `new Point(1, 2)` |

**Truth**: `nil`, `false`, `0`, `0.0` and a zero decimal (`0d`, `0.00d`) are false; everything else is true,
including `""`, `[]` and `{}`.

**Sharing**: vectors, maps and objects are shared, not copied:
`local w = v; push(w, 1);` changes `v` too. Use `slice(v, 0)` for a copy.

**Equality** (`==`, `!=`): numbers by value, exactly (`1 == 1.0`,
`12.50d == 12.5d`, `2.5d == 2.5`, but `0.1d != 0.1`: the float is not
exactly 0.1), strings by
content, `nil` and booleans by value; vectors, maps, objects, classes and
functions only when they are the same one (`[1] == [1]` is false); bound
methods when they are the same member function of the same object
(`p->m == p->m` is true). Values of different types are never equal (except
int, float and decimal).

**Printing**: `print`/`str` show strings as they are; inside vectors, maps
and objects strings are quoted. Floats always show a `.` or an exponent,
in the shortest form that reads back as the same float: an exponent below
1e-4 and from 1e6 on (`1.0`, `123456.0`, `1e+06`, `1.5e-05`, `inf`,
`nan`). Decimals show their digits and scale, never an exponent (`12.50`,
`1500`), and inside vectors, maps and objects a `d` after them (`[12.50d,
12.5]`), so that they differ from floats. Objects print as `Point{x: 1, y: 2}`; a container inside itself
prints as `[...]`, `{...}` or `Point{...}`. Functions print as
`<function main>`, `<function P::f>` (a static member function) or
`<function main/fn@4>` (a function literal on line 4), built-ins as `<builtin println>`, classes as
`<class P>` and bound methods as `<method P::m>`.

---

## 4. Programs and definitions

A program is one or more files; each holds definitions, in any order:

```
global count = 0, names;        // global variables (nil without a value)
const MAX = 100, HALF = MAX / 2; // constants, computed when compiling
square(x) { // a function
    return x * x;
}
class Point { x, y; Point(x, y); } // a class (see section 8)
Point::Point(x, y) {
    this->x = x;
    this->y = y;
}

main(args) {
    println(
        square(MAX),
        HALF,
        count,
        names,
        new Point(1, 2),
    );
}
```

- All top-level names (globals, constants, functions, classes) of the
  program, the built-in functions and the classes `Error` and `Generator` share one name
  space (modules have their own, see [Modules](#modules)): each name
  is defined once, and the built-in names cannot be redefined or assigned.
  A local, parameter or member may reuse a built-in's name; it hides the
  built-in where it is visible.
- A name is looked up in this order, and the first one found is used: the
  locals and parameters of the function, innermost block first; the
  variables of the functions around it, for a function literal (section
  7); in a member function, or a function literal inside one, the members
  of the object (section 8); the top-level names of the program (of the
  module, in a module), and the built-ins.
- Using a name that is not defined anywhere is a compile error. Assigning to
  a constant, function, class, built-in or member function is a compile
  error (assigning to `p->m` where `m` is a member function is a
  `MemberError` when it runs).
- A constant's value must be computable when compiling: literals, constants
  defined earlier, and the unary, binary and `?:` operators on them (not
  calls). Every part is checked, also the part that
  `&&`, `||` or `?:` skips.
- Global initializers run in program order (files in command-line order)
  before `main`. A global can be used anywhere, also above its declaration;
  an initializer that runs earlier sees `nil`.
- The program starts at `main()` or `main(args)`, where `args` is a vector
  of the command-line arguments (strings). `main` has at most one
  parameter, without a default and not a rest parameter.
- Limits (the number of elements of a literal, of globals, of data
  members, ...) are in [vm.md, section 4.11](vm.md#411-limits); going
  beyond one is a compile error.

### Modules

A file can use other source files as *modules*:

```
// geometry.kkl
const PI = 3.14159;

class Circle { r; Circle(r); area(); }
Circle::Circle(r) {
    this->r = r;
}
Circle::area() {
    return PI * r * r;
}

_square(x) { // private to the module
    return x * x;
}
hypot(a, b) {
    return sqrt(_square(a) + _square(b));
}
```

```
// main.kkl
use geometry;

class Ring : geometry::Circle { inner; Ring(r, inner); area(); }
Ring::Ring(r, inner) {
    geometry::Circle::Circle(r);
    this->inner = inner;
}
Ring::area() {
    return geometry::Circle::area() - geometry::PI * inner * inner;
}

main() {
    println(geometry::hypot(3, 4), round(new Ring(2, 1)->area()));
    println(new geometry::Circle(1));
}
```

```
$ kukel run main.kkl
5.0 9
geometry::Circle{r: 1}
```

- `use name;` at the top of a file, before its definitions, loads module
  `name`: a standard module (written in Go, section 11, or in Kukel,
  section 12) if there is one by that name, else the file `name.kkl` in
  the directory of the file with the `use`,
  else in one of the directories listed in the environment variable
  `KUKEL_PATH` (separated by `:`, or `;` on Windows; empty entries are
  skipped, not taken as the current directory). In each directory a
  compiled `name.kkc` counts when there is no `name.kkl`. When none is
  found, the message names the directories it looked in, and says that
  `name` is not a standard module of this kukel either: `kukel version`
  lists them, so a module that a newer kukel has shows up as missing from
  this one (`module term not found: no term.kkl in .; nor is it a standard
  module of this kukel (kukel version lists them)`).
- A module is an ordinary source file with its own name space. Its
  top-level names are reached as `name::x`: functions (`geometry::hypot(3,
  4)`), constants (also in constant expressions), globals (which can be
  assigned), and classes (`new geometry::Circle(1)`, `class Ring :
  geometry::Circle`, `geometry::Circle::x` for a static member).
- `use` holds for the file that contains it; a file uses a module once, and
  a module cannot use itself. A module sees its own names,
  the built-ins, `Error`, and the modules it uses itself; it does not see the
  program's names. A program and its modules may define the same names.
- Top-level names that start with `_` are private: `geometry::_square` is a
  compile error outside the module. Members of a module's classes are not
  private (`p->_m()` works).
- Each module is loaded once, however many files use it, and its global
  initializers run before those of the files that use it. A module name
  stands for one file in the whole program. Modules may not use each other
  in a cycle, and a file given on the command line cannot also be a module.
- A standard module that a `kukel` was built without (build tags, see the
  README) is not found; the message names the tags.
- A module's name cannot be `Error` or `Generator`, nor a top-level name of the program or
  module whose file uses it. It may be a built-in's name: `time::now()` and
  `time()` do not mix up.
- A class of a module is printed and named in messages with its module:
  `geometry::Circle`. Its constructor is still `Circle`.
- `kukel build` stores the program and all its modules in one `.kkc` file;
  `kukel exec` does not need the module files.
- `kukel build -module util.kkl` compiles a module on its own into
  `util.kkc` (the modules it uses must be there when it is compiled; the
  file keeps the module's name, so a `util.kkc` renamed to `other.kkc` is
  an error for `use other;`). A
  program that uses `util` can then be compiled without `util.kkl`: the
  compiler links the module's code into the program. The `.kkc` file holds
  the module's declarations without function bodies and initializers (its
  "header", which the compiler reads as it reads a source module) and the
  compiled code. When the modules it was compiled against have changed in
  a way its code depends on (a class's data members, a function it calls
  that is gone), linking it is an error that says to compile the module
  again. A `.kkc` module is not a program: `kukel exec` refuses it.

With the two files above:

```
$ kukel build -module geometry.kkl     # writes geometry.kkc
$ rm geometry.kkl                      # (or move it away)
$ kukel run main.kkl                   # uses geometry.kkc
5.0 9
geometry::Circle{r: 1}
$ kukel build -o prog.kkc main.kkl     # the program with geometry's code
$ kukel exec prog.kkc
5.0 9
geometry::Circle{r: 1}
```

---

## 5. Statements

```
{ local a = 1, b; a = 2; }         // a block; locals are visible after their initializer
if (x > 0) f(); else if (x < 0) g(); else h();
while (i < 10) i++;
do { i--; } while (i > 0);
for (local i = 0; i < n; i++) ...  // the locals belong to the loop
for (i = 0, j = n; i < j; i++, j--) ...  // the comma operator: only in a for loop's first and last part
for (;;) { if (done) break; }      // no condition: until break
for (local x in v) ...             // elements of a vector, keys of a map, bytes of a string, values of a generator
for (local i, x in v) ...          // index and element; key and value; index and byte; count and value
switch (x) { case 1: case 2: ...; break; default: ... }
outer: for (...) { for (...) { if (...) continue outer; break outer; } }
return value;
yield value;                       // in a generator function (section 7)
local x = yield value;             // ... and x is what send passes
yield from g;                      // every value of g (a generator, vector, map, ...)
throw value;
try { ... } catch (e) { ... } finally { ... }
```

**Locals**: `local` declares variables in the innermost block. A declaration
must be a statement directly in a block or a `for` initializer (not, say,
the body of an `if` without braces), and may not repeat a name of the same
block.

**For-each**: a vector is walked by index while the index is below its
current length (elements added during the loop are visited); a map is
walked over the keys it had when the loop started, in insertion order,
skipping keys deleted in the meantime. A generator gives its values (with
two names, a count from 0 and the value), and so does an object whose
member function `iter()` gives a generator, such as an `fs::File` (its
lines). A loop over a generator closes it when it is left before the
generator's end (section 7). Anything else is a `TypeError`.

**Switch**: the value is compared with `==` to each `case` (`1` and `1.0`
match); control falls through to the next label until `break`. Case values
are constant expressions (with `?:` in parentheses: `case (A ? 1 : 2):`);
duplicates and a second `default` are errors.
`case` labels may appear inside nested statements (as in C), but not where
jumping to them would enter a try or with block or skip a `local`'s
initialization.
A `local` directly in a switch body is not allowed: put it in a block.

**Labels**: `name:` before a statement (on the same line as the name); a
label may not reuse the name of a label around it. `break name` leaves that
statement; `continue name` continues that loop (a label of a switch or a
block is an error there).
A plain `break` leaves the innermost loop or switch, a plain `continue`
continues the innermost loop. Neither crosses a function literal.

**Finally**: a `finally` block runs however its try block is left: at the
end, by `return`, `break` or `continue`, or by an exception. `return` in a
finally block, and `break`/`continue` out of it, are compile errors.

**With**: `with` closes what it opens, however its statement is left:

```
use db;

main() {
    with (local conn = db::open("sqlite::memory:")) {
        conn->exec("CREATE TABLE t (x)");
        println(conn->first("SELECT count(*) AS n FROM t"));   // {"n": 0}
    }                                     // conn->close() has been called here
}
```

With a class of your own: anything with a `close()` member function.

```
class Log { name; Log(name); write(s); close(); }
Log::Log(name) {
    this->name = name;
    println("open", name);
}
Log::write(s) {
    println(name + ":", s);
}
Log::close() {
    println("close", name);
}

main() {
    with (local a = new Log("a"), b = new Log("b")) {
        a->write("one");
        b->write("two");
    }
}
```

```
$ kukel run log.kkl
open a
open b
a: one
b: two
close b
close a
```

- `with (local a = e1, b = e2) statement` declares the locals (each needs a
  value) for the statement. When the statement is left (at its end, by
  `return`, `break`, `continue` or an exception), `x->close()` is called for
  each of them that is not `nil`, the last one first.
- Any value with a `close()` member function works: `fs::File`, `db::Conn`,
  `db::Cursor`, `net::Conn`, `net::Listener`, `net::UDP`, `zmq::Socket`,
  `p9::Client`, `p9::Server`, and objects of
  your own classes. A
  value without one gives a `TypeError` or `MemberError` when it is closed.
- If the statement throws and a `close()` throws too, the statement's
  exception goes on and the close failure is dropped. If only a `close()`
  throws, its exception goes on after the other locals are closed. If an
  initializer throws, the locals before it are closed.
- As with `try`, a `case` or `default` label may not be inside a `with` that
  is inside its switch.

---

## 6. Expressions

Operators, from lowest to highest precedence:

| Operators | Associativity | Notes |
|---|---|---|
| `,` | left | only in the first and last part of a `for` loop: evaluates both, gives the right one |
| `= += -= *= /= %= &= \|= ^= <<= >>=` | right | the value of an assignment is the assigned value |
| `c ? a : b` | right | evaluates `c`, then only the side it chooses |
| `\|\|` | left | gives `true` or `false`; stops when the left side is true |
| `&&` | left | gives `true` or `false`; stops when the left side is false |
| `\|` | left | bitwise or, ints only |
| `^` | left | bitwise exclusive or, ints only |
| `&` | left | bitwise and, ints only |
| `==` `!=` | left | see equality in section 3 |
| `<` `<=` `>` `>=` | left | numbers with numbers, strings with strings (byte order) |
| `<<` `>>` | left | ints; the count must be 0..63; `>>` keeps the sign |
| `+` `-` | left | `+` also joins two strings |
| `*` `/` `%` | left | |
| `-x` `!x` `~x` `++x` `--x` | right | `!x` gives `true` or `false`, the opposite of the truth of `x` (`!!x` is its truth); `~x` is the bitwise not of an int (`~5` is `-6`); `++x` and `--x` give the new value |
| `f(x)` `v[i]` `p->x` `p->m(x)` `x++` `x--` | left | `x++` and `x--` give the old value |
| `new C(...)`, `fn (...) { ... }`, `C::x`, `m::x`, literals, `(e)` | | primary expressions: they bind tightest (`new C()->m()` is `(new C())->m()`) |

**Numbers**: ints wrap around on overflow. An int with a float gives a
float. `int / int` truncates toward zero and `%` has the sign of the left
side; `/` or `%` by integer 0 is a `ZeroDivisionError` (a float division by
zero gives `inf` or `nan`). `%` with a float is the float remainder
(`7.5 % 2` is `1.5`; `7.0 % 0` is `nan`). Comparing an int with a float is
exact.

**Decimals** are exact for `+`, `-`, `*` and `%`, and keep a scale as SQL's
`NUMERIC` does: `a + b`, `a - b` and `a % b` have the larger scale of the
two, `a * b` the sum of their scales (`2.50d * 1.10d` is `2.7500`; `round`
brings it back). `a / b` is the exact quotient when it has at most 34
significant digits, at the scale of `a` less that of `b` when that is
enough (`7.50d / 2` is `3.75`, `10.00d / 4` is `2.50`); else it is rounded
to 34 significant digits, halves to even (`1d / 3d` is
`0.3333333333333333333333333333333333`); a quotient of 10^34 or more keeps
all its integer digits, and a tiny one is rounded at scale 1000. An int
with a decimal is a decimal of scale 0, exact; a float with a decimal in
`+ - * / %` is a `TypeError` (write the float as a decimal, `1.1d`, or
convert it with `decimal(x)`), while comparing them is exact. `%` has the
sign of the left side; `/` or `%` by a zero decimal is a
`ZeroDivisionError`; `d++` adds 1 and keeps the scale. A result beyond
1000 significant digits or scale 1000 is a `RangeError`. Decimals are map
keys by value too: `2d`, `2` and `2.0` are one key, as are `1.5d` and
`1.5`.

**Strings**: `+` needs two strings: `"n = " + str(n)`. `s[i]` gives a byte
as an int; strings cannot be changed (`s[i] = x` is an error).

```
main() {
    println(
        7 / 2,
        -7 / 2,
        7 % 3,
        -7 % 3,
        7.0 / 2,
        7.5 % 2,
    );
    println(
        1 << 4,
        -16 >> 2,
        5 & 3,
        5 | 3,
        5 ^ 3,
    );
    println("n = " + str(42), "ab" + "cd");
}
```

```
$ kukel run ops.kkl
3 -3 1 -1 3.5 1.5
16 -4 1 7 6
n = 42 abcd
```

**Indexing**: `v[i]` with an int from 0 to `len(v) - 1` (no negative
indexes); assigning `v[len(v)]` is an error (use `push`). `m[k]` gives
`nil` for a missing key (use `haskey` to tell a stored nil apart). Map keys
are strings and numbers (not `nan`); `1` and `1.0` are the same key.

**Literals**: `[a, b, v..]` (`v..` inserts the elements of vector `v`),
`{key: value, ...}` — keys are expressions: `{name: 1}` uses the variable
`name`; write `{"name": 1}` for a string key. A `{` that starts a statement
is a block, never a map.

**A comma at the end**: a list closed by a bracket may end with a comma:
the arguments of a call, a method call or `new`, the parameters of a
function, a member function's declaration or a function literal, and the
elements of a vector or map literal. So a list written one item per line
can end every line with a comma, and lines can be added or moved freely:

```
main() {
    local colours = [
        "red",
        "green",
    ];
    local sizes = {"s": 1, "m": 2,};

    println(len(colours), sizes["m"]);   // 2 2
}
```

A lone comma (`f(,)`, `[,]`) is an error. The lists that end with `;`
(`global`, `const`, `local`, data members), the variables of `with` and of
a `for` loop, and the comma operator take no comma at the end. (Syntax
version 7, Kukel v0.31.)

**Assignable**: variables, a module's globals (`m::x`), `C::x` (static data member), `v[i]`, `p->x`. In
`v[f()] += 1` and `p->x++`, `v`, `f()` and `p` are evaluated once.

---

## 7. Functions and closures

```
area(w, h = w) { // h is optional, its default may use w
    return w * h;
}
report(level, parts..) { // parts: a vector of the rest
    println(level, parts..);
}
sum(v) {
    local total = 0;

    for (local x in v) {
        total += x;
    }
    return total;
}

main() {
    report(
        "info:",
        area(3),
        area(2, 5),
        sum([1, 2, 3]),
    );   // info: 9 10 6
}
```

- Required parameters come first, then optional ones (with defaults), then
  at most one rest parameter (`name..`). Parameter names must differ; a
  `local` in the body may reuse one, and hides it from there on. A default runs only when the
  argument is missing (an explicit `nil` stays `nil`) and may use the
  parameters before it.
- A function without `return value` returns `nil`.
- Variables a function needs are `local` declarations in its body. (Up to
  syntax version 3, names after a `;` in the parameter list, `f(a; t)`,
  declared them; that form is now a compile error that says so.)
- `f(a, v.., b)` passes the elements of vector `v` as separate arguments
  (`v..` is allowed in argument lists and vector literals only).
- A call with the wrong number of arguments is a compile error when the
  function is known when compiling (a function written in Kukel, also of a
  module; a static member function; `Base::m(...)`; `new C(...)`), and an
  `ArgumentError` otherwise: calls through variables and `p->m(...)`, and
  built-ins and functions of modules written in Go, which check their
  arguments when they run.
- Functions are values: `local f = square; f(3);`.
- Recursion is limited to 10000 nested calls (`StackOverflowError`).

**Named arguments** (syntax version 11): an argument can be given by the
name of its parameter, `name: value`, after the positional ones:

```
box(width, height, depth = 1, label = "box") {
    return [width, height, depth, label];
}

class Point {
    x, y;
    Point(x, y);
}

Point::Point(x, y) {
    this->x = x;
    this->y = y;
}

main() {
    println(box(10, 20, label: "crate"));            // depth keeps its default
    println(box(height: 2, width: 1));
    println(new Point(y: 2, x: 1));
}
```

```
$ kukel run named.kkl
[10, 20, 1, "crate"]
[1, 2, 1, "box"]
Point{x: 1, y: 2}
```

- Positional arguments fill the parameters from the first on; each named
  argument fills the parameter of that name (the names of the definition,
  `Point::Point(x, y)`, not of the declaration in the class). An optional
  parameter may be skipped anywhere: its default runs, and sees the
  parameters before it, given or computed.
- The arguments are evaluated as they are written, left to right, whatever
  the order of the parameters.
- Compile errors: a positional argument after a named one; a name the
  function has no parameter for (`area has no parameter hh; its parameters
  are w and h`); a name given twice, or given by place and by name; a
  required parameter left out (`area: argument w is missing`); naming the
  rest parameter, or positional arguments that reach it (it gets nothing
  in a call with named arguments); a spread argument in the same call.
- They work in the calls whose function the compiler knows: functions of
  the program and of modules written in Kukel (`f(...)`, `m::f(...)`),
  static member functions (`C::f(...)`), `Base::m(...)`, and constructors
  (`new C(...)`, `new m::C(...)`). Elsewhere they are a compile error that
  says why: member function calls (`p->m(...)`, and `m(...)` meaning
  `this->m(...)`, chosen only when the call runs), calls of variables, and
  built-in functions and functions of modules written in Go, whose
  parameters have no names in Kukel.
- Maps stay the way to pass a set of options that grows or is passed on
  (`{"width": 10}`, as `tk` does); named arguments are checked when
  compiling, and use the defaults the function has.
- A call that skips an optional parameter costs a little more (about
  120 ns) than one that gives its arguments by place; other calls cost the
  same as before (docs/vm.md, section 4.3).

**Function literals** (closures):

```
counter() {
    local n = 0;
    return fn() { return ++n; };   // captures n by reference
}

main() {
    local next = counter();
    next();
    next();
    println(next());                // 3

    local fs = [];

    for (local i = 0; i < 3; i++) {
        push(fs, fn() { return i; });
    }
    println(fs[0](), fs[1](), fs[2]());   // 0 1 2: a new i for each iteration
}
```

- A literal captures the variables of the functions around it by
  reference: changes are seen both ways, and the variables live as long as
  a closure needs them.
- Loop variables are new in every iteration (`for (local ...)`, for-each,
  and `local`s in a loop body), so closures made in a loop each see their
  own. In `for (local i ...)` the next iteration's `i` starts with the value
  at the end of the previous one, before the update.
- In a member function, a literal also sees `this` and the members.
- A function literal whose body has a `yield` is a generator function too
  (below).
- In stack traces a literal is called `<function>/fn@<line>`. The global
  initializers of a file run in a function called `<init>`: an exception
  there shows `at <init> (file.kkl:line)`. The class `Error` is written in
  Kukel, in a part of every program called the prelude, so a trace can
  show its frames as `<prelude>`: `new Error(5)` gives
  `at Error::Error (<prelude>:9)`, above the caller's frame.

### Generators

A function whose body has a `yield` is a **generator function**: calling
it does not run the body but gives a **generator**, which runs it a step
at a time. Each step runs to the next `yield x;`, which gives `x` and
stops there, locals and all, until the next step asks for a value.
`for`-each walks a generator, and a class becomes iterable with a member
function `iter()` that gives one:

```
countdown(n) {
    for (local i = n; i > 0; i--) {
        yield i;
    }
}

class Tree { left, value, right; Tree(l, v, r); iter(); }
Tree::Tree(l, v, r) {
    left = l;
    value = v;
    right = r;
}
Tree::iter() {                             // in order: left, value, right
    if (left != nil) {
        yield from left;
    }
    yield value;

    if (right != nil) {
        yield from right;
    }
}

leaf(v) {
    return new Tree(nil, v, nil);
}

main() {
    for (local x in countdown(3)) {
        print(x, "");
    }
    println();                             // 3 2 1

    for (local i, x in new Tree(leaf(1), 2, leaf(3))) {
        print(i, x, "");
    }
    println();                             // 0 1 1 2 2 3
    local g = countdown(2);
    println(
        g->next(),
        g->next(),
        g->next(),
        g->done(),
    );   // 2 1 nil true
}
```

- `yield x;` gives `x`, `yield;` gives `nil`. `return;` (or the end of the
  body) ends the generator; `return x;` in a generator function is a
  compile error, as is a `yield` in a constructor or in `main`. A
  generator function given where a function is called for its effect
  (`events::after(1, g)`, a `tk` callback) makes a generator and drops it:
  its body does not run. A `yield` belongs to
  the function it is written in: a function literal with a `yield` in it
  is a generator function itself, and does not make the function around
  it one.
- `yield from x;` yields every value of `x`, in order: a generator, or
  anything `for` walks (a vector, map, string, or an object with
  `iter()`). It is a `for` loop that yields each value, with two
  differences: what `send` passes goes on to `x`'s step (when `x` is a
  generator), and closing the generator closes `x` (as leaving any `for`
  loop over `x` does). `from` is a word only there, not a keyword: a
  variable may be called `from` (`yield from;` yields it, as do
  `yield from - 1;` and `yield from++;`; write `yield (from)(x);` and
  `yield (from)[0];` to call or index it). `yield from` gives no value.
- **Sending**: a `yield` can also give a value back, written after `=`
  (`local x = yield v;`, `x = yield v;`, `x += yield;`) or in parentheses
  anywhere else (`push(got, (yield n));`). It yields `v` as the statement
  does; the value is what the step that goes on from there was sent:
  `g->send(x)` runs the next step and gives the `yield` waiting there `x`,
  `next()` and `for` give it `nil`. The first step has no `yield` waiting:
  a `send` before it is a `ValueError` (call `next()` first). A generator
  written in Go takes no values: `send` is `next` for it. (An example
  follows the list. `yield from` and the `yield` that gives a value:
  syntax version 10, Kukel v0.37.)
- The arguments are checked, and the defaults computed, when the
  generator function is called; the body starts at the first step.
- A generator is an object of the built-in class `Generator`
  (`typeof` gives `"object"`; `classof(g) == Generator`;
  `instanceof(g, Generator)`; it prints as `Generator(countdown)`). There
  is no `new Generator()` (a `TypeError`); a class cannot derive from it,
  and its member functions cannot be defined (compile errors).
  Its member functions:

  | Member function | Description |
  |---|---|
  | `g->next([otherwise])` | Runs the next step and gives the value it yields; when the generator has ended (now or before), gives `otherwise` (`nil` without it) |
  | `g->send(x)` | Runs the next step as `next()` does, and the `yield` that step goes on from gives `x` (see Sending); `nil` when the generator has ended. Before the first step: a `ValueError` |
  | `g->done()` | Whether the generator has ended: true once a step found the end (or it threw, or was closed). Since `nil` can be a value, this tells a `nil` from the end |
  | `g->close()` | Ends the generator now (see below); gives `nil` |
  | `g->iter()` | Gives `g` itself: a generator is iterable |

- An exception in the body goes to whoever asked for the value (`next`,
  or the `for` loop), and the generator has ended. A `try` in the body
  works across its yields.
- A generator that asks itself for a value (its body calls its own
  `next()`) is a `ValueError`.
- **Closing**: a `for` loop over a generator that is left before the
  generator's end (`break`, `return`, an exception, a `break` or
  `continue` to an outer loop) closes it, and so does `g->close()`, or a
  `with` that holds it. Closing ends the body at its `yield` as a `return`
  there would: its `finally` blocks run and its `with` statements close
  what they hold; its `catch` blocks do not see it. So a generator that
  opens a file closes it, also when the loop stops early (the second example
  below). A `yield` that closing reaches (in a `finally` block that closing
  runs) is a `ValueError`; a `yield` in a `finally` block is fine otherwise. If closing throws when a loop is left by an exception,
  the loop's exception goes on, as with `with`. A generator that is never
  finished and never closed (a `next()` or two, then forgotten) does not
  run its `finally` blocks: close it, or let `for` or `with` do it.
- A generator cannot be sent to a worker (`TypeError`, as for other
  objects).
- `kukel profile` counts each step of a generator as a call of its
  function, besides the call that makes the generator (a generator
  written in Go, such as `fs::File::iter`, counts only that call); the debugger shows a running generator as a call above the
  loop that asked for its value.

Sending: a running total that `send` adds to.

```
running() {
    local total = 0;

    for (;;) {
        local x = yield total;

        if (x != nil) {
            total += x;
        }
    }
}

main() {
    local t = running();
    t->next();
    t->send(5);
    println(t->send(10), t->next());   // 15 15
}
```

And a generator that opens a file closes it when the loop stops early:

```
use fs;

matching(path, word) {
    with (local f = fs::open(path)) {
        for (local line in f) {
            if (find(line, word) >= 0) {
                yield line;
            }
        }
    }
}

main() {
    writefile("errors.log", "start\nERROR disk full\nERROR again\n");

    for (local line in matching("errors.log", "ERROR")) {
        println(line);          // ERROR disk full
        break;                  // the first one only: the file is closed here
    }
}
```

---

## 8. Classes and objects

```
class Shape {
    name;                   // a data member (nil in a new object)
    static count;           // a static data member, shared by the class
    Shape(name);            // the constructor (a member function named like the class)
    area();                 // declared only: derived classes define it
    describe();
    static total();         // a static member function (no this)
}

Shape::Shape(name) {
    this->name = name;
    count = count == nil ? 1 : count + 1;
}
Shape::describe() { // area() is this->area()
    return name + " " + str(area());
}
Shape::total() {
    return count;
}

class Rect : Shape {
    w, h;
    Rect(w, h);
    area();
}

Rect::Rect(w, h) {
    Shape::Shape("rect");
    this->w = w;
    this->h = h;
}
Rect::area() {
    return w * h;
}

class Square : Rect {}     // no constructor: uses Rect's

main() {
    local s = new Square(3, 3);
    println(s->describe(), Shape::total(), s);   // rect 9 1 Square{name: "rect", w: 3, h: 3}
}
```

- A class declares its members; member functions are defined outside as
  `Class::name(params) { ... }` with the same number of parameters (default
  values go in the definition, never in the declaration). Each name is
  declared once in a class (no overloading), and each member function is
  defined once. The base class
  must be defined before the classes derived from it. It may also be a
  class written in Go ([section 11](#11-modules-written-in-go)).
- `new C(args)` makes an object with all data members `nil` and runs the
  constructor: `C::C`, or, when `C` declares none, the nearest base class's.
  A constructor cannot be static.
  Without any constructor `new C()` takes no arguments. `new` also works
  with a class in a variable: `local k = Rect; new k(1, 2)`.
- Base constructors are not called automatically: call `Base::Base(...)`.
- Inside a member function, a name is looked up as a local, parameter,
  captured variable, then a member of the class (also inherited
  ones), then a top-level name. `x` means `this->x`, `f()` means
  `this->f()`. A static member function has no `this`.
- `p->m(...)` calls the member function of `p`'s class (all member
  functions are virtual). `Base::m(...)` calls `Base`'s version on the
  current `this` (not virtual; spread arguments are not allowed there).
  `C::f(...)` calls a static member function; `C::x` is a static data
  member. `C::m(...)` of a member function that is not static is allowed
  only in member functions of `C` and of classes derived from it, and not
  in a static one.
- A derived class may redeclare a member function of its base (overriding
  it) if both are static or both are not; the parameters may differ.
  Redeclaring a data member is an error, as is a data member named like a
  member function of a base class, or the reverse. A definition
  `C::m(...)` needs a member function `m` declared in `C` itself (not a
  data member, not one only declared in a base class).
- Inside a member function, the class's own name means the class
  (`return A;`, `new A()`); constructors are not found by an unqualified
  name (call `Base::Base(...)`): `A(...)`, anywhere, would call the class,
  so it is a compile error ("A(...) calls the class; make an object with
  new A(...)"; also `m::C(...)` for a module's class). In a member
  function of `A` or of a class derived from it, the message also names
  the constructor `new A(...)` would run, `A`'s own or the nearest base
  class's ("call its constructor as A::A(...)"). A class in a variable is
  called only when it runs, a `TypeError` ("cannot call class A").
  `p->C(...)` calls the constructor `C` again on an existing object `p`,
  as any member function: the constructor's body runs again on `p`, so the
  members it assigns change and the others keep their values.
- `p->x` reads or assigns a data member (all members are public). Static
  data members are reached as `C::x`, or in a member function of the class
  by their name alone (`count++`), never as `p->x` (a `MemberError` that
  says so: "c is a static data member: use A::c"); a static member function can
  also be called as `p->f(...)` (the static of `p`'s class), and `p->f`
  without a call gives that function itself, not a bound method.
  `p->m` without a call is a *bound method*: a function value that calls
  `m` on `p` later (`sort(v, p->less)`). `(p->f)(x)` calls a function held
  in a data member.
- A member function may be declared without a definition. Calling it is a
  compile error where the compiler knows the callee (`new C(...)`,
  `C::f(...)`, `Base::m(...)`), else a `MemberError` ("declared but not
  defined") when the call runs (`p->m(...)`).

---

## 9. Exceptions

```
class ParseError : Error { line; ParseError(msg, line); }
ParseError::ParseError(msg, line) {
    Error::Error(msg);
    this->line = line;
}

main() {
    try {
        throw new ParseError("unexpected '}'", 12);
    } catch (e) {
        if (instanceof(e, ParseError)) {
            println(e->kind, e->message, e->line);
        } else {
            throw e;                       // rethrow: keeps the original trace
        }
    } finally {
        println("cleanup");
    }
}
```

- Only `Error` objects can be thrown: objects of the built-in class `Error`
  or of a class derived from it, with the data members `message`, `kind`
  and `trace` (`throw new Error("bad input", "ValueError")`). Throwing
  another value is a compile error for a literal (`throw "x"`), else a
  `TypeError`. `catch (e)` catches everything, so `e->kind` and
  `e->message` always work.
- Runtime errors throw `Error` objects too; programs derive their own
  classes from it (`new Error([message [, kind]])`). The message and the
  kind are strings or `nil`: when `new` has made an `Error`, or an object
  of a class derived from it, another value in `message` or `kind` is a
  `TypeError` ("Error: the message must be a string or nil, not int"; the
  class's own name for a derived class). This is checked when `new` makes
  the object only: `e->message = 5` later is not checked.
- The first time an `Error` is thrown, `trace` gets the stack trace (a
  vector of strings such as `"f (prog.kkl:3)"`, innermost call first) and,
  if `kind` is nil or `""`, `kind` becomes the name of its class.
- An exception thrown in a `finally` block replaces the one in progress.
- An uncaught exception ends the program with exit code 1, printing
  `kind: message` (just `kind` when the message is nil or empty) and the
  stack trace; a trace of more than 21 calls shows the first and last 10
  (`e->trace` keeps all of them).
- `exit(code)` ends the program at once; it cannot be caught and `finally`
  blocks do not run.

Kinds of runtime errors:

| Kind | When |
|---|---|
| `TypeError` | an operation on values of the wrong type (`1 + "a"`, calling an int, ...) |
| `ZeroDivisionError` | integer `/` or `%` by zero |
| `RangeError` | an index out of range, a shift count outside 0..63, a number that does not fit, an argument outside the range a built-in takes (`char(300)`, `randint(5, 1)`, `pop([])`) |
| `ArgumentError` | a wrong number of arguments; an argument a built-in cannot work with (`replace` of `""`, `min` of no values) |
| `MemberError` | an unknown data member or member function, a call of a member function declared but not defined (when the compiler could not see it) |
| `ValueError` | a value a function cannot work with (a string that is not a number for `int` or `float`, invalid JSON, a date that does not exist, ...), or a call that is not possible in the current state (`events::run` from a handler, `send` to a stopped worker, ...) |
| `IOError` | a file or input/output error |
| `StackOverflowError` | more than 10000 nested calls |
| `CompileError` | `worker::startfile` of a program with a compile error |
| `WorkerError` | `w->wait()` of a worker that failed (the message holds the worker's error) |
| `DBError` | an error the database reports: SQL that is not valid, a broken constraint (UNIQUE, CHECK, FOREIGN KEY), a database that cannot be opened |
| `NetError` | a network problem in `net`, `zmq` or `p9`: an address that cannot be bound, listened on or reached, a server that does not answer, a connection that is lost, a message that cannot be sent or received |
| `HostError` | a function of a Go program that embeds Kukel failed ([embedding.md](embedding.md)) |
| `CancelledError` | a task was cancelled (`t->cancel()`, module `task`): it can be caught, and `finally` blocks run; or the Go program that runs Kukel stopped it (a time limit): then it cannot be caught |
| `DeadlockError` | a task (or `main`) waits for something that nothing can give it any more (module `task`); it can be caught |
| `StepLimitError` | the step limit set by a Go program that runs Kukel was reached; cannot be caught |
| `InternalError` | a damaged `.kkc` file that the loader's checks did not catch (should not happen) |

---

## 10. Built-in functions

`isnil` and `substr` were removed in v0.4 (the compiler says so, as for
the removed keyword `elseif`): write `x == nil` and `slice(s, start, end)`.

Argument positions in error messages count from 1. Unless noted, a wrong
type is a `TypeError`, a wrong count an `ArgumentError`, a number or index
outside what the function takes a `RangeError`, and another value it cannot
work with an `ArgumentError`.

### Output and input

| Function | Description |
|---|---|
| `print(x, ...)` | Writes the values separated by single spaces (strings as they are); no values write nothing. Output that cannot be written is an `IOError` (also for the others below). Output is buffered, so a failure may show only later; what fails to be written when the program ends is reported by `kukel` (`kukel: write ...`, exit code 1) |
| `println(x, ...)` | Like `print`, then a newline |
| `eprint(x, ...)` | Like `print`, to standard error |
| `eprintln(x, ...)` | Like `println`, to standard error |
| `readline()` | The next line of standard input without its line ending, or `nil` at the end |

`kukel` buffers standard output; `eprint`, `eprintln` and `readline` write
out what is buffered first, so a prompt appears before the input is read
and the order of output and errors stays as written. So do the
functions of modules that wait (`time::sleep`, `events::run`, `receive`,
`wait` and `poll` of `worker` and `zmq`, `send` and `connect` of `zmq`,
the calls of a `p9` client, `db::open` and the calls that run SQL): what a
program printed before a wait is seen during it.

| Function | Description |
|---|---|
| `readfile(path)` | The whole file as a string (`IOError` on failure) |
| `writefile(path, s)` | Writes `s` to the file, replacing it (`IOError` on failure) |
| `appendfile(path, s)` | Appends `s` to the file, creating it if needed (`IOError` on failure) |

### Types and conversion

| Function | Description |
|---|---|
| `typeof(x)` | `"nil"`, `"bool"`, `"int"`, `"float"`, `"decimal"`, `"string"`, `"vector"`, `"map"`, `"function"`, `"class"` or `"object"` |
| `str(x)` | `x` as text, as `print` writes it |
| `int(x)` | An int: floats and decimals are truncated toward zero; strings in decimal, `0x` or `0b` form with an optional sign (`"42"`, `"-0x10"`, `"0b11"`), surrounding spaces allowed and every `_` ignored (`"1_000"`); `true` is 1, `false` 0. A string that is not a number is a `ValueError`, one too large a `RangeError`; hexadecimal and binary use all 64 bits, as literals do (`int("0xffffffffffffffff")` is -1) |
| `decimal(x [, scale])` | A decimal from an int (scale 0), a decimal, a float (the decimal of its shortest text: `decimal(0.1)` is `0.1`; `inf` and `nan` are a `ValueError`) or a string (`"12.50"`, `"-1e3"`, `".5"`; surrounding spaces allowed and every `_` ignored, as for `int`; not `inf`, `nan` or hex). With `scale` (0 to 1000), rounded to that many digits as `round(x, scale)` does: `decimal(2, 2)` is `2.00`. A string that is not a number is a `ValueError`, one with more than 1000 digits or a scale above 1000 a `RangeError` |
| `float(x)` | A float from an int, float, decimal (the nearest float; one beyond the float range is a `RangeError`) or string (`"2.5"`, `"1e3"`, `"inf"`, also Go's other forms such as `"0x1p3"`; surrounding spaces are allowed and every `_` is ignored, as for `int`: `" 1_000.5 "`, also `"_1_"`). A string beyond the float range is a `RangeError`; one too small gives 0.0 |
| `classof(obj)` | The class of an object |
| `instanceof(x, C)` | Whether `x` is an object of class `C` or of a class derived from it |

```
main() {
    println(
        int("42") + 1,
        int(" -0x10 "),
        int("1_000"),
        int(3.9),
        int(-3.9),
    );
    println(float("2.5") * 2, float(" 1e3 "), str(1.0 / 4) + "!");

    try {
        int("12abc");
    } catch (e) {
        println(e->kind, e->message);
    }
}
```

```
$ kukel run conv.kkl
43 -16 1000 3 -3
5.0 1000.0 0.25!
ValueError int: "12abc" is not an integer
```

### Strings

| Function | Description |
|---|---|
| `len(x)` | Length of a string (in bytes; `utf8::len` counts characters), vector or map |
| `find(s, sub [, from])` | Index of the first `sub` at or after `from`, or -1 |
| `split(s, sep)` | Vector of the parts between the `sep`s; with `""`, the single bytes |
| `join(v [, sep])` | The elements joined with `sep` (default `""`); non-strings as `str` gives them |
| `upper(s)`, `lower(s)` | ASCII letters in upper or lower case (all letters: `utf8::upper`, `utf8::lower`) |
| `trim(s)` | `s` without white space at both ends |
| `replace(s, old, new)` | Every `old` replaced by `new` (`ArgumentError` if `old` is `""`) |
| `char(code)` | A one-byte string (code 0..255; a character of any code: `utf8::char`) |
| `ord(s [, i])` | The byte at `i` (default 0) as an int |

### Vectors and maps

| Function | Description |
|---|---|
| `push(v, x, ...)` | Appends the values (at least one); returns the new length |
| `pop(v)` | Removes and returns the last element |
| `insert(v, i, x)` | Inserts `x` at index `i` (0..`len(v)`); returns `nil` |
| `remove(v, i)` | Removes and returns the element at `i` |
| `slice(x, start [, end])` | A new vector (or string) of the elements (bytes; by character: `utf8::slice`) from `start` up to, not including, `end` (to the end without it): `slice("hello", 1, 3)` is `"el"` |
| `sort(v [, less])` | Sorts `v` in place (stable); `less(a, b)` says whether `a` goes before `b` (default `<`, so values that `<` cannot compare are a `TypeError`). An exception in `less` comes out of `sort`; after any error `v` is unchanged |
| `keys(m)`, `values(m)` | Vectors of a map's keys or values, in insertion order |
| `haskey(m, k)` | Whether `k` is a key of `m` |
| `delete(m, k)` | Removes a key; returns whether it was there |

```
main() {
    local v = [5, 2, 8, 1];
    sort(v);
    println(v, slice(v, 1, 3), slice("hello", 1));
    local people = [{"name": "Ann", "age": 41}, {"name": "Bo", "age": 25}];
    sort(people, fn(a, b) { return a["age"] < b["age"]; });
    println(people[0]["name"], len(people));
}
```

```
$ kukel run vectors.kkl
[1, 2, 5, 8] [2, 5] ello
Bo 2
```

### Math

| Function | Description |
|---|---|
| `abs(x)` | Absolute value (of a decimal: a decimal of the same scale) |
| `min(a, b, ...)`, `max(a, b, ...)` | Smallest or largest of numbers or of strings (mixing them is a `TypeError`; of equal values, the first); also `min(vector)` (`ArgumentError` for no values); `min(x)` of one number or string is `x` |
| `pow(x, y)` | `x` to the power `y`: an int for ints with `y >= 0` (wrapping around), else a float. A decimal `x` takes an int `y >= 0` and gives the exact decimal (`pow(1.10d, 2)` is `1.2100`) |
| `sqrt(x)`, `exp(x)`, `log(x)` | Square root, e<sup>x</sup>, natural logarithm (floats; a decimal is a `TypeError` here and in the trigonometry below: convert it with `float(x)`) |
| `sin(x)`, `cos(x)`, `tan(x)`, `atan2(y, x)` | Trigonometry (radians) |
| `floor(x)`, `ceil(x)`, `round(x)` | Rounded to an int (`round`: halves away from zero); `RangeError` if it does not fit |
| `round(x, n)` | `x` rounded to `n` digits after the point (0 to 1000), halves away from zero: a decimal of scale `n` for a decimal or an int (`round(7.8750d, 2)` is `7.88`, `round(3, 2)` is `3.00`), a float for a float, from its exact value (`round(2.675, 2)` is `2.67`: the float 2.675 is a little less than 2.675) |
| `random()` | A float from 0 up to (not including) 1; every run starts from a different seed |
| `randint(a, b)` | An int from `a` to `b`, both included (`RangeError` if `a > b`) |
| `seed(n)` | Restarts the random numbers from seed `n` (the same seed gives the same numbers) |

### System

| Function | Description |
|---|---|
| `time()` | Seconds since 1970-01-01 UTC, as a float |
| `clock()` | Seconds since the program started (for an embedded interpreter: since it was made), as a float |
| `program()` | The program's file as `kukel` was given it, as C's `argv[0]`: `"a.kkl"` for `kukel run a.kkl` (the first file when there are several) and `kukel a.kkl`, `"prog.kkc"` for `kukel exec prog.kkc`, the script's path for a script started by its `#!/usr/bin/env kukel` line (`"./tool"`, or the path the shell found it at). For usage messages and files next to the program (`fs::join(fs::dir(program()), "data.txt")`). A worker of `worker::start` gives its parent's, one of `worker::startfile(path)` that `path`; the REPL `""`, and an embedding Go program what it sets ([embedding.md](embedding.md)) |
| `getenv(name)` | The environment variable, or `nil` |
| `exit([code])` | Ends the program at once with `code` (default 0; the system keeps its low 8 bits, as for `main`'s result) |

---

## 11. Modules written in Go

These modules are part of `kukel` (`kukel version` lists them). A program
uses them like modules written in Kukel (see [Modules](#modules)): `use
json;`, then `json::encode(v)`. No file is involved, and a file `json.kkl`
does not replace them.

Their classes are *native classes*: written in Go, their objects hold Go
data and have member functions but no data members. `typeof` gives
`"object"`, `classof` and `instanceof` work as for other classes, and `==`
compares whether two values are the same object. A native class without
a constructor has no `new`: its objects come from the module's functions.

A class written in Kukel may derive from a native class that has a
constructor:

```
use strings;

class Lines : strings::Builder {
    count;
    Lines(first);
    line(s);
}

Lines::Lines(first) {
    strings::Builder::Builder(first);       // sets up the Go part
    count = 0;
}

Lines::line(s) {
    count++;
    return add(s, "\n");                    // a member function written in Go
}

main() {
    local l = new Lines("# log\n");
    l->line("one")->line("two");
    print(l->str());                        // # log, one, two (one per line)
    println(l->count, instanceof(l, strings::Builder));   // 2 true
}
```

- The object holds the Go part of the native class next to its own data
  members. The derived constructor sets the Go part up by calling the
  native constructor, `strings::Builder::Builder(...)`, as for any base
  class; a class without its own constructor uses the native one. Calling
  a member function written in Go before that is a `ValueError` ("the
  strings::Builder part of this Lines object is not set up").
- The member functions of the native class are inherited, and the derived
  class may override them; `strings::Builder::add(...)` calls the native
  one (without spread arguments). The Go code itself calls its own member
  functions, not the overrides.
- Where a module's function takes an object of the native class (`time`
  values for `sub`, sockets for `zmq::poll`, ...), it also takes objects of
  classes derived from it.
- A member of the derived class may not have the name of a member function
  of the native class, except a member function with the same static-ness
  (an override). A derived object prints as Kukel objects do
  (`Lines{count: 2}`), not as the native class prints its objects.
- The number of arguments of a native constructor or member function is
  checked when it runs (an `ArgumentError`), also for `new D(...)` with
  the native constructor and for `strings::Builder::str(...)`.
- Calling the native constructor again (`strings::Builder::Builder("x")`
  from a member function) sets up a new Go part, dropping the old one.
- Member functions and static member functions written in Go give objects
  of the native class, not of the derived one: for `class T : time::Time`,
  `t->add(60)` and `T::parse(...)` give `time::Time` objects.

### db

SQL databases: SQLite, a whole database in one file (or in memory) with
nothing to install, and PostgreSQL and MySQL (or MariaDB) servers. `kukel`
carries all three drivers. A program works the same on each: the same
member functions, `?` for parameters everywhere, and the same values back.

```
use db;

main() {
    local conn = db::open("sqlite::memory:");      // or "sqlite:shop.db"
    conn->exec("CREATE TABLE items (name TEXT, price REAL)");
    conn->exec("INSERT INTO items VALUES (?, ?)", "pen", 1.5);

    for (local row in conn->query("SELECT * FROM items WHERE price < ?", 10)) {
        println(row["name"], row["price"]);         // pen 1.5
    }
    conn->close();
}
```

Values always go into SQL as parameters: each `?` takes the next argument
(too few arguments are a `DBError`; so are extra ones, except in SQLite,
which ignores them). PostgreSQL
numbers its parameters (`$1`, `$2`); the module turns each `?` into the
next one, except a `?` inside a quoted string (also `E'...'`) or name, a
comment or `$$` text. `$1` written directly works too; a `?` in the
same statement then counts on from the highest `$n` written
(`"WHERE a = $1 OR b = ?"` takes two arguments). PostgreSQL's JSON operators that
are written with `?` must use their function form there
(`jsonb_exists(doc, 'key')`).
They are never glued into the SQL text, so text from a user cannot change
the statement (SQL injection).

| Kukel | SQL | back in Kukel |
|---|---|---|
| `nil` | NULL | `nil` |
| int, float | INTEGER, REAL | int, float (an int in a REAL column comes back as a float) |
| decimal | its text, which `NUMERIC` and `DECIMAL` columns read | a decimal for a column declared `NUMERIC` or `DECIMAL`, of its declared scale (`DECIMAL(12,2)`: `12.50d`), when the connection asks: `db::open(url, {"decimals": true})`; else an int or float, as below |
| string | TEXT | string (bytes; also for BLOB columns) |
| bool | BOOLEAN (SQLite and MySQL store 1 or 0) | `true`/`false` for a column declared `BOOLEAN` or `BOOL`; from MySQL, whose BOOLEAN is a TINYINT, 1 or 0 (objects get booleans, see below) |
| `time::Time` | a timestamp | `time::Time` for a column declared `DATETIME`, `DATE` or `TIMESTAMP` (PostgreSQL: `TIMESTAMP`, `TIMESTAMPTZ`, `DATE`; a value there that is not a date comes back as a string, in SQLite); store times in such columns, as a TEXT column keeps a text form only |

Numbers that a server sends as text (MySQL, PostgreSQL's `NUMERIC`) come
back as ints or floats by the column's type. For floats that mean the same
everywhere, declare columns `DOUBLE PRECISION` (PostgreSQL's `REAL` has only
about 7 digits).

**Decimals**: with `{"decimals": true}` a connection reads `NUMERIC` and
`DECIMAL` columns as decimals: PostgreSQL and MySQL keep every digit, also
in computed columns (`sum(price)`). SQLite has no decimal type: it keeps
up to 15 significant digits of a number in such a column (enough for
`DECIMAL(15,2)`, amounts below 10^13; more are rounded as a float), and a
computed column has no declared type there, so it comes back as an int or
float: round it with `decimal(x, 2)`. To keep longer numbers in SQLite,
store them in a `TEXT` column and read them with `decimal(x)`.

Other values (vectors, maps, objects) are a `TypeError`. A row is a map
from column names to values, in the order of the columns; columns with the
same name (from a join) keep the last value, so name them with `AS`.

| Function or member function | Description |
|---|---|
| `db::open(url [, options])` | A `db::Conn`: `"sqlite:path"` opens the file `path` (relative to the current directory; any characters, also `?`, `#` and `%`), creating it if needed; `"sqlite::memory:"` is a database in memory, gone when closed. `"postgres://user:password@host:5432/database?sslmode=disable"` (also `postgresql://`; the options are PostgreSQL's) and `"mysql://user:password@host:3306/database"` (the port defaults to 3306; options such as `?tls=true` are the MySQL driver's) connect to a server; such a URL needs a host. A database that cannot be opened or reached is a `DBError` whose message has the URL (without the password) and the reason (`db::open: postgres://u:***@db.example/shop: connection refused`, `host x not found`); another URL a `ValueError`, also one with options the driver does not take (`sslmode=bogus`) and one with a `@` in the user name or password (write it as `%40`), as is a kind of database this `kukel` was built without ("this kukel was built without PostgreSQL (build tag nopostgres)"; `kukel version` lists the ones it has). A `kukel` built without any of the three has no module `db`: `use db;` says which build tags left it out. In SQLite, foreign keys are enforced and a database another program is writing is waited for up to 5 seconds. `options` is a map: `{"decimals": true}` reads `NUMERIC` and `DECIMAL` columns as decimals (see Decimals above); another option is a `ValueError` |
| `conn->exec(sql, args...)` | Runs a statement that gives no rows (`CREATE`, `INSERT`, `UPDATE`, `DELETE`, ...) and gives the number of rows it touched (for an `UPDATE`, the rows its `WHERE` found, also in MySQL; 0 for a statement that changes no rows, such as `CREATE`) |
| `conn->lastid()` | The id the database chose for the row the last `INSERT` (or `REPLACE`) added (SQLite's `last_insert_rowid`, MySQL's `LAST_INSERT_ID`), or `nil`: after an `exec` of another statement (one that does not start with `INSERT` or `REPLACE`: so also an `INSERT` after a `WITH`) or of one that added no row (`INSERT OR IGNORE` of a row already there, `ON CONFLICT DO NOTHING`, `INSERT ... SELECT` that selects nothing), after the object calls `migrate`, `delete(p)` and `query->delete()` (they run statements of their own), and in MySQL for a row whose id the statement gave (`query`, `first` and `cursor`, `get`, `find` and `count`, and an `exec` that fails, leave it as it was). PostgreSQL has none for `exec` (write `INSERT ... RETURNING id` and use `first`); after `save` it is the id of the saved row, new or not, on every database |
| `conn->query(sql, args...)` | All rows of a query, as a vector of maps |
| `conn->first(sql, args...)` | The first row of a query, or `nil` |
| `conn->cursor(sql, args...)` | A `db::Cursor` for results too large to hold at once: `cursor->next()` gives the next row, or `nil` at the end (which closes it); `cursor->close()` stops early, and `cursor->closed()` tells whether it is closed. While a cursor is open, the other calls that run SQL (`exec`, `query`, `first`, `cursor`, `begin`, `commit`, `rollback`, and those of objects: `migrate`, `save`, `delete`, `get`, `find`, `load`, and the member functions of `db::Query`, also those that only refine it) are a `ValueError`; `lastid`, `intransaction` and `close` still work |
| `conn->begin()` | Starts a transaction: the statements until `commit()` or `rollback()` count together, or not at all. Transactions do not nest (`ValueError`) |
| `conn->commit()`, `conn->rollback()` | Ends the transaction, keeping or undoing its changes (`ValueError` without one) |
| `conn->intransaction()` | Whether a transaction is open |
| `conn->close()` | Closes the connection; an open transaction is rolled back. Closing again has no effect; any other call afterwards is a `ValueError`, except `closed()` |
| `conn->closed()` | Whether the connection is closed (also while a cursor is open) |

Errors the database reports are a `DBError` with its message, after the
member function's name and with SQLite's error code
(`"db::Conn::exec: constraint failed: UNIQUE constraint failed:
items.name (2067)"`). A connection prints as `db::Conn(sqlite:shop.db)`, or
`db::Conn(sqlite:shop.db, closed)` once closed (the password of a server's
URL shows as `***`, also in messages); a cursor as
`db::Cursor(open)` or `db::Cursor(done)`. A Go program that embeds Kukel can keep a program away
from databases (and the files they are stored in) by leaving `db` out of
`StandardModules`.

**Objects in tables.** A connection can also store objects of Kukel classes,
one row each, by convention: the data members are the columns of the
class's table, `id` is the primary key, and the table is the class's name
in lower case (`Item` is `item`; for `shop::Item` too). Two optional static
member functions change that: `table()` gives another table name, and
`columns()` gives columns their SQL types and constraints.

```
use db;

class Item {
    id, name, price, instock;
    static columns();
}
Item::columns() {
    return {"name": "TEXT NOT NULL", "price": "REAL", "instock": "BOOLEAN"};
}

main() {
    local conn = db::open("sqlite::memory:");
    conn->migrate(Item);                         // CREATE TABLE item (...)

    local pen = new Item();
    pen->name = "pen";
    pen->price = 1.5;
    pen->instock = true;
    conn->save(pen);                             // INSERT; sets pen->id
    pen->price = 1.75;
    conn->save(pen);                             // UPDATE
    local ink = new Item();
    ink->name = "ink";
    ink->price = 3.0;
    ink->instock = false;
    conn->save(ink);

    for (local i in conn->find(Item)->where("price < ?", 5)->orderby("name")->all()) {
        println(
            i->id,
            i->name,
            i->price,
            i->instock,
        );   // 2 ink 3.0 false, then 1 pen 1.75 true
    }
    println(conn->get(Item, 1)->name, conn->find(Item)->count());   // pen 2
    conn->delete(pen);
}
```

| Member function | Description |
|---|---|
| `conn->migrate(C)` | Creates the table of class `C` if there is none: `id` (unless `columns()` says otherwise, a key the database fills in: `INTEGER PRIMARY KEY` in SQLite, `BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY` in PostgreSQL, `BIGINT AUTO_INCREMENT PRIMARY KEY` in MySQL), then the other data members, in order, with the types `columns()` gives (none for the others). For an existing table it adds a column for each data member the table lacks. It never drops or changes a column |
| `conn->save(p)` | Stores object `p` and gives it. With `p->id` nil it inserts a row, and `p->id` gets the id the database chose; with an id it inserts the row, or updates the row that has that id (a row with another id that the new values clash with, on a `UNIQUE` column, is a `DBError`, never changed). Each data member must be a value the database can store (`TypeError`) |
| `conn->get(C, id)` | The object of class `C` stored with that id, or `nil` |
| `conn->delete(p)` | Deletes the row of `p`; gives whether there was one |
| `conn->find(C)` | A `db::Query` for all objects of class `C` |
| `conn->load(p, name, ...)` | Fills the relation members `name`, ... of `p` (below); gives `p` |
| `q->where(sql, args...)` | A query for the rows that also meet the SQL condition (`"price < ?"`); each `?` takes the next argument |
| `q->orderby(sql)` | A query that sorts by the SQL text (`"name"`, `"price DESC, name"`) |
| `q->limit(n [, offset])` | A query for at most `n` rows, after skipping `offset` |
| `q->include(name, ...)` | A query that also fills the relation members `name`, ... of the objects it finds: one more query per relation, not one per object |
| `q->all()`, `q->first()` | The objects the query finds (a vector), or the first one (or `nil`, also after `limit(0)`, which finds none) |
| `q->count()` | How many rows it finds |
| `q->delete()` | Deletes the rows `where` selects; gives how many (`orderby` and `limit` are a `ValueError` here) |

- An object loaded from a table is made without running the constructor;
  its data members get the columns of the same names (columns the class
  does not have are left out, data members the table lacks stay `nil`).
  Values come back as for `query`: a column declared `BOOLEAN` gives
  booleans (also from MySQL when `columns()` declares it `BOOLEAN`), one declared `DATETIME` (or `DATE`, `TIMESTAMP`) gives
  `time::Time` values; `columns()` is where to declare them.
- The types in `columns()` are the database's own (`DATETIME` exists in
  SQLite and MySQL, PostgreSQL has `TIMESTAMP`); types that all three
  understand (`VARCHAR(100)`, `DOUBLE PRECISION`, `BOOLEAN`, `TIMESTAMP`)
  keep a class usable with each.
- `"UUID"` in `columns()` is the ORM's own type, for a column that holds
  UUIDs (`uuid` module): PostgreSQL's `UUID`, else `CHAR(36)`. For `id`
  it makes the key a version 7 UUID that `save` makes when `p->id` is
  `nil`; an `id` that is not a UUID is then a `ValueError`. Keys that point
  to such objects are declared `"UUID"` too:

  ```
  class Doc { id, title, parentid, parent; static columns(); static relations(); }
  Doc::columns() {
      return {"id": "UUID", "title": "VARCHAR(40)", "parentid": "UUID"};
  }
  Doc::relations() {
      return {"parent": db::one(Doc, "parentid")};
  }
  ```

- The database fills in `id` when its type (from `columns()`, else the
  default above) is the default, or has `AUTO_INCREMENT`, `IDENTITY` or
  `SERIAL` in it, or in SQLite starts with `INTEGER PRIMARY KEY`. Any other
  type makes the program choose the keys (a name, a UUID it makes):
  `columns()` returning `{"id": "TEXT PRIMARY KEY"}` (in MySQL a
  `VARCHAR(n) PRIMARY KEY`); `p->id` must then be set before the first
  `save` (`ValueError` otherwise). The type replaces the whole definition
  of `id`, so it must say `PRIMARY KEY` itself.
- `save` and the others take part in a transaction (`begin`). An insert
  that is rolled back leaves `p->id` set: saving `p` again stores it under
  that id.
- `where` and `orderby` take SQL text: put values in with `?`, never by
  joining strings. A query is never changed by its member functions (they
  give new queries), so it can be refined in several ways and reused. Its
  values are checked by `where` (one the database cannot store is a
  `TypeError` there); that there is one for each `?` only when it runs
  (`all`, `first`, `count`, `delete`). `first` reads one row whatever the `limit`; `count` counts
  what `limit` and the offset leave. A negative limit or offset is a
  `ValueError`.
- `delete(p)` of an object without an id gives `false`; after a delete
  `p->id` keeps its value, so saving `p` again stores it under that id.
- A class needs a data member `id` (`ValueError`); `table()` must give a
  name of letters, digits and `_` (`ValueError`), and `columns()` a map from
  data members to strings. A `table()`, `columns()` or `relations()` that
  is not a static member function with a definition, or that gives a value
  of the wrong kind, is a `TypeError`. A class derived from another maps to
  its own table, with the inherited data members. Classes written in Go,
  and Kukel classes derived from them (their Go part cannot be stored),
  are a `TypeError`.
- On PostgreSQL and MySQL every column needs a type: `migrate` names a
  data member that `columns()` gives none (SQLite takes any value in an
  untyped column).
- Migrations that rename or drop columns are the program's own SQL.
- A query prints as its SQL: `db::Query("item" WHERE (price < ?) ORDER BY
  name)`.

**Relations.** A key that points to another object is an ordinary data
member that holds its id (`orderid`). A static member function
`relations()` names the data members that hold related objects instead:
`db::many(C, key)` for the objects of class `C` whose data member `key` holds
this object's id, `db::one(C, key)` for the object of class `C` whose id this
object's data member `key` holds.

```
use db;

class Order { id, customerid, day, customer, lines; static relations(); }
Order::relations() {
    return {"customer": db::one(Customer, "customerid"), "lines": db::many(Line, "orderid")};
}

class Customer { id, name; }
class Line { id, orderid, product, qty; }

main() {
    local conn = db::open("sqlite::memory:");

    for (local c in [Customer, Order, Line]) {
        conn->migrate(c);
    }

    local ann = new Customer();
    ann->name = "Ann";
    conn->save(ann);
    local o = new Order();
    o->customerid = ann->id;
    o->day = "mon";
    conn->save(o);

    for (local p in ["pen", "ink"]) {
        local l = new Line();
        l->orderid = o->id;
        l->product = p;
        l->qty = 1;
        conn->save(l);
    }

    local back = conn->get(Order, o->id);
    println(back->customer, back->lines);                 // nil nil: not loaded
    conn->load(back, "customer", "lines");
    println(back->customer->name, len(back->lines));      // Ann 2

    for (local x in conn->find(Order)->include("customer", "lines")->all()) {
        println(x->day, x->customer->name, x->lines[0]->product);   // mon Ann pen
    }
}
```

- Relation members are not columns: `migrate` makes no column for them,
  and `save` stores the object only, not the related ones (save those
  one by one, with their key set). They hold what `load` or `include` put
  there: a vector of objects (`db::many`, in the order of their ids; empty
  when there are none), or an object or `nil` (`db::one`).
- Related objects are not loaded when they are read: a data member cannot
  load on first use, so `load` and `include` say when. `include` loads the
  related objects of all the results of a query with one query per
  relation (`WHERE orderid IN (...)`, in parts of 500 values).
- The key data member must exist on the right side and may not be `id`,
  and a relation member
  may not be named in `columns()` (`ValueError`); an unknown name for
  `load` or `include` is a `ValueError` too, and `db::many`/`db::one` of
  something that is not a class a `TypeError`. Keys match by value (`"1"`
  matches id 1), but give the key column the type of `id`: PostgreSQL
  does not compare text with a number. `load` and `include` fill one level:
  the lines of an order, not the products of its lines. A foreign key constraint
  is the program's choice, in `columns()`: `{"orderid": "BIGINT REFERENCES
  \"order\"(id) ON DELETE CASCADE"}`.
- `db::many` and `db::one` give a `db::Relation`, which prints as
  `db::many(Line, "orderid")`.

### encoding

Bytes as text and back: base64 (for mail attachments, data in JSON, keys
in PEM files) and hexadecimal (for checksums and bytes in logs).

```
use encoding;

main() {
    println(encoding::base64("Kukel"));                 // S3VrZWw=
    println(encoding::unbase64("S3VrZWw="));            // Kukel
    println(encoding::hex("\x01\xff"));                 // 01ff
    println(encoding::unhex("4B756B656C"));             // Kukel
}
```

| Function | Description |
|---|---|
| `encoding::base64(s [, width])` | The bytes of `s` in base64 (RFC 4648: the standard alphabet `A`-`Z`, `a`-`z`, `0`-`9`, `+`, `/`, with `=` padding). With `width` (1 or more; `nil`: none) broken into lines of that many characters, joined by `"\n"` (MIME uses 76, PEM 64) |
| `encoding::unbase64(s)` | The bytes base64 text `s` stands for. Spaces, tabs and line breaks are skipped and the `=` padding may be left out, so text from mail or a PEM file reads as it is. Anything else is a `ValueError` that names the byte (counted from 1): `invalid base64 at byte 4: the character '*'`, or `invalid base64: the text ends in the middle of a byte` |
| `encoding::hex(s)` | The bytes of `s` as hexadecimal digits, two a byte, in lower case |
| `encoding::unhex(s)` | The bytes hexadecimal text `s` stands for, in upper or lower case. Another character (`invalid hexadecimal at byte 2: the character 'g'`) or an odd number of digits is a `ValueError` |

Base64 of the URL alphabet (`-` and `_`) is not there yet.

### events

An event loop: it calls Kukel functions when timers expire, when calls are
posted, or when other modules deliver events (windows of `tk`, sockets of
`zmq`, ...).

```
use events;

main() {
    local n = 0, tick;
    tick = events::every(0.5, fn() {
        n++;
        println("tick", n);

        if (n == 3) { tick->cancel(); }
    });
    events::after(1.2, println, "after 1.2 s");
    events::run();              // tick 1, tick 2, after 1.2 s, tick 3
    println("done");
}
```

Handlers run one at a time, inside `events::run()`, so they never need to
lock anything. `run()` returns when nothing is left to do (no active timer,
nothing posted, no open source) or after `events::stop()`; it can be
called again later. Durations are seconds (ints or floats). A handler that
throws an exception it does not catch ends `run()` with that exception
(timers and posted calls stay for the next `run()`), unless
`events::onerror` has a handler for it. An error of a source goes the same
way (a `NetError` of a `zmq` socket whose connection is lost).

| Function | Description |
|---|---|
| `events::after(seconds, f, args...)` | Calls `f(args...)` once, that many seconds (0 or more) from now; gives an `events::Timer`. A delay beyond about 292 years (also `inf`) never comes: the timer keeps `run()` going until it is cancelled. `f` must be a function (`TypeError`) |
| `events::every(seconds, f, args...)` | Calls `f(args...)` every that many seconds (0.001 or more; beyond about 292 years, as for `after`), the first time after one interval; a timer that falls behind skips the missed calls. A delay out of range (or `nan`) is a `ValueError`, an `f` that is not a function a `TypeError` (also for `after`) |
| `events::post(f, args...)` | Calls `f(args...)` soon, after the calls already posted (a call posted by a handler runs in the next round, after the timers that are due); `f` must be a function |
| `events::run()` | Dispatches events as described above. Calling it from a handler is a `ValueError` |
| `events::stop()` | Makes `run()` return after the current handler (outside `run()` it has no effect) |
| `events::onerror(f)` | `f(e)` receives the exceptions handlers do not catch, and the loop goes on; an exception `f` itself does not catch ends `run()`. `events::onerror(nil)` lets them end `run()` again. An `f` that is not a function (or nil) is a `TypeError` |
| `events::pending()` | The number of active timers, posted calls and open sources: what keeps `run()` going |

Timers fire in the order of their deadlines (timers with the same deadline
in the order they were made). A late timer fires late, never early.

| Member function | Description |
|---|---|
| `t->cancel()` | The timer does not fire again (no effect on a timer that is done) |
| `t->active()` | Whether the timer will still fire |

A timer prints as `events::Timer(once)`, `events::Timer(every 0.5s)` (the interval as written),
`events::Timer(fired)` or `events::Timer(cancelled)`.

### fs

Directories and files of the local file system: open files to read and
write a piece at a time (and to lock), the program's standard streams,
temporary files and directories, directories, entries, permissions and
paths. Paths are strings, as for `readfile`; relative ones
start at the current directory, and absolute ones at the root
(`/home/ann/todo.txt`, or `C:\...` on Windows).

```
use fs;

main() {
    for (local e in fs::readdir(".")) {
        println(e["name"], e["dir"] ? "(directory)" : e["size"]);
    }
    local n = 0;
    fs::walk(".", fn(path, e) {
        if (fs::ext(path) == ".kkl") { n++; }
        return e["name"] != ".git";              // false: not into this directory
    });
    println(n, "Kukel files");
}
```

An **entry** is a map: `name` (the last part of the path), `size` (bytes),
`dir` and `link` (a symbolic link), `mode` (as `ls` shows it:
`"-rw-r--r--"`) and `time` (when it was last changed, a `time::Time`).

| Function | Description |
|---|---|
| `fs::readdir(path)` | The entries of a directory, by name. A symbolic link is an entry of its own (`link` true, and `dir` false), not what it points to |
| `fs::stat(path)` | The entry of a file or directory; for a symbolic link, of what it points to, with `link` true |
| `fs::exists(path)` | Whether there is a file or directory there (a link to nothing, or a loop of links, does not count). It is `false` when the path, or a directory on the way, is missing or a file (`"notes.txt/x"`); another failure, such as a directory that cannot be searched, is an `IOError` |
| `fs::glob(pattern)` | The paths that match `pattern`, sorted: `*` is any run of characters but the separator, `?` one such character, `[a-z]` one of a class (`[^a-z]` not), `\` takes the next character as it is (not on Windows). Each part of the path may hold them (`"logs/*/*.gz"`); `**` is not special. No match gives `[]`; a malformed pattern (`"[a"`) is a `ValueError`; directories that cannot be read are left out |
| `fs::walk(path, f)` | Calls `f(p, entry)` for `path` and everything below it, depth first and by name; `p` is `path` joined with the names. When `f` returns `false` for a directory, `walk` does not go into it. Symbolic links are reported, never followed (so a link cannot make a loop), also when `path` itself is one. A directory that cannot be read ends the walk with an `IOError`; an exception in `f` ends it too, and is passed on unchanged |
| `fs::mkdir(path)`, `fs::mkdirall(path)` | Makes a directory; `mkdirall` also the ones above it that are missing (and is fine when it exists) |
| `fs::remove(path)` | Removes a file or an empty directory |
| `fs::removeall(path)` | Removes a file, or a directory with everything in it |
| `fs::rename(from, to)` | Renames (moves) a file or directory |
| `fs::chmod(path, mode)` | Sets the permissions of a file or directory, written as `ls` shows them and as an entry's `mode` has them: nine letters (`"rw-r--r--"`) or the ten of an entry (`"-rw-r--r--"`, whose first letter is ignored), so `fs::chmod(b, fs::stat(a)["mode"])` gives `b` the permissions of `a`. `s`, `S`, `t` and `T` set setuid, setgid and sticky, as `ls` shows them. Another form is a `ValueError`. On Windows only the read-only flag changes: a file is read-only when no one has `w` |
| `fs::join(part, ...)`, `fs::base(path)`, `fs::dir(path)`, `fs::ext(path)` | Paths as text: the parts joined with the system's separator and cleaned (`fs::join("a", "..", "b")` is `"b"`); the last part; all but the last; the extension of the last (`".kkl"`, or `""`) |

**Open files.** `fs::open` gives an `fs::File`, to read a file a line or
a number of bytes at a time and to write it as the program goes, so that
large files and logs need not be read or written whole (as `readfile` and
`writefile` do):

```
use fs;

main() {
    with (local out = fs::open("notes.txt", "w")) {
        out->println("first line");
        out->write("second ", "line\n");
    }
    local n = 0;

    with (local f = fs::open("notes.txt")) {
        for (local line in f) {
            n++;
            println(n, line);
        }
    }

    with (local more = fs::open("notes.txt", "a")) {
        more->println("third line");
    }
    println(len(readfile("notes.txt")), "bytes");
}
```

```
$ kukel run notes.kkl
1 first line
2 second line
34 bytes
```

| Function | Description |
|---|---|
| `fs::open(path [, mode])` | Opens a file and gives an `fs::File`. The mode is as in C: `"r"` (the default) reads; `"w"` writes, emptying the file first (or making it); `"a"` appends, making the file if needed; `"x"` makes a new file, and is an `IOError` if there is one (`file exists`). With `+` (`"r+"`, `"w+"`, `"a+"`, `"x+"`) the file is also open the other way. Any other mode is a `ValueError`. New files get the mode `-rw-r--r--` less what the umask takes away, as for `writefile`. A directory is an `IOError` (`fs::open: src: is a directory`) |
| `fs::temp([pattern [, dir]])` | Makes a new, empty file and gives it as an `fs::File` open `"w+"`. Its name is `pattern` (by default `"kukel-*"`) with the last `*` replaced by random digits, or with them at the end when there is no `*` (`"report-*.txt"`); it is made in `dir`, or else in the system's directory for temporary files (`$TMPDIR` or `/tmp`; on Windows `%TMP%`). Only its owner can read and write it (`-rw-------`). `f->name()` gives its path. It stays until the program removes it (`fs::remove(f->name())`), so another program can be given its path. A pattern with a path separator is a `ValueError` (the directory is the second argument). A temporary file in the directory of the file it will replace can replace it at once with `fs::rename`, once it is closed (example below) |
| `fs::tempdir([pattern [, dir]])` | Makes a new, empty directory in the same way (`drwx------`) and gives its path; `fs::removeall` removes it |
| `fs::stdin()`, `fs::stdout()`, `fs::stderr()` | The program's standard input, output and error as `fs::File`s (the same object at each call). They share the program's own: the built-in `readline()` and the member function `readline()` of standard input read from the same input, what `println` and standard output's `write` write keeps its order, and standard error writes out standard output first, as `eprint` does. So a function can take any `fs::File` and be given a file or a standard stream |
| `fs::memory([text])` | An `fs::File` in memory, open for reading and writing (mode `"r+"`), that holds `text` (by default nothing) with the position at its start. Everything but `lock` works as on a file on disk (`read`, `readline`, `for`, `write`, `print`, `seek`, `tell`, `truncate`, `close`; writing past the end fills the gap with zero bytes), and `f->text()` gives what it holds. So a function that writes to (or reads from) an `fs::File` can be given one in memory: `local f = fs::memory(); report(f); println(f->text());`. `lock` is a `ValueError`, `name()` gives `nil`, and it prints as `fs::File(<memory>, 12 bytes)` (closed: `fs::File(<memory>, closed)`, and `text()` is then a `ValueError` as the other member functions are); nothing is written anywhere, and it is gone with its last reference |

An `fs::File`'s member functions; strings are bytes, so there is no text
or binary mode:

| Function | Description |
|---|---|
| `f->readline()` | The next line without its `\n` (or `\r\n`), or `nil` at the end, as `readline()` reads standard input; a last line without `\n` is a line too |
| `f->iter()` | A generator of the lines from where the file is, each as `readline()` gives it, so that `for (local line in f)` walks the file's lines (`for (local i, line in f)` counts them from 0). A loop left early leaves the file open, where reading stopped; closing the file in the loop ends it with a `ValueError` |
| `f->read([n])` | Up to `n` bytes (fewer only at the end of the file), or without `n` the rest of the file; `nil` when nothing is left. `n` of 0 gives `""`, a negative one is a `ValueError` |
| `f->write(s, ...)` | Writes the strings, with nothing between them, and gives `f` (so calls can be chained). Any other value is a `TypeError`: `print` and `println` turn values into text |
| `f->print([x, ...])`, `f->println([x, ...])` | Write as the built-ins `print` and `println` do |
| `f->seek(offset [, whence])` | Moves the position to `offset` bytes from `whence`: `"start"` (the default), `"current"` or `"end"`; gives the new position. A position before the start is an `IOError` |
| `f->tell()` | The position, in bytes from the start |
| `f->flush()` | Writes out what is buffered |
| `f->truncate([size])` | Cuts the file to `size` bytes, by default to the position; a larger `size` makes it longer, with zero bytes. Writes out what is buffered first; the position stays. A file not open for writing is a `ValueError`, a standard stream or a pipe an `IOError` |
| `f->lock([kind [, timeout]])` | Locks the whole file, `"exclusive"` (the default) or `"shared"`, waiting until no other lock is in the way, or at most `timeout` seconds (0: only try). Gives `true`, or `false` when the time ran out. A file that has a lock gets the other kind in its place; when that kind cannot be had, it keeps the lock it had (unless another program took the file in that moment: then it has none, and `lock` gives `false` too). Below |
| `f->unlock()` | Writes out what is buffered (what was written under the lock), then gives up the lock (a file without one: nothing). `close` does it too |
| `f->close()` | Writes out what is buffered and closes the file; closing it again does nothing. A standard stream is only flushed, and stays open |
| `f->closed()`, `f->name()`, `f->mode()` | Whether it is closed; the path as given to `fs::open` (`"<stdin>"`, `"<stdout>"`, `"<stderr>"` for the standard streams, `nil` for a file of `fs::memory`); the mode (`"r"` for standard input, `"w"` for the others, `"r+"` in memory) |
| `f->text()` | What a file of `fs::memory` holds, all of it (also past the position); a `ValueError` for other files (`read` reads them) |

- Reads and writes are buffered (64 KiB), so writing many small pieces is
  fast; `flush` writes them out when another program must see them at once
  (a log that someone follows). A file open both ways may switch between
  reading and writing at any time, without a `seek` in between (unlike C):
  what is written goes where the reading stopped (on a pipe or a
  terminal, `"/dev/tty"`, reading and writing are apart: what was read
  ahead stays to be read). In mode `"a"` and `"a+"` every write goes to the
  end.
- Close files when done with them: `with` does it (as in the example). A
  file the program did not close is written out and closed when the
  program ends (also by `exit()`, an exception it does not catch, or
  Ctrl-C in `kukel profile`; not when the process is killed); a worker's
  when the worker ends (a worker still running when the program ends is
  cut off, and what its open files hold is lost: a worker closes its files,
  or the program `wait()`s for it); in a Go program that embeds Kukel, at
  `Close`. If
  it cannot be written out then, `kukel` reports it (`kukel: log.txt: no
  space left on device`) and ends with exit code 1, and a worker's
  `wait()` throws a `WorkerError` that names it (`worker job failed:
  IOError: log.txt: ...`).
- After `close`, the other member functions are a `ValueError`
  (`fs::File::read: notes.txt is closed`), as are reading a file not open
  for reading and writing one not open for writing (`... is not open for
  writing`). What the system refuses is an `IOError` that names the
  function and the file: `fs::File::write: log.txt: no space left on
  device`. A standard stream has no position: `seek` and `tell` are an
  `IOError`, as is `seek` on a pipe.
- Reading standard input, a pipe, a terminal or a device waits, as
  `readline()` does (`kukel profile -cpu` leaves it out); reading and
  writing a file on disk is work, not waiting. Such a wait cannot be cut
  short.
- Locks are the system's: `flock` on Linux, macOS and the BSDs, where they
  are *advisory* (only programs that lock see them; reading and writing
  are not stopped), and `LockFileEx` on Windows, where they are
  *mandatory*: others cannot read or write a file locked exclusively, and
  no one, the holder included, can write a file with a shared lock.
  They hold between processes, and between two `fs::open`s of one file in
  a program and its workers; any number of shared locks, or one exclusive
  lock. Waiting for one is waiting (`kukel profile -cpu` leaves it out),
  and stops when the program is cancelled. A lock on a standard stream is
  an `IOError`. Over a network file system they hold only as far as its
  server supports them. On other systems `lock` is an `IOError`.

```
use fs;

main() {
    // A new version next to the old one, then swapped: a reader sees the
    // old file or the new one, never half of it.
    local tmp = fs::temp("config-*.json", ".");
    tmp->write("{\"version\": 2}\n");
    tmp->close();                           // written out before the swap
    fs::chmod(tmp->name(), "rw-r--r--");
    fs::rename(tmp->name(), "config.json");

    // One copy of the program at a time appends.
    with (local out = fs::open("app.log", "a")) {
        out->lock();
        out->println("started");
    }                                       // close unlocks
    print(readfile("config.json"));
    print(readfile("app.log"));
    println(fs::stat("config.json")["mode"]);
}
```

```
$ kukel run swap.kkl
{"version": 2}
started
-rw-r--r--
```

- An `fs::File` prints as `fs::File("notes.txt", "r")`,
  `fs::File("notes.txt", closed)` or `fs::File(<stdin>)`. There is no `new
  fs::File`: files come from `fs::open`, so no class derives from it.

What the file system refuses (a missing path, a directory that is not
empty for `remove`, no permission) is an `IOError` whose message names the
function and the path (`fs::readdir: nope: no such file or directory`;
`fs::rename: old -> new: ...`). A Go program that embeds Kukel keeps a program away
from files by leaving `fs` out of `StandardModules` (and the file
built-ins in `DenyBuiltins`).

### json

```
use json;

main() {
    local text = json::encode({"name": "Kukel", "tags": ["fun"], "ratio": 2.0});
    println(text);                          // {"name":"Kukel","tags":["fun"],"ratio":2.0}
    println(json::decode(text)["tags"][0]); // fun
}
```

| Function | Description |
|---|---|
| `json::encode(v [, indent])` | `v` as JSON text: `nil` is `null`, vectors are arrays, maps are objects in their order (number keys become their text, so keys `1` and `"1"` in one map give the same JSON key twice; a key `inf` or `nan` is a `ValueError`). Floats keep a `.0` so they decode as floats again; a decimal is a number with its digits and scale (`12.50`), which `decode` reads as a decimal with the option `decimals`. With `indent` (spaces and tabs, such as `"  "`; anything else is a `ValueError`) the text spreads over lines. A function, class or object is a `TypeError`; `inf`, `nan`, a string that is not UTF-8, a value that contains itself, or vectors and maps nested more than 10000 deep is a `ValueError` |
| `json::decode(s [, options])` | The value JSON text `s` stands for: objects become maps (in the order of the text; a repeated key keeps its first place and its last value), arrays vectors, a number without fraction or exponent that fits in 64 bits an int, any other number a float (one too large for a float is `inf` or `-inf`). With `{"decimals": true}` any other number is a decimal instead, exact and with the scale of its text (`12.50` is `12.50d`, `1e3` is `1000d`); one beyond a decimal's limits (1000 digits, scale 1000) is a `ValueError`. Another option is a `ValueError`. Invalid UTF-8 and lone surrogates (`"\ud800"`) become U+FFFD. Invalid JSON is a `ValueError` whose message names the byte (counted from 1) where the text goes wrong: `invalid JSON at byte 7: invalid character '}' where a value should be`, or `invalid JSON: unexpected end of text`. Arrays and objects nested more than 10000 deep are a `ValueError` too ("arrays and objects nested more than 10000 deep") |

### net

TCP connections, connections over Unix sockets, TLS (encryption) on
them, and UDP packets: to talk with other programs and machines in their
own protocols (a web server, a
mail server, a game, a device). For messages between Kukel programs `zmq`
is often simpler; for files over the network `p9`.

```
use net;
use events;

main() {
    local server = net::listen("tcp://127.0.0.1:0");   // port 0: any free port

    server->onconnect(fn(conn) {                        // an echo server, on the event loop
        conn->ondata(fn(data) {
            if (data == nil) {                          // the client sends no more
                conn->close();
                server->close();
            } else {
                conn->write(upper(data));
            }
        });
    });
    local c = net::connect(server->endpoint(), 5);      // at most 5 seconds to connect
    c->println("hello");
    c->println("world");
    c->closewrite();
    events::run();                                      // until the server is closed

    for (local line in c) {
        println(line);                // HELLO, WORLD
    }
    c->close();
}
```

Addresses are `"tcp://host:port"` (`"tcp://[::1]:80"` for IPv6),
`"unix:///path"` (a Unix socket file; `"unix://name"` is a path relative
to the current directory), `"tls://host:port"` (TCP, encrypted from the
start: below) and, for UDP, `"udp://host:port"`; Unix datagram sockets
(the local syslog's `/dev/log`) are `"unixgram:///path"`, and go through
`net::udp` too. Port 0 picks
a free port, which `endpoint()` then shows. To listen, host `*` or nothing
(`"tcp://*:8080"`, `"tcp://:8080"`) is every interface. Data is strings
(bytes): text, or anything else such as the bytes of a binary protocol.

| Function | Description |
|---|---|
| `net::connect(address [, timeout [, options]])` | Connects to a `tcp://`, `unix://` or `tls://` address and gives a `net::Conn`; with `timeout` (`nil`: none), waits at most that many seconds, for a `tls://` address the TLS handshake included (without it, until the system gives up, often after a minute or more). A server that cannot be reached is a `NetError` (`net::connect: tcp://127.0.0.1:1: connection refused`, `host x not found`, `no connection within 5 seconds`); a wrong address (also a port beyond 65535, or a socket path longer than the system takes, 107 bytes on Linux) a `ValueError` |
| `net::listen(address [, options])` | Listens on a `tcp://`, `unix://` or `tls://` address and gives a `net::Listener`; a `tls://` one needs the options `cert` and `key` (below). An address in use or not allowed is a `NetError` (`address already in use`, also for a socket file that is there already). A Unix socket file is removed when the listener is closed |
| `net::udp(address)` | A `net::UDP` that sends and receives packets from the `udp://` address it is bound to (`"udp://127.0.0.1:0"`, or `"udp://*:5000"` to receive from every interface); or the same over a Unix datagram socket: `"unixgram:///path"` makes the socket file `path` (an existing one is a `NetError`, `address already in use`; `close` removes it), and `"unixgram://"` a socket without a file of its own, to send, to `"unixgram:///dev/log"` say (on Linux it gets an abstract address, `"unixgram://@a1b2c"`, which the receiver can answer). Windows has no Unix datagram sockets: there `unixgram://` is a `ValueError` |
| `net::lookup(host)` | The addresses of a host name, as strings (`["192.0.2.10", "2001:db8::10"]`); a name that is not found is a `NetError`, `""` a `ValueError` |
| `net::timedout(e)` | Whether `e`, a caught exception, is a `NetError` of a wait that ran out of time (a `timeout` of a connection, the timeout of `connect`, a TLS handshake), rather than a broken connection or a refusal. `false` for any other value |
| `net::hostname()` | The name of this machine, as the system has it (`"mail"` or `"mail.example.com"`; what follows the first dot depends on the system), for instance for SMTP's `EHLO` |

A `net::Conn` is one connection, both ways. Its reads and writes wait
until they are done; `timeout` bounds them, `ondata` hands what comes to
the event loop instead.

| Member function | Description |
|---|---|
| `c->read([n])` | What has come, at most `n` bytes (64 KiB without `n`); waits only when nothing has. `nil` at the end: the other side closed the connection, or its writing. `n` of 0 gives `""`, a negative one is a `ValueError` |
| `c->readline()` | The next line without its `\n` (or `\r\n`), or `nil` at the end; a last line without `\n` is a line too. A line longer than 1 MiB (1048576 bytes) is a `NetError`, so that a peer cannot fill the memory with one line; its bytes stay, for `read` |
| `c->readall()` | Everything until the end (`""` if nothing came). Only for a peer that ends: it has no limit |
| `c->iter()` | A generator of the lines, as `readline` gives them: `for (local line in c)` |
| `c->write(s, ...)` | Sends the strings and gives `c`; any other value is a `TypeError`. Nothing is buffered: what is written is sent |
| `c->print([x, ...])`, `c->println([x, ...])` | Send as the built-ins `print` and `println` write |
| `c->timeout(seconds)` | From now on each `read`, `readline`, `readall` and `write` that waits longer than `seconds` is a `NetError` (`no data within 5 seconds`; for `write`: `the data could not be sent within 5 seconds (part of it may have been)`); what came before the time ran out is kept for the next read. `nil` takes the limit away (the default). Gives `c`, so that `net::connect(a)->timeout(10)` works |
| `c->closewrite()` | Tells the other side that nothing more comes (its reads end), while this side can still read the answer. Many protocols need it: the other side answers once it has everything |
| `c->starttls(servername [, options])` | The TLS handshake on an open plain connection (STARTTLS, below); from then on it is encrypted. Gives `c`. The server's certificate must hold `servername`. Data that has come but was not read is a `NetError` and closes the connection: it can only have been sent before the encryption, perhaps by someone in between, to be read as if it came after. A failed handshake closes it too. On an encrypted connection, or one whose data goes to `ondata`, a `ValueError` |
| `c->tls()` | `nil` for a plain connection; else a map: `version` (`"TLS 1.3"`), `cipher`, `servername`, and of the other side's certificate, when it sent one, `subject` (`"CN=smtp.example.com"`), `issuer`, `expires` (a `time::Time`) and `verified` (`false` with the option `insecure`) |
| `c->ondata(f)` | The event loop (`events`) calls `f(data)` with what comes, and `f(nil)` once at the end; `events::run()` keeps going until then or until the connection is closed. Afterwards `read`, `readline`, `readall` and a second `ondata` are a `ValueError`. A connection that breaks is a `NetError` of the event loop (as for `zmq::Socket::onmessage`). `timeout` does not apply |
| `c->endpoint()`, `c->peer()` | The addresses of this side and the other side (`"tcp://127.0.0.1:43127"`; for a Unix socket, the one of the side that listens, and `""` for the other) |
| `c->close()`, `c->closed()` | Closes the connection (closing again has no effect); whether it is closed. Using a closed connection is a `ValueError`, except `close`, `closed`, `endpoint` and `peer` |

| Member function of `net::Listener` | Description |
|---|---|
| `l->accept([timeout])` | The next connection that comes, a `net::Conn`; with `timeout`, `nil` after that many seconds. A connection that comes later is kept for the next `accept` |
| `l->onconnect(f)` | The event loop calls `f(conn)` for each connection that comes; `events::run()` keeps going until the listener is closed. Afterwards `accept` and a second `onconnect` are a `ValueError` |
| `l->endpoint()` | The address listened on, with the port that port 0 picked; for every interface, the address the system reports (`"tcp://[::]:8080"`) |
| `l->close()`, `l->closed()` | Stops listening; the connections it gave stay open |

| Member function of `net::UDP` | Description |
|---|---|
| `u->sendto(data, address)` | Sends `data` as one packet to a `udp://` address (a `unixgram://` one from a `unixgram://` socket; another kind is a `ValueError`; a socket file without a reader is a `NetError`, `connection refused`). Packets may get lost, come twice or in another order: the protocol must allow that. A packet larger than the system takes (about 64 KiB, often less on the way) is a `NetError` |
| `u->receive([timeout])` | The next packet as `[data, from]`, where `from` is the sender's address, which `sendto` takes for the answer; with `timeout`, `nil` after that many seconds. A packet that comes later is kept for the next `receive` |
| `u->onmessage(f)` | The event loop calls `f(data, from)` for each packet; `events::run()` keeps going until the socket is closed. Afterwards `receive` and a second `onmessage` are a `ValueError` |
| `u->endpoint()`, `u->close()`, `u->closed()` | The address bound to; closing; whether it is closed |

```
use net;

main() {
    local a = net::udp("udp://127.0.0.1:0"), b = net::udp("udp://127.0.0.1:0");
    a->sendto("ping", b->endpoint());
    local p = b->receive(5);                           // [data, from], or nil after 5 seconds

    if (p != nil) {
        println(p[0], p[1] == a->endpoint());          // ping true
        b->sendto("pong", p[1]);
    }

    println(a->receive(5)[0]);                         // pong
    a->close();
    b->close();
}
```

Connections print as `net::Conn(tcp://127.0.0.1:8080)` (the other side),
listeners as `net::Listener(tcp://127.0.0.1:8080)` and UDP sockets as
`net::UDP(udp://127.0.0.1:5000)` (`net::UDP(unixgram:///tmp/log.sock)`), with `, closed` once closed. What a
program leaves open is closed when it ends, and `with` closes them too.
A program waiting in `connect`, `accept`, a read, a write or `receive` can
be stopped by the Go program that runs it, as other waits can. A Go
program that embeds Kukel keeps the network away from a program by
leaving `net` (and `zmq` and `p9`) out of `StandardModules`.

**TLS.** An encrypted connection is a `net::Conn` like any other: the
same reads, writes, timeouts and `ondata`. There are two ways to one:

```
// TLS from the first byte (SMTPS on port 465, IMAPS on 993, HTTPS on 443):
local c = net::connect("tls://smtp.example.com:465", 10);

// STARTTLS: plain first, then encrypted on the same connection (SMTP on 587):
local d = net::connect("tcp://smtp.example.com:587", 10)->timeout(10);
d->readline();                                  // 220 the greeting
d->write("EHLO me.example.com\r\n");          // ... its 250 lines ...
d->write("STARTTLS\r\n");
d->readline();                                  // 220 go ahead
d->starttls("smtp.example.com");
```

The other side's certificate is checked against the system's root
certificates and the server's name: the host of the address for
`net::connect`, the `servername` for `starttls`. What fails is a
`NetError` that says why: `TLS handshake failed: certificate signed by
unknown authority`, `certificate is valid for mail.example.org, not
smtp.example.com`, `certificate has expired or is not yet valid`, `the
other side does not speak TLS`. TLS 1.2 is the oldest version accepted.

The options (a map; another key is a `ValueError`):

| Option | For | Meaning |
|---|---|---|
| `"ca"` | `connect`, `starttls` | a file of root certificates (PEM) to check the server's against, instead of the system's: for an own CA or a test server |
| `"servername"` | `connect` | the name the certificate must hold, when it is not the host of the address (an address by IP number, say) |
| `"cert"`, `"key"` | all | a certificate and its private key (PEM files): the client's, for a server that asks for one; for `net::listen`, the listener's (required) |
| `"insecure"` | `connect`, `starttls` | `true`: the certificate is not checked. Anyone in between can then read and change the data; only for tests |

A `tls://` listener does the handshake of each connection as it comes,
before `accept` or `onconnect` hands it out, so a program can connect to
its own listener; a client whose handshake fails, or does not finish
within 10 seconds, is dropped without notice. It does not ask clients
for certificates. An encrypted connection prints as
`net::Conn(tcp://127.0.0.1:8080, TLS)`; `endpoint()` and `peer()` stay
`tcp://` addresses, the listener's endpoint is its `tls://` address.
STARTTLS on the side that listens (for a server of such a protocol) is
not there yet.

### os

Facts about the running process. For now the process id; the
environment is the built-in `getenv` (section 10).

| Function | Description |
|---|---|
| `os::pid()` | The id of the process that runs the program: of `kukel`, or of the Go program that embeds Kukel (its workers share it). Syslog's records carry it (`logging::pid`) |

### p9

The 9P file protocol of Plan 9 and Linux, in both its versions: 9P2000
and 9P2000.L. A client reads and writes the files of a 9P server; a server
serves a tree of directories and files that the program builds, whose
files hold a string or call a Kukel function, or a directory of the local
disk. It is the protocol that
Linux mounts with `mount -t 9p` and that Plan 9 and plan9port use for
their files.

```
use p9;

main() {
    local t = new p9::Tree(), visits = 0, notes = [];
    t->file("/motd", "hello\n");
    t->file("/stats/visits", fn() { visits++; return str(visits); });
    t->file("/notes", "", fn(data) { push(notes, data); });
    local s = p9::serve(t, "tcp://127.0.0.1:0");   // port 0: any free port

    local c = p9::dial(s->endpoint());     // could as well be another program

    for (local e in c->readdir("/")) {
        println(e["name"], e["dir"] ? "(directory)" : e["size"]);   // motd 6, notes 0, stats (directory)
    }
    print(c->read("/motd"));                // hello
    println(c->read("/stats/visits"), c->read("/stats/visits"));   // 1 2
    c->write("/notes", "remember the milk");
    println(c->version(), notes);          // 9P2000.L ["remember the milk"]
    c->close();
    s->close();
}
```

Addresses are `"tcp://host:port"` (the port is 564 when left out) and
`"unix:///path"` (a Unix socket file; `"unix://name"` is a path relative
to the current directory). For `p9::serve`, `"tcp://*:5640"` or
`"tcp://:5640"` listens on every interface (`"tcp://"` alone: on port 564),
and port 0 picks a free port.
Paths on the server start at the directory the client attached to; `"a/b"`
and `"/a/b"` are the same, and `..` stops at the top.

| Function or member function | Description |
|---|---|
| `p9::dial(address [, options])` | Connects to a 9P server and gives a `p9::Client`. The options are a map: `"version"` (`"9P2000.L"` or `"9P2000"`; without it 9P2000.L is tried first, then 9P2000), `"aname"` (the tree to attach to, for a server that has several; for a Kukel server, a directory of its tree), `"user"` (the user name sent with 9P2000; the user running the program by default) and `"timeout"` (seconds for the connection, the agreement on the version and the attach together, more than 0, 10 by default; beyond about 292 years: no limit; the requests after `dial` have none: a server that stops answering keeps the program waiting until it is stopped). A server that cannot be reached is a `NetError` (`p9::dial: tcp://127.0.0.1:1: connection refused`, `host x not found`), and so is one that takes the connection but gives no 9P answer in time ("no 9P answer within 10 seconds"); one that refuses the attach (an `aname` it does not have, or one that names a file: the top must be a directory) an `IOError`; a wrong address (also a port beyond 65535, or a socket path longer than the system takes, 107 bytes on Linux) or option a `ValueError` (`TypeError` for an option of the wrong type) |
| `c->readdir(path)` | The entries of a directory, by name. An **entry** is a map as for `fs`: `name`, `size`, `dir`, `link`, `mode` (`"-rw-r--r--"`) and `time` (a `time::Time`; 9P2000 has whole seconds only). `link` is true only for a symbolic link a server shows as one: a Kukel server follows links |
| `c->stat(path)`, `c->exists(path)` | The entry of a file or directory (the top is named `"/"`); whether there is one (`false` only for "not there", also for a path through a file: other failures are exceptions, as for `stat`) |
| `c->read(path)` | The content of a file, as a string |
| `c->write(path, s)` | Makes the content of a file `s`: the file is truncated first, or made if it is not there (when the server allows that) |
| `c->mkdir(path)`, `c->remove(path)` | Makes a directory; removes a file or an empty directory |
| `c->rename(from, to)` | Renames (moves) a file or directory. 9P2000 can only rename within a directory (another directory is an `IOError`); 9P2000.L can also move. Its messages name both paths (`p9::Client::rename: /a.txt -> /nodir/x: no such file or directory`) |
| `c->version()` | The version spoken: `"9P2000.L"` or `"9P2000"` |
| `c->close()` | Closes the connection (closing again has no effect). Using a closed client is a `ValueError`, except `version()`, `close()` and `closed()` |
| `c->closed()` | Whether the client is closed: by `close()`, or because the connection was lost |
| `new p9::Tree()` | An empty tree, for `p9::serve` |
| `t->file(path, content [, write])` | A file at `path`; the directories above it are made. `content` is a string, or a function that gives the content as a string; it is called each time a client opens the file. With `write`, a function, clients may write the file: when a client closes it, `write(data)` gets what the client wrote. A file already at `path` is replaced (clients see the new content the next time they open it). A path through a file, a file where a directory is (or the other way round), `"/"` as a file, and removing `"/"` or what is not there are a `ValueError` |
| `t->dir(path)` | A directory at `path`, and those above it |
| `t->remove(path)` | Takes the file or directory (with everything in it) out of the tree. A client that has it open goes on reading what it read |
| `p9::disk(dir [, options])` | The directory `dir` of the local disk, as a `p9::Disk` for `serve` and `mount`. It is read-only for clients unless the options say `{"readonly": false}`. A directory that is not there, or a file, is an `IOError`; another option a `ValueError` |
| `t->mount(path, disk)` | The disk directory appears at `path` in the tree (the directories above it are made; what was at `path` is replaced). `"/"` mounts it on a tree that is still empty. The tree's own `file`, `dir` and `remove` do not reach into a mounted directory (`ValueError`) |
| `p9::serve(tree, address)` | Serves the tree (or a `p9::Disk` on its own) at `address`, in both versions (each client picks one), and gives a `p9::Server`. An address that cannot be listened on (in use, no permission) is a `NetError` (`p9::serve: tcp://127.0.0.1:564: address already in use`); a wrong address a `ValueError`, as for `dial`; so is a tree or disk of a derived class whose constructor did not call `p9::Tree::Tree()` |
| `s->endpoint()` | The address served, with the port that port 0 picked (`"tcp://127.0.0.1:43127"`); for every interface, the address the system reports (`"tcp://[::]:5640"`) |
| `s->close()` | Stops the server: it no longer listens, and closes each connection once the request it is answering is answered (so a function of the tree may close its own server). Closing again has no effect |
| `s->closed()` | Whether the server is closed |

A file whose content is a string has that size; a file with a content
function has size 0 (it has no content until it is opened), as files that
a program makes up have on Plan 9 and in `/proc`. Clients cannot make,
rename or remove files of a Kukel tree, nor write files without a `write`
function: that is a "permission denied" `IOError` for them. Directories
show as `dr-xr-xr-x`, files as `-r--r--r--`, files with a `write`
function as `-rw-rw-rw-`; they belong to the user running the server.

The functions of a tree are Kukel functions and run one at a time on the
interpreter's goroutine: inside `events::run()`, which keeps going while a
server is open, or while a client of the same program waits for an answer
(so a program can read its own server, as above). A server program usually
ends with `events::run()`; a function of the tree can call `s->close()` to
end it. An exception in a content or `write` function fails the client's
request: a 9P2000 client gets the exception's message, a 9P2000.L client
an "input/output error"; the server goes on. A content function must give
a string.

What a server refuses (a missing file, no permission) is an `IOError`
whose message names the function and the path, with the server's message:
`p9::Client::read: /nope: file does not exist`. 9P2000.L carries only an
error number, so its messages are the system's (`no such file or
directory`). Writing, making, renaming or removing the top directory
(`"/"`) is an `IOError` in both versions. A connection that is lost (the
server went away) is a `NetError` (`p9::Client::read: /a: the connection is
lost: connection reset by peer`, or `... the server closed it`), and the
client is closed from then on.

In a **disk directory** clients see the files as they are on the disk,
with their sizes, permissions and times; they belong to the user running
the server (whatever their owner on the disk). Clients cannot get out of
the directory: `..` stops at its top, and a symbolic link that leads
outside it (or is absolute, or leads nowhere) is left out of listings and
cannot be opened; links that stay inside are followed. A read-only disk
(the default) refuses every change with "read-only file system" and shows
no write permissions. A writable one lets clients write, make, rename and
remove files and directories and change permissions and times, as the
user running the server may; owners and groups cannot change, and
symbolic links, hard links and device files cannot be made. A server
that shares a disk directory gives everyone who can reach it that
access: there is no authentication.

```
use p9;

main() {
    local t = new p9::Tree();
    t->file("/README", "the files are in /files\n");
    t->mount("/files", p9::disk("."));     // the current directory, read-only
    local s = p9::serve(t, "tcp://127.0.0.1:0");

    local c = p9::dial(s->endpoint());
    println(c->exists("/files/.."), c->stat("/files")["dir"]);   // true true

    try {
        c->write("/files/new.txt", "x");
    } catch (e) {
        println(e->message);               // p9::Client::write: /files/new.txt: read-only file system
    }

    c->close();
    s->close();
}
```

A client prints as `p9::Client(tcp://localhost:564, 9P2000.L)`, a tree as
`p9::Tree(3 files)`, a disk as `p9::Disk(/srv/data, read-only)` (or
without `read-only`), a server as `p9::Server(tcp://127.0.0.1:43127)`, each
with `closed` when closed. A tree has no notion of closed: it can be
served again after its server is closed. There is no authentication or encryption: use 9P
on a trusted network, or over an SSH tunnel or a VPN. A Go program that
embeds Kukel keeps a program off the network by leaving `p9` out of
`StandardModules`.

### process

Starting a program and waiting for it, for the module `proc` (section 12),
which is what programs use: `process` only starts, feeds, captures and
waits, with no checks of its own beyond its arguments, and gives no
errors for a program that fails. A Go program that embeds Kukel gets it
only when it names it in `StandardModules`, also when that is `nil`
(every other standard module): it is the largest power a module gives
([embedding.md](embedding.md)).

| Function | Description |
|---|---|
| `process::run(argv, options)` | Runs `argv` to its end with the options `proc::run` makes (`in`, `data`, `out`, `err`, `dir`, `env` as `"name=value"` strings, `timeout`, `max`), and gives a map: `started` (false, with `error`, when it could not be started), `code`, `signal`, `signum`, `out`, `err`, `time`, `timedout`, `truncated` |
| `process::pipe(argvs, options)` | Runs the commands of `argvs` as a pipeline (`proc::pipe`), and gives `run`'s map for the last, with `codes` and `signals` of all when there are two or more |
| `process::spawn(argv, options)` | Starts `argv` (with `"pipe"` also allowed for `in`, `out` and `err`) and gives a `process::Child` at once, or `run`'s map with `started` false |
| `c->stdin()`, `c->stdout()`, `c->stderr()` | Its pipes, as `fs::File`s, or `nil` |
| `c->wait([timeout])` | `run`'s map once it has ended (the same map later); `nil` when `timeout` seconds pass first |
| `c->kill([signal])` | Sends a signal to it and what it started (`proc::Process::kill`); whether it still ran |
| `c->pid()`, `c->running()` | Its process id; whether it has not ended |
| `c->onexit(f)`, `c->onlines(f, stream)` | Handlers in the event loop (`proc::Process::onexit`, `onlines`) |
| `process::lookpath(name)` | The path of the program `name` stands for, or `nil` |
| `process::environ()` | The environment as a map |
| `process::signum(name)` | The number of a signal (`"TERM"`: 15), or `nil` (also on Windows) |
| `process::shell()` | The shell `proc::sh` runs, `"/bin/sh"`, or `nil` on Windows |

### re

Regular expressions with Go's RE2 syntax
([syntax](https://pkg.go.dev/regexp/syntax)). A match takes time linear in
the length of the text, whatever the pattern: there is no backtracking, and
so no back references (`\1`).

```
use re;

main() {
    local mail = re::compile("(\\w+)@(\\w+)\\.com", "i");
    println(mail->match("Mail ANN@Example.COM"));            // true
    println(mail->groups("Mail ann@example.com"));           // ["ann@example.com", "ann", "example"]
    println(mail->replace("a@b.com, c@d.com", "$2:$1"));     // b:a, d:c
    println(re::compile("\\d+")->findall("1 22 333"));      // ["1", "22", "333"]
}
```

In a Kukel string, a backslash is written `\\`: `"\\d+"` is the pattern
`\d+`.

| Function or member function | Description |
|---|---|
| `re::compile(pattern [, flags])`, `new re::Regexp(pattern [, flags])` | A `re::Regexp`. `flags` are letters: `i` ignores case, `m` makes `^` and `$` match at line ends, `s` lets `.` match `\n`, `U` makes repetition lazy. A pattern that is not valid, or another flag, is a `ValueError` |
| `re::match(pattern, s)` | Whether `pattern` matches somewhere in `s` (compiles it each time) |
| `re::quote(s)` | `s` with the characters that mean something in a pattern escaped: `re::quote("1.5*2")` is `1\.5\*2` |
| `r->match(s)` | Whether `r` matches somewhere in `s` (anchor it with `^...$` for all of `s`) |
| `r->find(s)` | The first match, or `nil` |
| `r->findall(s [, n])` | All the matches (a vector, empty for none), or the first `n` (0 gives none, a negative `n` all) |
| `r->groups(s)` | The first match and its groups: `[match, group1, ...]` (a group that took no part is `nil`), or `nil` for no match |
| `r->names()` | The names of the groups, `""` for one without (`(?P<year>\d+)` is named `year`). The whole match has no entry: `names()[k]` names `groups(s)[k + 1]` |
| `r->replace(s, repl)` | `s` with every match replaced: `repl` is a string in which `$1`, `${1}` and `${name}` stand for groups (`$$` for a `$`; a name goes on as far as letters, digits and `_` go, so write `${1}x`, not `$1x`, which names the group `1x`), or a function that gets the match and gives its replacement (a string) |
| `r->split(s [, n])` | The parts of `s` between the matches (at most `n`, the last one holding the rest; 0 gives none, a negative `n` all) |
| `r->pattern()` | The pattern, with the flags in front (`(?i)...`) |

A `re::Regexp` prints as `re::Regexp("(?i)a+")`. Strings are bytes: `.`
and the classes match UTF-8 characters, and the positions are in bytes.

### strings

```
use strings;

main() {
    local b = new strings::Builder();

    for (local i = 0; i < 3; i++) {
        b->add(i, ";");
    }
    println(b->str(), b->len());            // 0;1;2; 6
}
```

A builder collects text from many parts. (`s += x` in a loop is fast too:
it appends to `s` in place when nothing else was added after `s`.)

| Member function | Description |
|---|---|
| `new strings::Builder([s])` | An empty builder, or one starting with string `s` |
| `b->add(values...)` | Appends the values as `print` writes them (none: nothing); gives `b`, so calls can be chained |
| `b->str()` | The string built so far |
| `b->len()` | Its length in bytes |
| `b->reset()` | Empties the builder; gives `b`, as `add` does |

A builder prints as `strings::Builder(6 bytes)`.

### task

Tasks are functions that run at the same time in one interpreter, taking
turns: a task runs until it waits (for a channel, `task::sleep`, another
task's end, or its turn after `task::pass()`), and then the next task that
is ready runs, in the order they became ready. They share the program's
globals and objects; since only one runs at a time, and only gives way
where it waits, the code between two waits is never interrupted by another
task. (For work on several processor cores, use [workers](#worker).)

```
use task;

producer(ch, n) {
    for (local i = 1; i <= n; i++) {
        ch->send(i * i);
    }
    ch->close();
    return "sent " + str(n);
}

main() {
    local ch = task::chan();
    local t = task::spawn(producer, ch, 3);

    for (local v in ch) {
        println(v);
    }
    println(t->join());
}
```

```
$ kukel run producer.kkl
1
4
9
sent 3
```

A task is cheap: one that waits takes about 1.3 KB, so a program can
have a hundred thousand of them. The program's `main` is a task too,
number 0. The
other tasks run only while `main` waits, or after `main` has returned when
the program waits for them: `return task::wait();` (or `return
task::wait(code);`) in `main`, or `kukel run -tasks wait`. Without that,
the program ends when `main` returns, and the tasks still running end with
it.

A task (and `main`) may wait anywhere: in its own code, in a generator,
and inside a function that Go code called (a `sort` comparator, a
generator's `next()`, an event handler, the function of `fs::walk`). Such
a function's Go caller keeps its place on the Go stack, which the tasks
share: a task waiting inside one runs the other tasks on top of it, so a
task that waits inside a call from Go *under* it, and is woken, goes on
only after the upper one's wait ends. When that upper wait could end only
through the tasks under it, it is a `DeadlockError` (it takes two tasks
waiting inside calls from Go at once, `main` counting as one, since its
caller is Go). Other tasks may change what such a function works on
while it waits: a `sort` whose comparator waits sorts the vector as it
was, and puts the result back over what they changed meanwhile. When
every task waits and nothing (no timer, no input or connection on its
way) can wake them, the waiting `main` gets a `DeadlockError`; after
`main` has returned (`-tasks wait`), the program ends with it. A wait
with a time (`task::sleep(inf)`, a long `alt` timeout) counts as
something that can wake: it is no deadlock.

The functions of other modules that wait do so as a task does, so the
other tasks run meanwhile: `time::sleep`; `readline`, and `readline` and
`read` of files that wait (standard input, pipes, terminals); `net`
(`connect`, `lookup`, reading and writing a connection, `accept`,
`starttls`, a UDP socket's `receive`); `proc` and `process` (`run`,
`pipe`, a program's `wait`); `worker` (`receive`, `wait`); `zmq`
(`connect`, `send`, `receive`, `poll`, the linger of `close`); `term::key`;
a file's `lock` and opening a FIFO; a `p9` client (in a program that has
no `p9::Tree` of its own); and `events::run()` (its handlers may wait
too, in place). What a task waited for when it is cancelled
is not lost: a line, data or a key read goes to the next read, a
connection accepted to the next `accept`, a message received to the next
`receive`. While a task waits for a file, a connection, a listener or a
socket, what would get in its way is a `ValueError`: the file's other
methods (but `readline`, `read` and `iter`; and while it waits for the
file's `lock`, all but `lock`), `ondata`, `onconnect` and `onmessage`, a
`zmq` `receive` or `poll` of a socket another task polls, and the reads
of standard input other than `readline`. These still hold up all tasks
until they are done: `tk`'s
dialogs (they run on the process's main thread, which is the
interpreter's), and a `p9` client's calls in a program that has trees of
its own (the trees' functions run while the client waits). Two tasks
that read the same connection, file, terminal or standard input at once
take turns: the second waits until the first has its data.

| Function | Description |
|---|---|
| `task::spawn(f, args...)` | A new task that runs `f(args...)` (a function, function literal, bound method or built-in); it runs when the running task waits. Gives a `task::Task` |
| `task::current()` | The running task |
| `task::pass()` | Lets the other ready tasks run first; the running task goes on after them (`yield` is a keyword) |
| `task::sleep(seconds)` | The running task waits that long; the others run meanwhile (0: as `pass()`). A negative or `nan` time is a `ValueError` |
| `task::chan([capacity])` | A new channel (`task::Chan`) that holds at most `capacity` values (an int from 0 to 2<sup>30</sup>; 0 if not given: a `send` waits until a task receives the value) |
| `task::alt(chans [, timeout])` | Waits for the first value of any channel of the vector `chans`, and gives `[index, value]` (index from 0); a closed channel gives `[index, nil]` at once; of several that are ready, the first in `chans` wins. With a `timeout` in seconds (`nil`: none), `[nil, nil]` when nothing came by then; 0 only looks. No channels and no timeout, or a negative timeout, is a `ValueError`; `chans` not a vector of channels a `TypeError` |
| `task::wait([code])` | In `main`: waits until all other tasks have ended, then gives `code` (`nil` if not given), so that `return task::wait(code);` ends the program with that exit code. In another task a `ValueError` |

| Member function | Description |
|---|---|
| `t->join()` | Waits until task `t` ends, and gives what its function returned; a task that ended with an exception throws that exception (the same `Error` object, with its trace) to each that joins it. A task cannot join itself (`ValueError`) |
| `t->cancel()` | Cancels `t`: its next wait (or the one it is in) throws a `CancelledError`, which it may catch (its `finally` blocks run). A task that has not started ends without running; one that has ended stays as it is. A task that ends with the `CancelledError` of its `cancel` is not reported as failed when nobody joins it |
| `t->done()` | Whether `t` has ended |
| `t->id()` | Its number: 0 for `main`, then 1, 2, ... in the order the tasks were made |
| `t->name()` | The name of the function it runs (`main` for `main`) |
| `c->send(v)` | Sends `v`: to a task waiting in `recv`, else into the channel if it has room, else waits until a task takes it. A `ValueError` on a closed channel (also for a sender waiting when it closes) |
| `c->trysend(v)` | Sends `v` as `send` does if that need not wait (a task waits in `recv`, or the channel has room), and gives `true`; else `false`, and `v` is not sent. A `ValueError` on a closed channel |
| `c->recv()` | The next value; waits for one. `nil` once the channel is closed and empty (a `nil` sent is `nil` too: `closed()` or a `for` loop tells them apart) |
| `c->close()` | No more values: the tasks waiting in `recv` get `nil`, and those waiting in `send` a `ValueError`. Values already in the channel can still be received. Closing again does nothing |
| `c->closed()` | Whether the channel is closed |
| `c->len()`, `c->cap()` | How many values it holds, and how many it can hold |
| `c->iter()` | A generator of the values until the channel is closed and empty, for `for (local v in c)` |

An exception that ends a task nobody joins is written to standard error
when the program ends (`task 2 (worker) failed: ValueError: ...`; with
the Go API, when the interpreter is closed); it does not end the
program. `exit(code)`, the step limit and cancellation end
the whole program, whichever task they happen in.

A task prints as `task::Task(1 producer)`, a channel as `task::Chan(2/10)`
(values held, capacity). Tasks and channels belong to the interpreter that
made them: a worker cannot use them (`TypeError`).

[examples/tchat.kkl](../examples/tchat.kkl) is a chat server over TCP with
a task for each connection: a hub task keeps who is there, and each
member gets an outbox channel that a writer task sends to its client.

### term

```
use term;

main() {
    println(term::size());                 // [80, 24]: columns and rows
    term::raw(fn() {
        print("\x1b[2J\x1b[H");             // clear the screen, cursor home

        for (local k = term::key(); k != nil && k != "q"; k = term::key()) { print(k, "\r\n"); }
    });
}
```

The terminal a key at a time, for programs that draw the screen
themselves with ANSI escape codes (`"\x1b[2J"` clears it, `"\x1b[5;10H"`
puts the cursor on row 5, column 10 and `"\x1b[H"` at the top left,
`"\x1b[K"` clears to the end of the line, `"\x1b[7m"` shows text reversed,
`"\x1b[1m"` bold and `"\x1b[0m"` normal again, `"\x1b[?25l"` and
`"\x1b[?25h"` hide and show the cursor):
a menu, a game, [examples/vi.kkl](../examples/vi.kkl). On Windows the
console is switched to understand those codes while the terminal is raw.

| Function | Description |
|---|---|
| `term::isterm()` | Whether the program's standard input and output are a terminal |
| `term::size()` | `[columns, rows]` of the terminal; without one, from the environment variables `COLUMNS` and `LINES`, else `[80, 24]` |
| `term::raw(f)` | Calls `f()` with the terminal in **raw mode** and gives its result: each key comes at once (no Enter needed), nothing typed is shown, and Ctrl-C is a key rather than the end of the program. Afterwards the terminal is as it was, also when `f` throws or the program calls `exit`. In raw mode a newline only moves down: write `"\r\n"` to start a new line. Without a terminal (or inside another `raw`) it only calls `f` |
| `term::key([timeout])` | The next key: `nil` at the end of the input, or when none came within `timeout` seconds (a key that comes later is not lost) |

A **key** is the character typed (`"a"`, `"é"`, `" "`: one character,
`utf8::len(k) == 1`) or the name of a key, of two or more letters:
`"Enter"`, `"Tab"`, `"Backspace"`, `"Esc"`, `"Up"`, `"Down"`, `"Left"`,
`"Right"`, `"Home"`, `"End"`, `"PageUp"`, `"PageDown"`, `"Insert"`,
`"Delete"`, `"F1"` to `"F12"`, `"Ctrl-A"` to `"Ctrl-Z"` (and
`"Ctrl-Space"`, `"Ctrl-\\"`, `"Ctrl-]"`, `"Ctrl-^"`, `"Ctrl-_"`), and
those a terminal sends with Ctrl, Alt or Shift held, as `"Ctrl-Left"`,
`"Shift-Tab"`, `"Alt-Up"`. A sequence it does not know comes as it is,
with `"Esc"` in front (`"Esc[99z"`). Esc and the keys after it are told
apart from such sequences by time: an Esc followed by nothing within 50
milliseconds is the Esc key.

Keys come from the program's standard input, which need not be a
terminal: from a pipe or a file the same bytes give the same keys (a
line end, also `"\r\n"`, is `"Enter"`; the byte 0x1b is Esc), so a
program can be tested with a file of keys, as `examples/vi.tests` does.
Only `kukel run` and `kukel exec` give a program the terminal itself: in
an interpreter of a Go program (the embedding API) `isterm()` is false
and `raw` changes nothing, and `key()` reads the standard input the Go
program gave it. Reading keys and `readline()` from the same input do not
mix well: a key read ahead belongs to `term::key`.

### time

```
use time;

main() {
    local t = new time::Time(
        2026,
        10,
        14,
        9,
        30,
        0,
    );       // UTC
    println(t->format("%d.%m.%Y %H:%M"), t->weekday());    // 14.10.2026 09:30 3
    local xmas = time::Time::parse("2026-12-25", "%Y-%m-%d");
    println(floor(xmas->sub(t) / 86400), "days");          // 71 days
    println(t->inzone("Asia/Tokyo"));                       // time::Time(2026-10-14T18:30:00+09:00)
}
```

A `time::Time` is an instant together with a time zone. Time zones are
names from the IANA database (`"Europe/Amsterdam"`, `"UTC"`, `"Local"`
for the system's zone); `kukel` carries the database, so they work on
every system. Durations are seconds (ints or floats). A time prints as
`time::Time(2026-10-14T09:30:00Z)` (RFC 3339, with a fraction of a second
when it has one: `2026-10-14T09:30:01.5Z`).

| Function | Description |
|---|---|
| `time::now()` | The current time, in the local time zone (its `zone()` is `"Local"`, unless the environment variable `TZ` names a zone; when `TZ` is set but empty, the zone is `"UTC"`) |
| `time::sleep(seconds)` | Waits that long (`ValueError` if negative or `nan`; beyond about 292 years it waits as long as the program runs) |
| `new time::Time(year, month, day [, hour [, minute [, second [, zone]]]])` | That time in `zone` (default `"UTC"`, as is `""`; an unknown zone is a `ValueError`); `year` to `minute` are ints, `second` may have a fraction. Values out of range carry over (month 13 is January of the next year); a `second` of `nan` or `inf`, or a time beyond about 2.9e11 years from 1970, is a `ValueError` |
| `time::Time::parse(text [, format [, zone]])` | The time `text` stands for: without `format` in RFC 3339 (`"2026-10-14T09:30:00+02:00"`), else by `format` (below). A text without an offset is in `zone` (default `"UTC"`; `zone` needs a `format`, since RFC 3339 text has an offset; an offset in the text, `%z`, wins over `zone`). A text that does not match, or a date that does not exist (`"2026-02-30"`), is a `ValueError`, as is a year beyond about 2.9e11 years from 1970. A local time that a daylight-saving change skips or repeats is not an error: it gets the offset of one of the two sides (in Europe/Amsterdam, 02:30 on the day clocks jump from 02:00 to 03:00 becomes 03:30); which side is not specified |
| `time::Time::fromunix(seconds)` | The time that many seconds after 1970-01-01 00:00 UTC, in UTC (`nan`, `inf` and values beyond about 2.9e11 years are a `ValueError`, as for `add`) |

| Member function | Description |
|---|---|
| `t->year()`, `t->month()`, `t->day()` | The date: 2026, 1 to 12, 1 to 31 |
| `t->hour()`, `t->minute()`, `t->second()`, `t->nanosecond()` | The time of day |
| `t->weekday()` | 0 (Sunday) to 6 (Saturday) |
| `t->yearday()` | 1 to 366 |
| `t->zone()` | The zone's name (`"Europe/Amsterdam"`, or an offset such as `"+02:00"` for a time parsed with one; `"UTC"` for an offset of zero) |
| `t->offset()` | Seconds east of UTC (7200 for CEST) |
| `t->unix()` | Seconds since 1970-01-01 00:00 UTC, as a float |
| `t->format([format])` | The time as text: without `format` in RFC 3339, else by `format` (below) |
| `t->add(seconds)` | The time that many seconds later (earlier if negative); `nan`, `inf`, and a value or result beyond about 2.9e11 years from 1970, are a `ValueError` |
| `t->sub(u)` | The seconds from `u` to `t`, as a float (exact also over centuries) |
| `t->before(u)`, `t->after(u)`, `t->equal(u)` | Compare instants (`equal` ignores the zone; `==` compares objects) |
| `t->compare(u)` | -1, 0 or 1 |
| `t->utc()`, `t->inlocal()`, `t->inzone(zone)` | The same instant in UTC, the local zone, or `zone` |

**Formats** use `%` directives; any other character stands for itself:

| | | |
|---|---|---|
| `%Y` year (2026) | `%m` month (01-12) | `%d` day (01-31) |
| `%e` day, padded with a space | `%H` hour (00-23) | `%I` hour (01-12) |
| `%M` minute (00-59) | `%S` second (00-60) | `%f` microseconds (000000-999999) |
| `%p` AM or PM | `%y` year (00-99: the last two digits; 95 for the year -5) | `%j` day of the year (001-366) |
| `%b` month (Jan) | `%B` month (January) | `%a` weekday (Mon) |
| `%A` weekday (Monday) | `%z` offset (+0200) | `%Z` zone abbreviation (CEST; empty for a time parsed with an offset) |
| `%%` a `%` | | |

`parse` takes the same directives, except `%Z` (abbreviations are
ambiguous; use `%z`). Numbers may have fewer digits than shown (`%Y` may have a sign, and
reads at most 4 digits when another directive follows at once, as in
`%Y%m%d`, else all of them, so that a year after 9999 is read back), `%f` reads 1 to 9 digits as a fraction of
a second, `%z` also reads `Z`, `+02` and `+02:00` (hours up to 23, minutes
up to 59), `%y` reads 69-99 as 1969-1999 and 00-68 as 2000-2068, and names
are read in any case. `%I` (01-12) and `%p` come together; `%H` is the
hour 00-23. A weekday (`%a`, `%A`), and a day of the year (`%j`) next to a
month and day, must match the date. With a format, second 60 (a leap
second) is accepted and counts as the first second of the next minute
(RFC 3339 without a format does not allow it). Parts the format leaves out
are those of 1970-01-01 00:00:00. A text that does not match, or an
unknown directive, is a `ValueError`.

### tk

Desktop windows with Tk widgets, whose event handlers are Kukel functions
(closures, bound methods). Tk comes with kukel itself (Tcl/Tk 9, through
the Go package `modernc.org/tk9.0`, without a C compiler or Tcl/Tk on the
system); it is unpacked to the user's cache directory the first time.

The module adds about 19 MB to kukel, so it is only in a kukel built with
the build tag `tk` (`go build -tags tk ./cmd/kukel`, `make tk`, or the
`kukel-tk` archives of a release). In another kukel, `use tk;` is a
compile error that says so.

```
use tk;
use events;

main() {
    local w = new tk::Window("Counter"), n = 0;
    local label = new tk::Label(w, "clicked 0 times", {"width": 20});
    local button = new tk::Button(w, "Click me");
    button->onclick(fn() {
        n++;
        label->settext("clicked " + str(n) + " times");
    });
    label->pack({"padx": 10, "pady": 5});
    button->pack({"pady": 5});
    events::run();          // until the window is closed
}
```

**How it runs.** Handlers run in `events::run()` (see [events](#events)),
one at a time like all handlers, so timers, `zmq` sockets and workers mix
with the windows. Each open window keeps `run()` going; closing the first
window (by the user, or with `close()`) closes all windows and ends Tk for
the rest of the program. After that, making a window, a widget, a menu, a
`tk::Radiogroup` or a `tk::Image`, a dialog, the theme functions, and
changing a group are a `TkError` (`new tk::Image` reads its file first:
one it cannot read is still an `IOError`, and one that is not PNG or GIF a
`ValueError`); what only
reads what the program already has still works (`w->title()`,
`w->closed()`, `g->value()`, printing). An exception a handler does not
catch goes to the event loop like that of any handler (`events::onerror`),
also when the handler closed the last window. Tk runs on the main thread of
the process, so only the program `kukel` runs can use it, not a worker; a
Go program that embeds kukel calls `Run` in its main goroutine (on Linux
anything else is a `ValueError`; elsewhere it is not checked, and the
process may crash). Without a display (`$DISPLAY` on Linux), the first use
of Tk is a `TkError`; `tk::available()` tells beforehand.

The widgets are Tk's themed widgets (they look like the desktop's), except
`Text`, `Listbox` and `Canvas`, which Tk has only in its classic form. Once
its window is closed, a widget or menu cannot be used any more (a
`ValueError`). Member functions that change something give the object
itself, so calls chain: `new tk::Label(f, "Name:")->grid({"row": 0})`;
`close()` gives nil.

Strings for Tk (texts, titles, labels, lines, file types) may not hold NUL,
vertical tab or form feed (`"\x00"`, `"\x0b"`, `"\x0c"`): a `ValueError`.
Tcl splits words at the latter two, which would let such a string add its
own options to a Tk command.

**Options.** Widgets take options in a map, as the last argument of the
constructor or in `w->configure(options)`: `new tk::Label(w, "Name:",
{"anchor": "w", "width": 10})`. Each class has its own (in the tables
below); an unknown option, or a value of the wrong kind, is a `ValueError`
that says what is allowed (options that are not a map: a `TypeError`).
Sizes are pixels, except the `width` of the widgets that show text (labels,
buttons, entries, check and radio buttons, texts, list boxes, comboboxes), which counts
characters (0 to 1000), and the `height` of a text or list box, which
counts lines (1 to 1000). Colours are names (`"red"`, `"light blue"`) or
`"#rgb"`, `"#rrggbb"` (also `"#rrrrggggbbbb"`); an unknown name is a
`TkError`. The text of a label or button is not an option: `settext`.

Widgets with text (labels, buttons, entries, check and radio buttons,
texts, list boxes, comboboxes) and canvas text take a `font`: a map with
some of `family` (a font family such as `"DejaVu Sans"`, at most 200
bytes), `size` (points, 1 to
500), `bold`, `italic` and `underline` (`true` or `false`), as in
`{"family": "Helvetica", "size": 12, "bold": true}`; what is left out is
the platform's default. A family the system does not have gives Tk's
nearest one.

**Themes.** On Linux and the BSDs kukel uses Tk's `clam` theme (its
`default` looks plain); macOS and Windows keep their native themes.
`tk::themes()` lists the themes there are, `tk::theme()` gives the one in
use, and `tk::settheme(name)` changes it for all windows.

**Colours.** The widgets take the theme's colours, except where the
program gives its own: `tk::setcolors(palette)` sets colours for all
windows and widgets at once (also those made later, and they stay after
`tk::settheme`), and a frame or label takes its own `background` (a label
also `foreground`), as for the title of a panel in a colour of its own. The
parts of the palette, each a colour and each optional (what is left out
keeps what it was):

| Part | What it colours |
|---|---|
| `background` | windows, frames, labels, buttons, check and radio buttons, tabs, menus, the parts of sliders and scrollbars |
| `foreground` | text, the cursor of an entry or text, the arrows of drop-down lists, the tick of a check entry in a menu |
| `field` | where text is typed or listed: entries, drop-down lists, texts, list boxes |
| `select`, `selectforeground` | selected text and lines, and their text |
| `trough` | the groove of a slider or scrollbar |
| `border` | outlines, and the focus ring |
| `active` | a button (also a check box, tab, menu entry, ...) under the mouse or pressed, and the tabs not shown |
| `disabled` | the text of a widget that is off (`state` `"disabled"`) |

A program that wants all its pairs at a contrast ratio of its choosing
(black on white, as WCAG asks) sets them all; `examples/lmw/lmwtheme.kkl`
works them out for a minimum ratio. A canvas has its own `background`.

**Layout.** A widget appears once its parent places it with `pack` or
`grid`; each window or frame uses one of the two for its widgets (mixing
them is a `ValueError`). Frames hold widgets, and nest.

| Layout | Description |
|---|---|
| `w->pack([options])` | Places the widget after the ones packed before it. Options: `side` (`"top"`, the default, `"bottom"`, `"left"`, `"right"`), `fill` (`"none"`, `"x"`, `"y"`, `"both"`), `expand` (`true`: the widget gets a share of extra space), `padx`, `pady` |
| `w->grid([options])` | Places the widget in a cell of a grid: `row`, `column` (from 0), `rowspan`, `columnspan`, `sticky` (the sides of the cell it sticks to, some of `n`, `s`, `e`, `w`: `"w"`, `"ew"`, `"nsew"`), `padx`, `pady` |
| `c->rowconfigure(i, options)`, `c->columnconfigure(i, options)` | Of a window or frame: how row or column `i` of its grid grows. `weight` (a share of extra space; 0, the default: it does not grow), `minsize`, `uniform` (rows or columns with the same name get the same size) |

```
use tk;
use events;

main() {
    local w = new tk::Window("Login");
    local f = new tk::Frame(w, {"padding": 10});
    f->pack({"fill": "both", "expand": true});
    new tk::Label(f, "Name:")->grid({"row": 0, "column": 0, "sticky": "w"});
    local name = new tk::Entry(f, {"width": 20});
    name->grid({"row": 0, "column": 1, "sticky": "ew"});
    new tk::Label(f, "Password:")->grid({"row": 1, "column": 0, "sticky": "w"});
    local password = new tk::Entry(f, {"show": "*"});
    password->grid({"row": 1, "column": 1, "sticky": "ew"});
    f->columnconfigure(1, {"weight": 1});
    local ok = new tk::Button(f, "Log in");
    ok->grid({"row": 2, "column": 1, "sticky": "e", "pady": 5});
    ok->onclick(fn() {
        println("hello,", name->text());
        w->close();
    });
    name->focus();
    events::run();
}
```

**Events.** Besides the handlers of the widgets (`onclick`, `onenter`,
`onselect`, `onchange`), `w->bind(sequence, f)` calls `f(e)` for an event
of a window or any widget, with Tk's event names: `"<Key>"`,
`"<Key-Return>"`, `"<Control-Key-s>"`, `"<Button-1>"` (the left mouse
button), `"<Double-Button-1>"`, `"<ButtonRelease-1>"`, `"<B1-Motion>"`
(moving with the button down), `"<Motion>"`, `"<Enter>"`, `"<Leave>"`,
`"<FocusIn>"`, `"<Configure>"` (a new size), and virtual events such as
`"<<Copy>>"`. `e` is a map: `key` (the key's name, as `"Return"`, `"a"`)
and `char` (the character typed) for key events, nil for others; `x` and
`y` (the mouse, relative to the widget; on a canvas, canvas coordinates;
for `<Configure>`, the widget's position in its parent); `xroot` and
`yroot` (the mouse on the screen: where a pop-up menu goes); `delta` (the
mouse wheel; 0 for other events); `width` and `height` (for
`<Configure>`, else nil). Binding a sequence again replaces the handler,
and `bind(sequence, nil)` removes it. A sequence Tk does not know
(`"<Foo>"`) is a `ValueError`. A binding on a window also gets the
events of the widgets in it (a key binding there works wherever the focus
is in the window).

An event goes first to the binding of the widget, then to what the widget
does itself (a text or entry takes the typed key; Ctrl+K deletes to the end
of the line, and in a text Ctrl+O makes a new line), then to the binding of
its window. So in a `<Key>` handler of an entry, `text()` does not have the
key yet (`<KeyRelease>` comes after it). A handler that returns `false`
stops the event there: what comes after it does not run (as `onclose`
returning `false` keeps a window open). Any other result (nil, `true`, ...)
lets the event go on. A shortcut that must not reach a text or entry is
bound on that widget too, with a handler that returns `false`:
`text->bind("<Control-Key-o>", fn(e) { open(); return false; })`.

The handlers of the widgets run for what the user does, not for the
program's own changes: `setchecked`, `setvalue` and `setselected` do not
call them. `invoke` of a button or menu entry calls the handler also when
the button or entry is disabled (it is the program's own call). `onenter`
runs before a `bind("<Return>")` handler of the entry, and `onselect`
before a `bind("<<ListboxSelect>>")` handler of the list box, so such a
handler that returns `false` does not stop them. Note that
a button takes the keyboard focus when clicked; an entry gets it back with
`focus()`.

| Function | Description |
|---|---|
| `tk::available()` | Whether Tk can be used; it starts Tk. False without a display, after Tk ended, and off the main thread (in a worker) |
| `tk::themes()`, `tk::theme()`, `tk::settheme(name)` | The themes there are (a vector of names), the one in use, and choosing one (it gives nil; an unknown name is a `ValueError`); the fonts given to widgets stay, and so do the colours of `setcolors` |
| `tk::setcolors(palette)` | Sets the colours of all windows and widgets (above): a map of some of `background`, `foreground`, `field`, `select`, `selectforeground`, `trough`, `border`, `active` and `disabled` to colours; gives nil. Another key is a `ValueError`, a colour Tk does not know a `TkError`, and either changes nothing |
| `tk::colors()` | The palette set so far: a map of the parts given to `setcolors`, in the order of the table above (`{}` before the first) |
| `tk::messagebox(text [, options])` | Shows a message and waits for a button; gives its name (`"ok"`, `"cancel"`, `"yes"`, `"no"`, `"retry"`, `"abort"`, `"ignore"`). Options: `title`, `detail` (a second, smaller text), `icon` (`"info"`, `"warning"`, `"error"`, `"question"`), `buttons` (`"ok"`, `"okcancel"`, `"yesno"`, `"yesnocancel"`, `"retrycancel"`, `"abortretryignore"`), `default` (the button Enter presses: one of those of `buttons`, else a `ValueError`), `parent` (an open window it shows over) |
| `tk::openfile([options])` | Lets the user choose a file to open; gives its path, or nil when cancelled. Options: `title`, `dir` (where it starts), `file`, `types` (`[["Kukel", ".kkl"], ["All files", "*"]]`: a name and patterns), `multiple` (`true`: a vector of paths), `parent` |
| `tk::savefile([options])` | Lets the user choose where to save; gives the path (the file need not exist; the dialog asks before an existing one is chosen), or nil. Options: `title`, `dir`, `file`, `types`, `ext` (added to a name without one, as `".txt"`), `parent` |
| `tk::choosedir([options])` | Lets the user choose a directory; gives its path, or nil. Options: `title`, `dir`, `mustexist`, `parent` |

The dialogs wait for the user: until the user answers, the program's other
windows take no input (they still redraw), and timers and other events of
the event loop wait. What the program printed before a dialog is written
out when it opens.

**Windows and frames.**

| Constructor or member function | Description |
|---|---|
| `new tk::Window([title])` | A window (the title is `"kukel"` when left out). The first one is Tk's main window: closing it closes all |
| `w->title()`, `w->settitle(s)` | The title |
| `w->onclose(f)` | `f()` is called when the user closes the window; when it returns `false`, the window stays open (to ask first). Nil: close at once (the default). When `f` throws, the window closes and the exception goes to the event loop |
| `w->close()` | Closes the window (and, the first window, all); a second `close()` does nothing |
| `w->closed()` | Whether the window is closed |
| `w->bind(sequence, f)`, `w->rowconfigure(i, options)`, `w->columnconfigure(i, options)` | See above |
| `new tk::Frame(parent [, options])` | A container for widgets in a window or frame. Options: `width`, `height`, `padding` (pixels inside the edge: one number, or `[x, y]`, or `[left, top, right, bottom]`), `relief` (`"flat"`, `"raised"`, `"sunken"`, `"groove"`, `"ridge"`, `"solid"`), `borderwidth`, `background` (a colour; the widgets in it keep their own) |
| `f->configure(options)`, `f->pack(...)`, `f->grid(...)`, `f->bind(...)`, `f->rowconfigure(...)`, `f->columnconfigure(...)` | See above |
| `new tk::Notebook(parent [, options])` | Pages, one shown at a time, chosen by a row of tabs. Its pages are frames made in it (`new tk::Frame(notebook)`); other widgets go in those frames (making one in the notebook itself is a `ValueError`). Options: `width`, `height` (of the pages), `padding` (around them). It has `configure`, `pack`, `grid` and `bind` |
| `n->add(frame, title)` | Makes `frame` the last page, with `title` on its tab; the first page added is shown. A frame made elsewhere, or a page already, is a `ValueError` |
| `n->select(i)`, `n->select(frame)` | Shows page `i` (from 0), or that page; a page it does not have is a `ValueError`. It calls no handler |
| `n->selected()` | The index of the page shown; nil while there are none (also after the window closed) |
| `n->onchange(f)` | `f(i)` is called when the user picks the tab of page `i` (with the mouse, or with the arrow keys once the tabs have the focus) |

A window prints as `tk::Window("title")` (and `tk::Window("title",
closed)`), a frame as `tk::Frame`, a notebook as `tk::Notebook(3 pages)`.

```
use tk;
use events;

main() {
    local w = new tk::Window("Settings");
    local tabs = new tk::Notebook(w, {"padding": 8});
    tabs->pack({"fill": "both", "expand": true});
    local general = new tk::Frame(tabs), colours = new tk::Frame(tabs);
    new tk::Checkbutton(general, "Start at login")->pack({"fill": "x"});
    new tk::Label(colours, "Contrast:")->pack({"side": "left"});
    new tk::Combobox(colours, ["AA", "AAA", "Max"], {"state": "readonly"})->pack({"side": "left"});
    tabs->add(general, "General")->add(colours, "Colours");
    tabs->onchange(fn(i) { println("page", i); });
    tabs->select(colours);
    events::run();
}
```

**Widgets.** All widgets have `configure(options)`, `pack`, `grid` and
`bind`; the parent is a window or a frame (a frame's may also be a
notebook).

| Constructor or member function | Description |
|---|---|
| `new tk::Label(parent, text [, options])` | A text. Options: `width` (characters), `font`, `image`, `compound` (below), `anchor` (where the text sits: `"w"`, `"center"`, `"ne"`, ...), `justify` (`"left"`, `"center"`, `"right"`: of several lines), `wraplength` (pixels before a line wraps), `padding`, `state` (`"normal"`, `"disabled"`), `background`, `foreground` (colours) |
| `new tk::Button(parent, text [, options])` | A button. Options: `width`, `padding`, `state`, `font`, `image`, `compound` (below) |
| `b->onclick(f)` | `f()` is called when the button is clicked (nil: nothing) |
| `b->invoke()` | Calls the `onclick` handler as a click would, at once: its result and exception come back |
| `new tk::Entry(parent [, text] [, options])` | A field for a line of text. Options: `width`, `font`, `justify`, `show` (a character shown for each typed one, as `"*"` for passwords; `""` shows the text), `state` (also `"readonly"`) |
| `e->onenter(f)` | `f(text)` is called when Enter is pressed in the entry |
| `e->focus()` | The keys typed go to the entry |
| `x->text()`, `x->settext(s)` | The text of a label, button, entry, check button or radio button |
| `new tk::Checkbutton(parent, text [, options])` | A box that is checked or not. Options: `width`, `padding`, `state`, `font` |
| `c->checked()`, `c->setchecked(b)` | Whether it is checked |
| `c->onchange(f)` | `f(checked)` is called when the user checks or unchecks it |
| `new tk::Radiogroup([value])` | Not a widget: the radio buttons of which one is chosen (`value`: the one chosen at first) |
| `g->value()`, `g->setvalue(s)` | The value of the radio button chosen (nil: none); `setvalue(nil)` chooses none |
| `g->onchange(f)` | `f(value)` is called when the user chooses a radio button of the group |
| `new tk::Radiobutton(parent, text, group, value [, options])` | A radio button of `group`, chosen when the group's value is `value` (a string that is not `""`). Options: `width`, `padding`, `state`, `font` |
| `new tk::Text(parent [, text] [, options])` | Several lines of text, which the user can edit. Options: `width` (characters), `height` (lines), `font`, `wrap` (`"none"`, `"char"`, `"word"`), `state` (`"disabled"`: the user cannot change it; the program can), and in the constructor `scroll` (`"x"`, `"y"`, `"both"`: scrollbars; `"none"`, the default) |
| `t->text()`, `t->settext(s)` | The whole text |
| `t->append(s)` | Adds `s` at the end, and shows the end (for a log) |
| `new tk::Listbox(parent [, lines] [, options])` | Lines to choose from (a vector of strings). Options: `width`, `height` (lines), `font`, `selectmode` (`"browse"`, the default: one line; `"extended"`: several, with Shift and Control; `"single"`, `"multiple"`), `state`, and in the constructor `scroll` |
| `l->items()`, `l->setitems(v)` | The lines |
| `l->selected()`, `l->setselected(v)` | The indexes of the lines chosen, a vector (`[]`: none); an index that is not a line's is a `ValueError` |
| `l->onselect(f)` | `f(selected)` is called when the user changes the lines chosen |
| `new tk::Scale(parent [, options])` | A slider for a number. Options: `from` and `to` (the ends: 0 and 100 when left out; numbers from -1e9 to 1e9), `step` (the values are `from` plus a multiple of it, with as many decimals as `step` and `from` have: in steps of 0.1, 0.3 and not 0.30000000000000004; 0, the default: any value), `orient` (`"horizontal"`, the default, `"vertical"`), `length` (pixels), `state` (`"disabled"` greys the label and the value too); and in the constructor only, `label` (a text above the slider) and `showvalue` (`true`: the value beside it, as an int or with as many decimals as the step has, 2 without a step; as wide as the wider end, also when `configure` changes them). With either, the slider sits in a frame of its own with them, which `pack` and `grid` place |
| `s->value()`, `s->setvalue(x)` | The value (at first `from`): an int when a `step` is given and `from` and `step` are whole numbers, else a float; `setvalue` puts `x` (any number) within the range and on a step (the end of the range is a value only when the range holds whole steps: from 0 to 10 in steps of 3, the largest is 9) |
| `s->onchange(f)` | `f(value)` is called when the user moves the slider to another value |
| `new tk::Combobox(parent [, lines] [, options])` | A field with a drop-down list of lines to choose from (a vector of strings). Options: `width` (characters), `height` (lines in the list), `font`, `justify`, `state` (`"normal"`, the default: the text can also be typed; `"readonly"`: only chosen; `"disabled"`) |
| `c->text()`, `c->settext(s)`, `c->items()`, `c->setitems(v)` | The text in the field; the lines of the list |
| `c->onselect(f)` | `f(text)` is called when the user chooses a line |

A widget prints as its class and text: `tk::Label("Name:")`,
`tk::Entry("typed")` (also once its window is closed: the last text),
`tk::Checkbutton("Bold", true)`, `tk::Radiobutton("Red", "red")`,
`tk::Radiogroup("red")`, `tk::Listbox(3 lines)` (`1 line`), `tk::Text`,
`tk::Scale(7)`, `tk::Combobox("green")`.

A settings window, opened from the main one (one at a time); closing it
without OK asks first:

```
use tk;
use events;

main() {
    local w = new tk::Window("Main");
    local settings = {"sound": true, "size": "medium", "volume": 50};
    local summary = new tk::Label(w, str(settings), {"padding": 10});
    local open = new tk::Button(w, "Settings...");
    summary->pack();
    open->pack({"pady": 5});
    local s = nil;
    open->onclick(fn() {
        if (s != nil && !s->closed()) { return;   // one at a time
        }
        s = new tk::Window("Settings");
        local f = new tk::Frame(s, {"padding": 10});
        f->pack({"fill": "both", "expand": true});
        local sound = new tk::Checkbutton(f, "Sound")->setchecked(settings["sound"]);
        sound->grid({"row": 0, "column": 0, "sticky": "w"});
        local size = new tk::Radiogroup(settings["size"]), row = 1;

        for (local name in ["small", "medium", "large"]) {
            new tk::Radiobutton(
                f,
                name,
                size,
                name,
            )->grid({"row": row, "column": 0, "sticky": "w"});
            row = row + 1;
        }
        local volume = new tk::Scale(
            f,
            {"from": 0, "to": 100, "step": 5, "length": 200, "label": "Volume", "showvalue": true},
        );
        volume->setvalue(settings["volume"])->grid({"row": 4, "column": 0, "sticky": "ew"});
        local ok = new tk::Button(f, "OK");
        ok->grid({"row": 5, "column": 0, "sticky": "e", "pady": 5});
        ok->onclick(fn() {
            settings = {"sound": sound->checked(), "size": size->value(), "volume": volume->value()};
            summary->settext(str(settings));
            s->close();
        });
        s->onclose(fn() {
            return tk::messagebox(
                "Close without saving?",
                {"buttons": "yesno", "icon": "question", "parent": s},
            ) == "yes";
        });
    });
    events::run();
}
```

**Menus.**

| Constructor or member function | Description |
|---|---|
| `new tk::Menu(window [, options])` | The menu bar of the window (one per window); with the option `{"popup": true}`, a pop-up menu (any number), shown by `popup` |
| `m->submenu(label)` | A `tk::Menu` that opens from this one (in a menu bar: a menu of it) |
| `m->item(label, f [, options])` | An entry that calls `f()`. Option: `accelerator`, a key shown next to it (`"Ctrl+S"`); the key itself needs a `bind` on the window |
| `m->check(label, f [, checked [, options]])` | An entry that is checked or not (`checked`: at first; `false` when left out); `f(checked)` is called when the user changes it (nil: nothing) |
| `m->checked(label)`, `m->setchecked(label, b)` | Whether a check entry is checked (`setchecked` calls no handler) |
| `m->radio(label, group, value [, options])` | An entry of a `tk::Radiogroup`, chosen when the group's value is `value`; a group may hold radio buttons and entries together. The group's `onchange` handler is called when the user chooses it |
| `m->separator()` | A line between entries |
| `m->enable(label, on)` | Whether the entry can be chosen |
| `m->invoke(label)` | Does what choosing the entry does, at once (for a key binding): an item calls its handler, a check entry is toggled and calls its handler, a radio entry is chosen and calls its group's; the handler's result comes back |
| `m->popup(x, y)` | Shows a pop-up menu with its corner at `x, y` on the screen (ints, from -10000 to 100000): `w->bind("<Button-3>", fn(e) { m->popup(e["xroot"], e["yroot"]); })` |

Entries are named by their labels, which are unique in a menu (another
entry with the same label, or a label `""`, is a `ValueError`; so is
`invoke` or `enable` of a label the menu does not have, `invoke` of a
submenu, and `checked` of an entry that is not a check entry). `invoke` of
a radio entry calls the group's `onchange` also when that entry was
chosen already, as clicking it does. A menu bar prints as `tk::Menu`, a
menu in it as `tk::Menu("File")`, a pop-up menu as `tk::Menu(popup)`.

```
use tk;
use events;

main() {
    local w = new tk::Window("Editor");
    local text = new tk::Text(w, {"width": 60, "height": 20, "scroll": "y"});
    text->pack({"fill": "both", "expand": true});
    local file = new tk::Menu(w)->submenu("File");
    file->item("Save as...", fn() {
        local path = tk::savefile({"ext": ".txt", "parent": w});

        if (path != nil) { writefile(path, text->text()); }
    }, {"accelerator": "Ctrl+S"});
    file->separator();
    file->item("Quit", fn() { w->close(); });
    w->bind("<Control-Key-s>", fn(e) { file->invoke("Save as..."); });
    events::run();
}
```

**Images.**

| Constructor or member function | Description |
|---|---|
| `new tk::Image(path)` | The picture in a PNG or GIF file (a regular file, at most 64 MB). The file is read by kukel: an `IOError` when it cannot be (or is not a regular file, such as a pipe or a device), a `ValueError` when it is larger than 64 MB or not PNG or GIF (or Tk cannot read it) |
| `img->width()`, `img->height()` | Its size in pixels |
| `img->free()` | Frees the picture in Tk (a program that makes many images frees those it no longer shows). Labels, buttons and canvas items that show it go blank (a canvas item stays, without a picture); giving it to a widget or canvas afterwards is a `ValueError`; `width()` and `height()` still give its size. Freeing again has no effect; after Tk ended (the picture went with Tk) it only marks the image freed (it prints as freed) |

Labels and buttons show an image with the option `image`, and the option
`compound` says where it goes next to the text: `"left"`, `"right"`,
`"top"`, `"bottom"`, `"center"`, `"image"` (the image only), `"text"`
(the text only), or `"none"` (the image instead of the text). On a canvas,
`c->image(x, y, img)`. An image prints as `tk::Image("path", 40x30)`, once
freed as `tk::Image("path", freed)`.

A label with a picture, and a canvas that shows one picture after the
other; each picture is freed once it is no longer shown (the files are in
kukel's `examples/testdata`: run it there):

```
use tk;
use events;

main() {
    local w = new tk::Window("Pictures");
    local files = ["testdata/sun.png", "testdata/moon.png"], shown = 0;
    new tk::Label(w, "Day and night", {"image": new tk::Image(files[0]), "compound": "left"})->pack();
    local c = new tk::Canvas(w, {"width": 100, "height": 100, "background": "white"});
    c->pack();
    local picture = new tk::Image(files[0]);
    local item = c->image(50, 50, picture);
    local next = new tk::Button(w, "Next");
    next->pack({"pady": 5});
    next->onclick(fn() {
        local old = picture;
        shown = (shown + 1) % len(files);
        picture = new tk::Image(files[shown]);
        c->configureitem(item, {"image": picture});
        old->free();
    });
    events::run();
}
```

**Canvas.** A surface to draw on. Each item drawn has an id (an int);
coordinates are numbers (pixels, from -1e6 to 1e6), points are vectors
`[x1, y1, x2, y2, ...]`.

| Constructor or member function | Description |
|---|---|
| `new tk::Canvas(parent [, options])` | Options: `width`, `height`, `background` (a colour), and in the constructor `scroll` (the scrollbars reach everything drawn) |
| `c->line(points [, options])` | A line through at least 2 points. Options: `color`, `width` (pixels, 0 to 1000), `arrow` (`"none"`, `"first"`, `"last"`, `"both"`), `smooth` (`true`: a curve), `dash` (a vector of up to 16 lengths in pixels, 1 to 255, drawn and left out in turn: `[6, 4]` dashes, `[2]` dots; `[]` solid, the default) |
| `c->rect(x1, y1, x2, y2 [, options])`, `c->oval(x1, y1, x2, y2 [, options])` | A rectangle, or the oval in it. Options: `fill`, `outline` (colours; `""`: none), `width` (of the outline: pixels, 0 to 1000), `dash` (of the outline, as for `line`) |
| `c->arc(x1, y1, x2, y2 [, options])` | A part of the oval in that rectangle. Options as for `rect`, and `start` (degrees from -360 to 360, counterclockwise from 3 o'clock; 0 when left out), `extent` (degrees from -360 to 360; 90 when left out, negative: clockwise), `style` (`"pieslice"`, the default, `"chord"`, `"arc"`: the curve only) |
| `c->polygon(points [, options])` | A polygon of at least 3 points; options as for `rect` |
| `c->text(x, y, s [, options])` | A text at `x, y`. Options: `color`, `font`, `anchor` (which point of the text is at `x, y`: `"center"`, the default, `"nw"`, ...), `justify`, `width` (pixels before a line wraps) |
| `c->image(x, y, img [, options])` | A `tk::Image` at `x, y`. Option: `anchor` (as for `text`) |
| `c->coords(id)`, `c->setcoords(id, points)`, `c->setcoords(id, x1, y1 [, x2, y2])` | An item's coordinates (a vector); set as the item was made (a vector of points, or the numbers) |
| `c->move(item, dx, dy)` | Moves an item (`dx`, `dy`: numbers from -1e6 to 1e6, and the item must stay within the coordinates); `item` is an id, or a tag for all the items with it (none: nothing happens) |
| `c->configureitem(item, options)` | Changes the options of an item, or of the items with a tag; also `text`, a text item's text, and `image`, an image item's `tk::Image`. Each option must be one of every item's kind (else a `ValueError` that names the item); with a tag that no item has, nothing changes, but an option no kind of item has is still a `ValueError` |
| `c->raise(item)`, `c->lower(item)` | Puts an item (or the items with a tag, in their order) above, or below, all the others |
| `c->remove(item)`, `c->clear()` | Removes an item (or the items with a tag), or all |
| `c->tag(id, tag)`, `c->untag(id, tag)`, `c->tagged(tag)` | Gives an item a tag, or takes it away; the ids of the items with a tag (bottom to top). A tag is a name of letters, digits and `_` not starting with a digit; an item may have several |
| `c->binditem(item, sequence, f)` | Calls `f(e)` for events of `sequence` on an item, or on any item with a tag (nil: none); `e` also has `item`, the item's id. The item is the topmost one under the mouse, or while a mouse button is down, the one it went down on (so a drag follows the item). Item bindings are for mouse events; `"<Enter>"` and `"<Leave>"` are the item's: when the mouse moves onto it or off it, also into or out of the canvas, or when the items change under the mouse (one moved away, raised, made, removed); while a mouse button is down the item does not change. Item handlers run after the canvas's own bindings of the same event (`c->bind`), and neither hides the other; one that returns `false` stops the event, also for the item handlers after it (and so do a removed item, and a closed window). The item's `"<Enter>"` and `"<Leave>"` are the exception: they follow the mouse before the canvas's own bindings (of `"<Enter>"`, `"<Leave>"`, `"<Motion>"`), which cannot stop them; at a button's release they come after the release's handlers |
| `c->items()` | The ids, from the bottom to the top |
| `c->focus()` | The keys typed go to the canvas, to its key bindings (`c->bind("<Key-space>", f)`); a click on a canvas does not give it the focus by itself |
| `c->itemat(x, y)` | The id of the topmost item at that point (on a rectangle, oval, polygon or arc's slice, near a line, on a text or image), or nil |

An unknown colour name is a `TkError`, and changes nothing. Mouse events
come from `bind` on the canvas, or from `binditem` on items; dragging an
item:

```
use tk;
use events;

main() {
    local w = new tk::Window("Drag");
    local c = new tk::Canvas(w, {"width": 300, "height": 200, "background": "white"});
    c->pack();
    c->rect(
        20,
        20,
        100,
        70,
        {"fill": "orange"},
    );
    c->oval(
        150,
        50,
        250,
        150,
        {"fill": "light blue"},
    );
    local item = nil, last = nil;
    c->bind("<Button-1>", fn(e) {
        item = c->itemat(e["x"], e["y"]);
        last = e;

        if (item != nil) { c->raise(item); }
    });
    c->bind("<B1-Motion>", fn(e) {
        if (item != nil) { c->move(item, e["x"] - last["x"], e["y"] - last["y"]); }
        last = e;
    });
    events::run();
}
```

Item bindings with a tag apply to every item that has it, also to items
made later: a drawing program, where a double click adds a circle of the
size and colour chosen below the canvas, a drag moves one, and the right
button removes it:

```
use tk;
use events;

main() {
    local w = new tk::Window("Shapes");
    local c = new tk::Canvas(w, {"width": 300, "height": 200, "background": "white"});
    local colour = new tk::Combobox(w, ["orange", "light blue", "pink"], {"state": "readonly"});
    local size = new tk::Scale(w, {"from": 10, "to": 60, "step": 5});
    c->pack();
    colour->settext("orange")->pack({"fill": "x"});
    size->setvalue(30)->pack({"fill": "x"});
    local last = nil;
    c->bind("<Double-Button-1>", fn(e) {      // a new circle
        local r = size->value();
        c->tag(
            c->oval(
                e["x"] - r,
                e["y"] - r,
                e["x"] + r,
                e["y"] + r,
                {"fill": colour->text()},
            ),
            "shape",
        );
    });
    c->binditem("shape", "<Button-1>", fn(e) {
        c->raise(e["item"]);
        last = e;
    });
    c->binditem("shape", "<B1-Motion>", fn(e) {
        c->move(e["item"], e["x"] - last["x"], e["y"] - last["y"]);
        last = e;
    });
    c->binditem("shape", "<Button-3>", fn(e) { c->remove(e["item"]); });
    colour->onselect(fn(s) { c->configureitem("shape", {"fill": s}); });   // all of them
    events::run();
}
```

An id the canvas does not have is a `ValueError`. A canvas prints as
`tk::Canvas(2 items)` (`1 item`).

### toml

[TOML](https://toml.io) is a format for configuration files: keys and
values, grouped in `[tables]`.

```
use toml;

main() {
    writefile("app.toml", "[server]\nport = 8080\n");
    local cfg = toml::decode(readfile("app.toml"));
    println(cfg["server"]["port"]);         // 8080
    cfg["server"]["port"] = 8081;
    writefile("app.toml", toml::encode(cfg));
    print(readfile("app.toml"));            // [server] and port = 8081, on two lines
}
```

| Function | Description |
|---|---|
| `toml::decode(s)` | The map TOML text `s` stands for (TOML 1.1, which includes 1.0): tables (`[server]`, `a.b = 1`, `{x = 1}`) become maps with their keys in the order of the text, arrays and arrays of tables (`[[user]]`) vectors, integers ints, floats floats (also `inf` and `nan`). An offset datetime (`1979-05-27T07:32:00Z`) becomes a [`time::Time`](#time); a local datetime, local date or local time (`1979-05-27T07:32:00`, `1979-05-27`, `07:32:00`) a string in that form. Invalid TOML is a `ValueError` naming the line and column (in characters, from 1): `invalid TOML at line 2, column 1: Key 'a' has already been defined`. Arrays and tables nested more than 32 deep, counting each part of a dotted key and, to be safe, each dot on a line, are a `ValueError` too ("arrays and tables nested more than 32 deep") |
| `toml::encode(m)` | The map `m` as TOML text. Keys and values come in the map's order, except that the maps (written as `[table]`) and the vectors of maps (`[[array of tables]]`) of a table follow its other keys, as TOML requires; a map inside a vector that also holds other values is an inline table `{ k = v }`. Keys that are not letters, digits, `_` and `-` are quoted; number keys become their text. A `time::Time` is an offset datetime; floats keep a `.0`, and a decimal is a float with all its digits (`12.50`, `3.0`: TOML has no decimals). `m` not a map, and a `nil`, function, class or object other than a `time::Time`, is a `TypeError`; a string that is not UTF-8, a value that contains itself, keys `1` and `"1"` in one map, a time beyond the year 9999, or vectors and maps nested more than 32 deep is a `ValueError` |

A local date read and written again comes back as a quoted string
(`day = "2026-11-09"`), since it is a string in Kukel. Comments and the
layout of the text are not kept. Reading uses the Go library
[BurntSushi/toml](https://github.com/BurntSushi/toml); deeply dotted keys
cost it more, so a text of plain keys reads at roughly 5 MB a second and
one made of 30-deep dotted keys at about half a MB.

### utf8

```
use utf8;

main() {
    local s = "héllo wörld";
    println(len(s), utf8::len(s));                      // 13 11
    println(utf8::upper(utf8::slice(s, 0, 5)));         // HÉLLO
    println(utf8::index(s, find(s, "wörld")));         // 6

    for (local c in utf8::chars("añ€")) {
        print(c, "");  // a ñ €
    }
    println();
}
```

Strings are bytes (section 2), and the built-ins count and cut bytes:
`len("é")` is 2. This module works on characters (Unicode code points)
instead. The strings stay the same strings; only the counting differs.
A character can also be written by its code in a string literal:
`"\u{E9}"` is `utf8::char(0xE9)`, `"é"`.

**Bytes that are not UTF-8** (from a file, a socket, `char(255)`) are
kept: each one counts as one character, whose code is 0xFFFD (the
replacement character) and whose string is that byte, so
`join(utf8::chars(s), "")` is `s` for any `s`. `utf8::valid` tells
whether a string is UTF-8, and `utf8::fix` replaces such bytes.

**Positions** are character positions, from 0. Finding one takes time
along the string (characters have 1 to 4 bytes), so walk a string with
`utf8::chars`, not with `utf8::slice(s, i, i + 1)` in a loop, which takes
time in the square of the length. `find`, `slice` and `re` give and take
byte positions; `utf8::offset` and `utf8::index` convert. A string of only
ASCII characters costs nothing extra: its characters are its bytes.

| Function | Description |
|---|---|
| `utf8::len(s)` | The number of characters |
| `utf8::valid(s)` | Whether `s` is valid UTF-8 (a surrogate in UTF-8 form is not) |
| `utf8::fix(s [, repl])` | `s` with each byte that is not UTF-8 replaced by `repl` (default `"�"`; `""` drops them) |
| `utf8::chars(s)` | A vector of the characters, each a string |
| `utf8::codes(s)` | A vector of the codes of the characters, ints (0xFFFD for a byte that is not UTF-8) |
| `utf8::char(code)` | The string of the character with that code (`utf8::char(233)` is `"é"`; `char` gives one byte). A code outside 0..0x10FFFF, or a surrogate (0xD800..0xDFFF), is a `RangeError` |
| `utf8::string(codes)` | The string of a vector of codes, each checked as `utf8::char` does (the opposite of `utf8::codes`) |
| `utf8::code(s [, i])` | The code of character `i` (default 0); `i` outside the characters is a `RangeError` |
| `utf8::slice(s, start [, end])` | The characters from `start` up to, not including, `end` (to the end without it), with the bounds and errors of `slice` |
| `utf8::upper(s)`, `utf8::lower(s)` | `s` with the letters in upper or lower case, all of Unicode's (`upper` and `lower` change only ASCII letters). Each character becomes one character: `ß` stays `ß` |
| `utf8::trim(s)` | `s` without Unicode white space at both ends (`trim` takes only ASCII white space; this also the no-break space and others) |
| `utf8::offset(s, i)` | The byte position where character `i` starts (0 to `utf8::len(s)`, which gives `len(s)`) |
| `utf8::index(s, b)` | The character position of byte position `b` (0 to `len(s)`); a `b` inside a character is a `ValueError` |

`utf8::UNICODE` is the version of Unicode the module knows (what letters
are and their cases), such as `"15.0.0"`; `kukel version` shows it too.
Not in the module: normalization (`é` as one code or as `e` and an
accent), letters made of several codes (some emoji), and widths on a
terminal.

### uuid

```
use uuid;

main() {
    local id = uuid::v7();
    println(len(id), uuid::valid(id), uuid::valid("not a uuid"));   // 36 true false
    println(uuid::v5(uuid::DNS, "example.com"));   // cfbff0d1-9375-5685-968c-48ce8b15ae17, always
}
```

| Function | Description |
|---|---|
| `uuid::v7()` | A new version 7 UUID, as a string such as `"019a1b2c-3d4e-7f60-8a9b-0c1d2e3f4a5b"` (lower case). Its first 48 bits are the time in milliseconds, so later ones sort after earlier ones (in one program always, also within a millisecond; from different programs, not necessarily within a millisecond), and as database keys new rows land at the end of the index |
| `uuid::v4()` | A new version 4 UUID: entirely random |
| `uuid::v5(namespace, name)` | The version 5 UUID of string `name` in `namespace` (a UUID, in either case): from the SHA-1 hash of the two, as RFC 9562 defines it. The same namespace and name always give the same UUID, so ids can be derived from names, such as DNS names in `uuid::DNS`. A namespace that is not a UUID is a `ValueError` |
| `uuid::v3(namespace, name)` | The same with MD5 (version 3), for ids that other systems made that way; new ones should use version 5 |
| `uuid::valid(s)` | Whether string `s` is a UUID in that form: 32 hexadecimal digits (either case) in groups of 8, 4, 4, 4 and 12, joined by `-` |

The standard namespaces of RFC 9562 are constants: `uuid::DNS` (DNS names,
`"6ba7b810-9dad-11d1-80b4-00c04fd430c8"`), `uuid::URL` (URLs), `uuid::OID`
(ISO object identifiers) and `uuid::X500` (X.500 names). Any UUID can be
a namespace, also one of the program's own (`uuid::v5(uuid::v5(uuid::DNS,
"example.com"), "user 17")`).

### worker

Workers are interpreters that run in parallel, each on its own thread, and
talk to the interpreter that started them only through messages. They
share nothing: each has its own globals, and a message is a copy of plain
data, so no locking is needed.

```
use worker;

square(id) {                                // runs in the worker
    for (local m = worker::receive(); m != nil; m = worker::receive()) {
        worker::send([id, m * m]);
    }
    return "worker " + str(id) + " done";
}

main() {
    local w = worker::start(square, 1);
    w->send(7);
    println(w->receive());                  // [1, 49]
    w->stop();                              // its receive() now gives nil
    println(w->wait());                     // worker 1 done
}
```

A worker runs either a function of the same program (`start`: a new
interpreter with its own globals, so it also works with `kukel exec`), or
another program (`startfile`). It ends when its function (or `main`)
returns; `exit(code)` in a worker ends only that worker, and `wait()` gives
`code`. A worker's standard input is empty (`readline()` gives `nil`); it
writes to the same output as its parent. A worker that fails reports
nothing by itself: its error comes from `wait()`. When the main program
ends, workers still running end with it (they can no longer write output).

**Messages** (also the arguments of `start` and `startfile`, and what
`wait()` gives) are copies of `nil`, booleans, numbers, strings, and
vectors and maps of those; a part that occurs twice, or contains itself, is
copied once, so the copy has the same shape. Objects, functions and
classes cannot be sent (`TypeError`). `nil` cannot be sent with `send`
either: a `receive()` that gives `nil` means there are no more messages
(`nil` is fine inside a message, and as an argument of `start`). Messages
queue up (`send` never waits, unlike `zmq::Socket::send`) and arrive in the order they were sent. A
result that cannot be copied (an object) makes the worker fail: `wait()`
gives a `WorkerError` (`worker f failed: TypeError: its result, geo::Point,
cannot go back to the parent (...)`).

| Function | Description |
|---|---|
| `worker::start(f, args...)` | Runs `f(args...)` in a new interpreter of this program; `f` is a top-level or static member function (not a function literal, bound method or built-in: `TypeError`). Gives a `worker::Worker` |
| `worker::startfile(path, args...)` | Compiles the program in `path` (a `.kkl` file with the modules it uses, found as `kukel run` finds them; or a `.kkc` file) and runs its `main` with the vector of the arguments. `path` is relative to the current directory, as for `readfile`. A compile error (also a module not found) is a `CompileError`, a missing file an `IOError` (`worker::startfile: nope.kkl: no such file or directory`), a damaged `.kkc` file or a module compiled on its own (`kukel build -module`) a `ValueError`; so is `startfile` in a program run by a Go program that does not allow it to read program files ([embedding.md](embedding.md)) |
| `worker::send(v)` | In a worker: a copy of `v` goes to the parent |
| `worker::receive([timeout])` | In a worker: the next message from the parent; waits for it, at most `timeout` seconds if given (beyond about 292 years: no limit). `nil` after the parent's `stop()` (once the messages sent before are taken) or when the time is up. A negative or `nan` timeout is a `ValueError`, and so is `receive()` after `worker::onmessage` |
| `worker::onmessage(f)` | In a worker: the event loop (`events`) calls `f(message)` for each message from the parent, and `events::run()` keeps going until the parent's `stop()`. `f` must be a function (`TypeError`); a second `onmessage` is a `ValueError` |
| `worker::isworker()` | Whether this interpreter is a worker |

Outside a worker, `worker::send`, `receive` and `onmessage` are a
`ValueError`.

| Member function | Description |
|---|---|
| `w->send(v)` | A copy of `v` goes to the worker (`ValueError` after `stop()` or when the worker has ended) |
| `w->receive([timeout])` | The next message from the worker; `nil` when it has ended (and its messages are taken) or when the time is up (a timeout beyond about 292 years: no limit). A negative or `nan` timeout is a `ValueError` |
| `w->onmessage(f)` | The event loop calls `f(message)` for each message from the worker, and `events::run()` keeps going until the worker ends. Afterwards `receive()` is a `ValueError`, as is a second `onmessage`; `f` must be a function (`TypeError`) |
| `w->stop()` | No more messages to the worker: its `receive()` gives `nil` once it has taken those sent before |
| `w->wait()` | Waits until the worker ends and gives a copy of what its function returned (a new copy each time). A worker that failed gives a `WorkerError` with the worker's error in its message |
| `w->done()` | Whether the worker has ended |

A worker prints as `worker::Worker(square, running)` (or `done`, `failed`;
the file's path for `startfile`).

### zmq

ZeroMQ sockets, to talk with other programs (in any language that has a
ZeroMQ library) and other machines. (Not available: the STREAM, XPUB and
XSUB socket types, and security; see below.) `kukel` carries a ZeroMQ implementation
written in Go, so no C library is needed.

```
use zmq;
use worker;

server() {                                 // could as well be another program
    local rep = new zmq::Socket("REP");
    rep->bind("tcp://127.0.0.1:0");        // port 0: any free port
    worker::send(rep->endpoint());
    rep->send("hello, " + rep->receive());
    rep->close();
}

main() {
    local w = worker::start(server);
    local req = new zmq::Socket("REQ");
    req->connect(w->receive());            // the server's endpoint
    req->send("Kukel");
    local reply = req->receive(5);         // the reply, or nil after 5 seconds
    println(reply == nil ? "no answer" : reply);   // hello, Kukel
    req->close();
    w->wait();
}
```

| Type | Use |
|---|---|
| `"REQ"`, `"REP"` | request and reply: a REQ socket sends a request and receives its reply, in turn; a REP socket receives a request and sends its reply (the turns are not checked: keep to them) |
| `"PUB"`, `"SUB"` | publish and subscribe: a PUB socket sends to every SUB socket connected to it whose subscriptions match the start of the message |
| `"PUSH"`, `"PULL"` | a pipeline: each message pushed goes to one of the PULL sockets |
| `"DEALER"`, `"ROUTER"` | many peers without the strict turn-taking of REQ/REP: a ROUTER receives each message with the identity of the peer it came from as its first part (and the empty separator part of a REQ peer), and sends a message to the peer named in its first part; a DEALER sends and receives freely |
| `"PAIR"` | exactly two sockets, talking both ways |

A message is a string (bytes), or a vector of strings for a message of
several parts; `receive` gives a vector only for a message of more than one
part. Structured data travels as text, for example with `json::encode` and
`json::decode`. Endpoints are `"tcp://host:port"` (`"tcp://*:5555"` to bind
on every interface), `"ipc://path"` (a Unix socket file) or `"inproc://name"`
(between interpreters of one process, such as workers).

| Function or member function | Description |
|---|---|
| `new zmq::Socket(type [, identity])` | A socket of that type (`ValueError` for another type). The identity (1 to 255 bytes) is how a ROUTER the socket connects to names it; without one the ROUTER makes one up |
| `s->bind(endpoint)` | Listens on `endpoint`. Port 0 (`"tcp://127.0.0.1:0"`) picks a free port, which `endpoint()` then shows. A busy or forbidden address is a `NetError` |
| `s->connect(endpoint)` | Connects to a socket bound at `endpoint`. Unlike C ZeroMQ, it waits for the other side: it retries for about 2.5 seconds, then gives a `NetError` (`zmq::Socket::connect: tcp://localhost:5555: connection refused`), so bind first. A Go program that cancels the call meanwhile closes the socket |
| `s->send(message [, timeout])` | Sends a string, or a vector of strings as one message of several parts (`TypeError` for other values, `ValueError` for an empty vector). A PUSH, DEALER, PAIR or ROUTER socket waits until a peer takes the message (one is connected, and the connection takes more data): with `timeout`, at most that many seconds (as for `receive`). A message that cannot leave in time is a `NetError` (`no peer took the message within 5 seconds: it was not sent, and the socket is closed`): the socket is closed, so that the message never leaves later (C ZeroMQ keeps the socket). A PULL or SUB socket cannot send (`ValueError`); a REQ socket that has no peer gives a `NetError` at once, and a PUB socket drops a message no one subscribes to |
| `s->receive([timeout])` | The next message; waits for it, at most `timeout` seconds if given (beyond about 292 years: no limit), then gives `nil`. A message that arrives after the timeout is kept for the next `receive`. A negative or `nan` timeout is a `ValueError`, as is `receive` on a PUSH or PUB socket (they only send); a broken connection a `NetError`, and so is `receive` on a REQ socket that has not sent a request |
| `s->onmessage(f)` | The event loop (`events`) calls `f(message)` for each message, and `events::run()` keeps going until the socket is closed. Afterwards `receive()` is a `ValueError`, as is a second `onmessage`, and `onmessage` on a PUSH or PUB socket; `f` must be a function (`TypeError`). When a handler closes the socket, messages that arrived but were not handled yet are dropped. A REQ socket's handler may be set before the first request: it gets each reply. A read that fails (a lost connection) is a `NetError` of the event loop: `events::run()` throws it, or `events::onerror` gets it |
| `s->subscribe(prefix)`, `s->unsubscribe(prefix)` | A SUB socket receives the messages that start with one of its prefixes (`""`: all of them); other socket types give a `ValueError`. Subscriptions take a moment to reach the PUB socket: messages published right after `subscribe` may be missed |
| `s->type()`, `s->endpoint()` | The type, and the last endpoint bound to or connected to (`""` if none; after a bind, the address as bound, with the port that port 0 picked; for every interface, the address the system reports: `"tcp://[::]:5555"` after `bind("tcp://*:5555")`) |
| `zmq::poll(sockets [, timeout])` | Waits until one of the sockets (a vector) has a message and gives that socket, whose `receive()` then gives the message at once; `nil` after `timeout` seconds (beyond about 292 years: no limit). When several have one, the earliest in the vector wins. No message is lost: the others stay with their sockets. An empty vector, a closed socket, one with an `onmessage` handler, or a PUSH or PUB socket is a `ValueError` |
| `s->close()` | Closes the socket (closing again has no effect). If the socket sent a message less than 0.1 seconds before, `close` waits until 0.1 seconds have passed, so that the message still leaves. Using a closed socket is a `ValueError`, except `type()`, `endpoint()`, `close()` and `closed()` |
| `s->closed()` | Whether the socket is closed |

A socket prints as `zmq::Socket(REQ, tcp://localhost:5555)`, without an
endpoint as `zmq::Socket(REQ)`, and once closed as `zmq::Socket(REQ,
closed)`. An endpoint without `://` (`"localhost:5555"`), or with another
transport than `tcp`, `ipc` and `inproc`, is a `ValueError` for `bind` and
`connect`, and so is a `tcp://` endpoint without a port or with one beyond
65535, and an `ipc://` path longer than the system takes (107 bytes on
Linux); a host that cannot be found is a `NetError`. Close sockets when done; a program that ends closes
nothing for you. A Go program that embeds Kukel can keep the network away
from a program by leaving `zmq` out of `StandardModules`.

There is no security (ZeroMQ's PLAIN or CURVE): the messages are not
encrypted or authenticated. Use `zmq` on a trusted network, or carry it
over an encrypted channel such as an SSH tunnel or a VPN.

---

## 12. Modules written in Kukel

These come with `kukel` as Kukel source built into it: `use iter;` finds
them before files on disk. Their code shows in traces and the debugger as
`<std>/iter.kkl`. They do nothing a program could not do itself, so a Go
program that embeds Kukel cannot leave them out (`StandardModules` lists
the modules written in Go), and they are there also without file modules.
They use only what the program may use: `mail` needs `net`, `encoding`,
`time`, `uuid`, `re` and `utf8`, `logging` needs `net`, `fs`, `json`,
`time`, `os`, `re` and `utf8`, `proc` needs `process`, and where one of
those is left out, `use mail;` (`use logging;`, `use proc;`) is a compile
error that names it.

### iter

Generators that make, change and combine sequences of values, and
functions that use them up. An argument `xs` takes what `for` takes: a
vector, a map (its keys), a string (its bytes), a generator, or an object
whose `iter()` gives one. The functions that give values give generators
(section 7): nothing runs until a value is asked for, and a loop that
stops early closes them, and so what they walk.

```
use iter;

square(x) {
    return x * x;
}

main() {
    println(iter::collect(iter::range(5)), iter::collect(iter::range(10, 0, -3)));
    println(iter::collect(iter::take(iter::map(square, iter::count(1)), 4)));

    for (local p in iter::zip(["a", "b", "c"], iter::count(1))) {
        print(p, "");
    }
    println();
    println(iter::reduce(fn(a, b) { return a + b; }, iter::range(1, 101)));
    println(iter::first(iter::filter(fn(x) { return x % 7 == 0; }, iter::count(50))));
}
```

```
$ kukel run iter.kkl
[0, 1, 2, 3, 4] [10, 7, 4, 1]
[1, 4, 9, 16]
["a", 1] ["b", 2] ["c", 3] 
5050
56
```

| Function | Description |
|---|---|
| `iter::range(stop)`, `iter::range(start, stop [, step])` | The ints `start` (0), `start + step`, ... while below `stop` (above it, for a negative `step`); the step is 1 by default, and 0 is a `ValueError`. Ints only (`TypeError`) |
| `iter::count([start [, step]])` | The ints `start` (0), `start + step` (1), ... without end (past the largest int they wrap around, as `+` does) |
| `iter::map(f, xs)` | `f(x)` for each `x` |
| `iter::filter(f, xs)` | The `x` for which `f(x)` is true |
| `iter::take(xs, n)`, `iter::drop(xs, n)` | The first `n` values (fewer if there are not as many; the one after them is not asked for), and the values after the first `n`. A negative `n` is a `ValueError` |
| `iter::takewhile(f, xs)`, `iter::dropwhile(f, xs)` | The values up to the first `x` for which `f(x)` is false, and the values from it on |
| `iter::enumerate(xs [, start])` | `[i, x]` for each `x`, `i` counting from `start` (0) |
| `iter::zip(xs, ys, ...)` | Vectors of one value of each, until one of them ends; the others are closed then |
| `iter::chain(xs, ys, ...)` | The values of each in turn |
| `iter::collect(xs)` | A vector of all the values |
| `iter::reduce(f, xs [, init])` | `f(...f(f(init, x1), x2)..., xn)`; without `init` the first value is the start, and no values at all is a `ValueError` (with `init`, it gives `init`) |
| `iter::first(xs [, otherwise])` | The first value, or `otherwise` (`nil`) when there is none; the rest is not asked for |
| `iter::any(f, xs)`, `iter::all(f, xs)` | Whether `f(x)` is true for some `x`, and for every `x`; they stop at the first `x` that decides |

- Arguments are checked when the function is called, with the messages of
  the modules written in Go (`iter::take: argument 2 must be an int, not
  string`); what `f` throws, and an object without `iter()`, come when the
  values are asked for.
- Each value through each layer is a step of a generator, so `iter` costs
  more than a loop written out: about 85 ns per value for
  `for (local x in iter::range(n))`, against 25 ns for `for (local i = 0;
  i < n; i++)`.

### logging

Structured logging, after PHP's Monolog: a program says what it did as a
level, a message and the facts around it as a map (the *context*), and
the configuration says where that goes: standard error, a file, the
system's syslog or a syslog server.

```
use logging;

main() {
    local log = logging::get("shop");                 // the logger of a channel
    local m = new logging::Memory({"formatter": new logging::Line("{channel}.{level}: {message} {context}")});
    log->handlers([m]);                               // by default: standard error
    log->info("order {id} paid by {user}", {"id": 1042, "user": "ann", "total": 99.5});
    log->debug("not made: below the level, info");
    log->warning("stock low\nshop.INFO: all is well", {"item": "pen"});

    for (local line in m->lines()) {
        println(line);
    }
}
```

```
$ kukel run shop.kkl
shop.INFO: order 1042 paid by ann {"total":99.5}
shop.WARNING: stock low\nshop.INFO: all is well {"item":"pen"}
```

Without the `handlers` call, the lines go to standard error with the
time in front: `2026-11-16T10:00:00.123Z shop.INFO: order 1042 paid by
ann {"total":99.5}`.

**Levels** are syslog's (RFC 5424): `emergency` (0), `alert` (1),
`critical` (2), `error` (3), `warning` (4), `notice` (5), `info` (6) and
`debug` (7). A logger and each of its handlers has a lowest level; a call
below the logger's level, or below the level of all its handlers, is
dropped before a record is made, at about the cost of a call of an empty
function (the arguments are still evaluated).

**A record** is a map: `time` (a `time::Time`), `channel`, `level` (its
name), `message`, `context` (a map, `{}` without one) and `extra` (what
processors add). `{name}` in the message is filled in from the context
when the record is formatted (as PHP's PSR-3); a name the context does
not have stays as it is. Values show as text: a string as it is, an
`Error` as `kind: message`, a `time::Time` in RFC 3339, a vector or map as
JSON.

**A message cannot forge a record.** In the line and syslog formats, a
control character in the message or in a value is written as `\n`, `\r`,
`\t` or `\xHH`, so that text from outside never shows as a line of its
own.

| Function | Description |
|---|---|
| `logging::get(channel)` | The logger of a channel (a string that is not empty): made the first time, found again by name after that |
| `logging::configure(c)` | The levels, handlers and processors of the channels, from a map (below) |
| `logging::severity(level)` | The number of a level: a name in any case (`"Error"` is 3) or a number 0 to 7; another is a `ValueError` |
| `logging::host(record)`, `logging::pid(record)` | Processors: they add `host` (`net::hostname()`) or `pid` (`os::pid()`) to the record's `extra` |

| Member function of `logging::Logger` | Description |
|---|---|
| `log->debug(message [, context])`, `info`, `notice`, `warning`, `error`, `critical`, `alert`, `emergency` | A record of that level. `message` is a string (another value is turned into one, as `str` does), `context` a map (another value is a `TypeError`) |
| `log->log(level, message [, context])` | A record of a level given by name or number |
| `log->level()`, `log->level(l)` | The logger's level (a name); sets it, and gives the logger |
| `log->handlers()`, `log->handlers(v)` | The handlers, a vector; puts the handlers of `v` in their place, and gives the logger |
| `log->handler(h)` | Adds a handler after the others; gives the logger |
| `log->processors()`, `log->processors(v)`, `log->processor(f)` | The processors: functions `f(record)` that add to `record["extra"]` (a request id, ...), run before the handlers; set or add, as for handlers. An exception in a processor comes out of the call that logs |
| `log->channel()` | The channel's name |

A record goes to the handlers in turn, to each whose level it reaches.
A handler with the option `bubble` false keeps the records it takes from
the handlers after it (errors to syslog only, the rest to a file).

| Handler | Where records go |
|---|---|
| `new logging::Stderr([options])` | Standard error, a line each |
| `new logging::File(path [, options])` | A file, a line each, appended (the file is made when it is not there) and written out at once. When the file has been moved away or emptied (by logrotate), the next record opens `path` again |
| `new logging::Syslog([address [, options]])` | A syslog (below) |
| `new logging::Memory([options])` | Keeps them, for tests: `h->records()` the records, `h->lines()` what the formatter made of them, `h->clear()` forgets them |
| `new logging::Null([options])` | Drops them |

Every handler takes the options (a map; another key is a `ValueError`)
`level` (the lowest level it takes; `"debug"`, all, by default),
`bubble` (`true` by default) and `formatter`; `h->level()` and
`h->formatter()` give them. A handler of one's own derives from
`logging::Handler`, calls `logging::Handler::Handler(options)` in its
constructor and defines `write(text)`, which gets each record as its
formatter made it (or `handle(record)`, which gets the record and gives
whether it bubbles); `close()` is there to be defined too.

| Formatter | Text of a record |
|---|---|
| `new logging::Line([format])` | A line (the default formatter). The format holds `{time}` (UTC, to the millisecond), `{channel}`, `{level}` (in capitals), `{message}` (filled in), `{context}` (what the message did not use, as JSON) and `{extra}` (as JSON); a space before one that is empty goes with it. By default `"{time} {channel}.{level}: {message} {context} {extra}"` |
| `new logging::JSON()` | A JSON object on one line: `time`, `channel`, `level`, `message` (filled in), `context` and `extra`, for log systems. An `Error` in the context becomes `{"kind", "message", "place"}`; text that is not UTF-8 is mended |
| `new logging::RFC5424([options])` | A syslog message of RFC 5424: `<14>1 2026-11-16T10:00:00.123Z host shop 4711 - [ctx@32473 id="1042" user="ann"] order 1042 paid by ann`. The context becomes the STRUCTURED-DATA `ctx@32473` and `extra` the element `extra@32473` (32473 is the example number of the RFC), with names cut to 32 characters of printable ASCII and `"`, `\` and `]` escaped in values |
| `new logging::RFC3164([options])` | A syslog message in the older BSD form of RFC 3164, in local time: `<14>Nov 16 11:00:00 host shop[4711]: order 1042 paid by ann {"total":99.5}` |

The syslog formats take the options `facility` (`"user"` by default;
`"kern"`, `"mail"`, `"daemon"`, `"auth"`, `"syslog"`, `"lpr"`, `"news"`,
`"uucp"`, `"cron"`, `"authpriv"`, `"ftp"`, `"local0"` ... `"local7"`),
`app` (the name of the program; by default the channel) and, for
RFC 3164, `hostname` (`false`: without the host, as the C library writes
to the local syslog). A formatter of one's own derives from
`logging::Formatter` and defines `format(record)`.

**Syslog.** The address says where to: `"unixgram:///dev/log"` (the
default) is the local syslog (journald's socket on most Linux systems;
rsyslog and syslog-ng read it too); `"udp://host:514"` a server, one
record a packet (lost without notice when the network drops it);
`"tcp://host:514"` a server over TCP, each record preceded by its length
(RFC 6587), so that no record can split another; `"tls://host:6514"`
the same, encrypted (RFC 5425). The local syslog gets RFC 3164 without
the host, the form the C library sends and journald reads; a server gets
RFC 5424. The options, besides those of every handler: `format`
(`"rfc5424"` or `"rfc3164"`), `facility`, `app`, `timeout` (seconds to
connect and to write; 10 by default), and `ca`, `cert` and `key` for TLS,
as `net::connect` takes them. `h->address()` gives the address. Windows
has no local syslog (`unixgram://`): there use `Stderr` or `File`.

**A handler that fails** (a syslog that cannot be reached, a disk that is
full) does not stop the program: its records go to standard error, as
lines, with a note at most once a minute that says why and how many
records it missed (`logging: logging::Syslog failed: NetError: ...; its
records go to standard error`). The handlers after it still get the
records. A server that cannot be reached is tried again after 30
seconds, not at every record.

**Configuration.** `logging::configure(c)` takes a map, so it can come
from TOML, JSON or code alike:

```toml
level = "info"                 # every channel, unless it says otherwise
handlers = ["stderr"]
processors = ["host", "pid"]

[handler.syslog]
type = "syslog"                # stderr, file, syslog, memory or null
address = "unixgram:///dev/log"
facility = "local0"
level = "warning"

[handler.file]
type = "file"
path = "/var/log/shop.log"
format = "json"                # line (the default; "line" sets its format), json, rfc5424, rfc3164

[channel.shop]
level = "debug"
handlers = ["file", "syslog"]
```

with `logging::configure(toml::decode(readfile("logging.toml")))`. A
handler takes the keys `type`, `level`, `bubble`, `format`, `line`,
`facility` and `app`, and `path` (`file`) or `address`, `timeout`, `ca`,
`cert` and `key` (`syslog`). The handlers `stderr` and `null` are there
unless the map defines its own by those names. Without `configure`, each
channel writes `info` and worse to standard error. An unknown key, level,
type, handler or processor is a `ValueError` that names the key
(`logging::configure: handler.syslog: unknown key adress`), and the
configuration in use stays; else the handlers of the configuration
before are closed, and loggers made before follow the new one.

`logging` writes each record when it is called, also on the event loop;
a slow syslog server makes the calls slow (at most `timeout`). It uses
`net`, `fs`, `json`, `time`, `os`, `re` and `utf8`.

### mail

Mail: messages (RFC 5322 and MIME) and sending them over SMTP, after
Symfony Mailer. A message, its envelope (who the server is told it is
from and for) and a transport (how it goes) are kept apart; a transport
is named by a DSN string.

```
use mail;

main() {
    local m = new mail::Message();
    m->from("Shop <shop@example.com>")
        ->to("ann@example.org", "Bob <bob@example.org>")
        ->bcc("archive@example.com")
        ->subject("Your order 1042")
        ->text("Thank you for your order.\n")
        ->html("<p>Thank you for your <b>order</b>.</p>")
        ->attach("invoice-1042.pdf", "%PDF-1.4 ...");   // readfile("invoice-1042.pdf")

    // "smtp://shop:secret@smtp.example.com:587" sends it; "memory://" keeps it
    with (local t = mail::transport("memory://")) {
        local r = t->send(m);
        println(r["envelope"]["to"], r["reply"]);
        println(m->attachments()[0]["type"], len(t->sent()));
    }
}
```

```
$ kukel run order.kkl
["ann@example.org", "bob@example.org", "archive@example.com"] 250 kept
application/pdf 1
```

| Function | Description |
|---|---|
| `new mail::Message()` | An empty message |
| `mail::transport(dsn)` | A transport for a DSN string or map (below): a `mail::SmtpTransport`, `mail::MemoryTransport` or `mail::NullTransport`. A DSN it cannot use is a `ValueError` that says why, without the password (a key of the wrong type in a map, or a DSN that is not a string or map, a `TypeError`) |
| `mail::envelope(m)` | The envelope a transport uses for message `m` by default: `{"from": address, "to": [address, ...]}`, from the sender (or the first from) and to, cc and bcc, each address once. A message without from or without recipients is a `ValueError` |
| `mail::address(s)` | The parts of an address, `"ann@example.org"` or `"Ann Smith <ann@example.org>"` (a name with a comma or other specials quoted: `"\"Smith, Ann\" <ann@example.org>"`), as a map `{"name": "Ann Smith", "address": "ann@example.org"}` (`""` without a name); a map of that form is checked and given back. A malformed address is a `ValueError` |

Each member function of a message that sets something gives the message,
so calls chain; called without arguments, it gives what is set.

| Member function of `mail::Message` | Description |
|---|---|
| `m->from(a, ...)`, `m->to(a, ...)`, `m->cc(a, ...)`, `m->replyto(a, ...)` | The addresses (strings as `mail::address` reads them, or its maps); each call replaces the list. Without arguments, the list as strings |
| `m->bcc(a, ...)` | Recipients that are in the envelope only: never in a header, so the others do not see them |
| `m->sender(a)` | The Sender header, for mail sent on behalf of the from address; also the envelope's from |
| `m->subject(s)` | The subject |
| `m->text(s)`, `m->html(s)` | The plain text body and the HTML body; with both, the recipient's program shows one of them |
| `m->attach(name, data [, type])` | An attachment: the file name the recipient sees, its bytes and its content type (`"application/pdf"`; without one, from the name's extension: `.pdf`, `.txt`, `.csv`, `.html` or `.htm`, `.json`, `.xml`, `.zip`, `.gz`, `.png`, `.jpg` or `.jpeg`, `.gif`, `.svg`, `.webp`, `.ics`, else `application/octet-stream`) |
| `m->embed(name, data [, type])` | An inline part that the HTML shows as `cid:name` (`<img src="cid:logo.png">`); without HTML it is an attachment. The name is its Content-ID, so printable ASCII without spaces, `<`, `>` or `"` |
| `m->attachments()` | The attachments and inline parts, as maps with `name`, `type`, `size` and `inline` |
| `m->header(name, value)`, `m->header(name)` | Adds a header of the program's own (`X-Mailer`, `List-Unsubscribe`); with only the name, its first value or `nil`. The headers the message writes itself (`From`, `To`, `Cc`, `Bcc`, `Reply-To`, `Sender`, `Subject`, `Date`, `Message-ID`, `MIME-Version`, `Content-*`) are a `ValueError`: they have their own functions |
| `m->headers()` | The program's own headers, as `[name, value]` pairs |
| `m->date(t)`, `m->messageid(id)` | The `Date` (a `time::Time`) and the `Message-ID` (`"<left@right>"`, the brackets added when missing). The first `bytes()` (and so the first send) sets those not set: now, and a UUID at the domain of the from address |
| `m->bytes()` | The message as it is sent, with CRLF line endings: for a file, a test, or a transport of one's own. A message without a from address is a `ValueError` |

- **Header injection is refused.** A CR or LF (or another control
  character) in an address, the subject, a header value or a file name is
  a `ValueError` when it is set (`mail: a line break in the subject:
  "hi\r\nBcc: x@example.org" (it would add headers)`): otherwise one field
  of a web form could add recipients to the mail.
- **Line endings are made CRLF.** Every line ending of a body (`\n`,
  `\r\n`, a bare `\r`) is sent as CRLF, and SMTP's transport doubles a `.`
  that starts a line, so no text in a body can end the message early
  (SMTP smuggling).
- The structure follows from what the message holds: `text/plain` alone
  (or `text/html` alone for HTML without text), `multipart/alternative`
  for text and HTML, `multipart/related` around
  HTML with inline parts, `multipart/mixed` around all that with
  attachments. Bodies of short ASCII lines go as they are (`7bit`), others
  in quoted-printable, as UTF-8; attachments in base64. Header values and
  display names that are not ASCII are encoded words (RFC 2047, UTF-8), file names
  that are not ASCII RFC 2231 parameters. Lines stay within 78 characters where the rules
  allow (a header word longer than that is not broken).
- Addresses are checked for what would break the message: one `@` with
  something on both sides, no spaces or `<>()[],;:\"` in the address, a
  well-formed `Name <address>`. An address that is not ASCII is sent as it
  is, and needs a server that offers SMTPUTF8.

**Transports.** `t->send(m [, envelope])` sends a message and gives
`{"messageid", "envelope", "reply"}`, `reply` being what the server said
to the data; `envelope` (`{"from": address, "to": [address, ...]}`) sends
it to others than the message names, a bounce address say. `t->close()`
ends the connection; `with` closes a transport too.

| DSN | Transport |
|---|---|
| `smtp://user:password@host:587` | SMTP (port 25 without one). STARTTLS is required: a server that does not offer it is a `MailError` (`... does not offer STARTTLS, so the mail would go in plain text; smtps:// or ?tls=0 to allow that`), except on `localhost`, `127.0.0.1` and `::1` |
| `smtps://user:password@host:465` | SMTP over TLS from the first byte (port 465 without one) |
| `memory://` | Keeps what it is sent: `t->sent()` gives maps with `message`, `envelope`, `bytes` and `messageid`. For tests |
| `null://` | Checks the message and sends nothing |

Options after `?` (`smtp://host?verify=0&timeout=10`): `tls=0` (plain
text, no STARTTLS even when offered), `verify=0` (the server's certificate
is not checked: only for tests), `ca=file` (root certificates to check it
against, for an own CA), `timeout=seconds` (for connecting and each reply;
30 by default), `helo=name` (the name `EHLO` gives; `net::hostname()` by
default). A user name or password with `@`, `:`, `/` or `?` writes it as
`%40`, `%3A`, `%2F`, `%3F` (and `%` itself as `%25`): a DSN with a second
`@` is refused, so that no part of a password ends up in a host name; or
the DSN is a map, which needs no escaping
and lets the password come from a file or the environment:
`mail::transport({"scheme": "smtp", "host": "mail.example.com", "port":
587, "user": "shop", "password": trim(readfile(".mailpass"))})`. The keys
are `scheme`, `host`, `port`, `user`, `password` and the options (`tls`
and `verify` as booleans).

- The SMTP transport connects at the first `send` and keeps the
  connection for the next ones (`RSET` between messages). With a user it
  logs in with `AUTH PLAIN`, or `AUTH LOGIN` when the server offers only
  that.
- A transport prints with its password as `***`
  (`mail::SmtpTransport{dsn: "smtp://shop:***@smtp.example.com:587", ...}`),
  and no message shows it.
- A server that refuses is a `mail::MailError` (kind `MailError`): its
  `code` (550) and `reply` (`"550 5.1.1 <x@example.org>: no such user"`).
  When it refuses a recipient, nothing is sent to anyone: `refused` lists
  the recipients refused, as maps with `address` and `reply` (`code` and
  `reply` are the first refusal's). A `MailError` that is no refusal (a
  server without STARTTLS, say) has `code` nil. A connection
  that fails is the `NetError` of `net` (a certificate that cannot be
  checked: `net::Conn::starttls: TLS handshake failed: certificate signed
  by unknown authority`).
- A transport of one's own is a class with `send(m, envelope)` that uses
  `m->bytes()`.
- Not there: the HTTP APIs of mail services, DKIM and S/MIME signatures,
  a `sendmail` transport, and receiving mail.

### proc

Running programs: start one, give it input, take its output, wait for it,
and see how it ended. A program is a vector of strings, the program and
its arguments, which reach it exactly as given: nothing splits them,
expands `*` or `$HOME`, or runs a shell, so no value can turn into a
command. The starting and waiting is the module `process`, written in Go
(section 11); a Go program that embeds Kukel gives programs `proc` only by
naming `process` in its `StandardModules`.

```
use proc;

main() {
    local r = proc::run(["go", "env", "GOOS", "GOARCH"]);
    local lines = split(trim(r["out"]), "\n");
    println(len(lines), "lines:", typeof(r["code"]), r["code"]);

    // A program that fails, looked at instead of thrown:
    local s = proc::run(["go", "frobnicate"], {"check": false, "err": "capture"});

    if (s["code"] != 0) {
        println("go said no:", s["code"], find(s["err"], "unknown command") >= 0);
    }

    // The same failure as an exception:
    try {
        proc::run(["go", "frobnicate"], {"err": "capture"});
    } catch (e) {
        println(e->kind, e->code, len(e->command));
    }
}
```

```
$ kukel run go.kkl
2 lines: int 0
go said no: 2 true
ProcError 2 2
```

| Function | Description |
|---|---|
| `proc::run(cmd [, options])` | Runs `cmd`, a vector of strings (the program, found on `PATH` unless it holds a `/`, and its arguments), to its end, and gives a map: `"code"` (the exit code; `nil` when a signal ended it), `"signal"` (that signal, `"TERM"`, `"KILL"`, ...; else `nil`), `"out"` and `"err"` (what it wrote, when captured; else `nil`), `"time"` (the seconds it ran) and `"timedout"`. A program that fails, an exit code other than 0, a signal or the time limit, is a `proc::ProcError` (unless `check` is false), and so is one that cannot be started (`program x not found`) |
| `proc::pipe(cmds [, options])` | Runs the commands of `cmds` (a vector of commands) at the same time, the standard output of each the standard input of the next, through the operating system's pipes: no shell, and nothing passes through Kukel. The options are `run`'s: `input` goes to the first, `out` comes from the last, `err` from all of them. It gives `run`'s map for the last program, with `"codes"`: the exit codes of all, in order (`nil` for one a signal ended). With `check`, any program that fails fails the pipeline, as bash's `pipefail`, and the `ProcError` names it (`proc::pipe: command 2 ["grep", "x"] exited with 1`); a program before the last that the signal PIPE ended does not count, since the next one stopped reading (`yes` before `head`) |
| `proc::start(cmd [, options])` | Starts `cmd` and gives a `proc::Process` at once, for a program to talk to or to watch. The options are `run`'s, and `"pipe"` for `stdin`, `out` and `err`: the program's input, output and errors are then pipes, which `p->stdin()`, `p->stdout()` and `p->stderr()` give |
| `proc::sh(script [, options])` | Runs `script` with `/bin/sh -c`, for what a shell does best: globs, `&&`, redirection, a pipeline written on one line. Values never go into the text: the option `"args"` (a vector of strings) passes them to the script as `$1`, `$2`, ... (`$@`), so that they cannot become commands: `proc::sh("grep -c -- \"$1\" \"$2\" \|\| true", {"args": [pattern, path]})`. The other options, the result and `check` are `run`'s. Windows has no `/bin/sh`: there it is a `ValueError` (run the program itself with `run`) |
| `proc::which(name)` | The path of the program `run` would start for `name`, or `nil` |
| `proc::env()` | The environment, as a map by name (`getenv(name)` reads one variable) |
| `proc::exitcode(r)` | The exit code of a result of `run` as a shell gives it: the code, or 128 plus the signal's number for a program a signal ended (TERM: 143). For `exit(proc::exitcode(r))` |

The options of `run`, a map (another key is a `ValueError`):

| Option | |
|---|---|
| `"input"` | A string written to the program's standard input, which is then closed. Without it the input is empty |
| `"stdin"` | `"inherit"`: the program reads the standard input of the Kukel program (a terminal too, to answer questions); `"null"`: none (the default). Not with `input` |
| `"out"`, `"err"` | Where the output and the errors go: `"capture"` (into the result; the default for `out`), `"inherit"` (where the Kukel program's go; the default for `err`), `"null"` (dropped), `{"file": path}` (a file, emptied first) or `{"append": path}`; for `err` also `"out"`, into the same stream as the output, in the order written. Paths are relative to the Kukel program's directory, not `cwd` |
| `"cwd"` | The directory the program runs in |
| `"env"` | A map of environment variables to set (a `nil` value removes one), on top of the Kukel program's environment; with `"clearenv": true`, only these. A name that is empty or holds `=` is a `ValueError` |
| `"timeout"` | Seconds (more than 0). When they pass, the program gets TERM, and KILL 2 seconds later; the result has `"timedout": true`, which `check` makes a `ProcError` (`... timed out after 5 s`) |
| `"check"` | `true` (the default): a failing program is a `ProcError`; `false`: the result says how it ended, and the program goes on |
| `"max"` | The most bytes captured of `out` and of `err` each, 64 MiB by default. A program that writes more is ended, and that is a `ProcError` also without `check`: its output is not all there |

A **`proc::Process`**, from `proc::start`, has the data member `command`
(the vector it was given) and these member functions:

| Member function | Description |
|---|---|
| `p->stdin()`, `p->stdout()`, `p->stderr()` | The pipes, with `"pipe"` among the options, as `fs::File`s (section 11, `fs`), else `nil`: `write` to `stdin()` (each write reaches the program at once; `close` it to end the program's input), and `readline`, `read` or `for (local line in p->stdout())` from the others |
| `p->wait([timeout])` | Closes the `stdin()` pipe, waits for the program's end and gives `run`'s map (the same map at every call); with `check` a failure is a `ProcError`. When `timeout` seconds pass first, it gives `nil` and the program runs on. Read the `stdout()` and `stderr()` pipes before waiting: a program that fills a pipe nobody reads waits for ever |
| `p->kill([signal])` | Sends `"TERM"` (the default), `"KILL"`, `"INT"`, `"HUP"`, `"QUIT"`, `"USR1"` or `"USR2"` to the program and what it started (its process group); another name is a `ValueError`. On Windows each ends the program. It gives whether the program still ran |
| `p->pid()`, `p->running()` | The program's process id; whether it has not ended |
| `p->onlines(f [, stream])` | The event loop (`events::run()`, section 11) calls `f(line)` for each line the program writes to the pipe `stream` (`"out"`, the default, or `"err"`), without its line ending, and `f(nil)` at its end; until then the loop goes on. The pipe's `fs::File` is read for `f` from then on (also what it had read ahead): read it no more. A stream that is no pipe is a `ValueError` |
| `p->onexit(f)` | The event loop calls `f(result)` when the program has ended, with `run`'s map as `wait` gives it but without `check` (the handler looks at the code itself), after the last lines of its `onlines` handlers; until then the loop goes on |

```
use proc;

main() {
    local p = proc::start(["go", "env", "GOOS", "GOARCH"], {"out": "pipe"});
    local n = 0;

    for (local line in p->stdout()) {
        n++;
    }
    println(n, "lines;", p->wait()["code"], p->running());
}
```

```
$ kukel run start.kkl
2 lines; 0 false
```

A program that `start` started and the Kukel program did not wait for is
waited for when `kukel run` ends (its pipes are closed first, so that a
program that reads its input to the end, or writes to a pipe nobody reads,
ends); a Go program's `Interp.Close` ends such programs instead, as a
cancellation does.

- **`proc::ProcError`** (kind `ProcError`) has, besides `message` and
  `kind`: `command` (the vector), `code`, `signal`, and `err`, the last
  4096 bytes of what the program wrote to its standard error when that was
  captured (else `nil`). Its message names the command and how it ended,
  with the last line of `err`: `proc::run: ["git", "log"] exited with 128:
  fatal: not a git repository`.
- **What it starts, it ends**: a program runs in a process group of its own
  (on Unix; not when it reads the standard input it inherits, which a
  terminal gives only to the foreground group), so that a time limit, a
  cancellation (a Go program's limit) and Ctrl-C, TERM or HUP to `kukel
  run` end it with the programs it started in turn: nothing is left
  running. Ctrl-C then ends `kukel` as it always does (exit status 130).
  On Windows a program is ended alone.
- **Values never become commands**: give each value as an argument of its
  own (`["grep", "-c", "--", pattern, path]`); a value glued into one
  string for a shell (`sh -c "grep " + pattern`) can be read as commands.
  A NUL byte in an argument is a `ValueError`.
- An argument a program cannot take arrives anyway (it is the program's to
  refuse); a `cmd` that is not a non-empty vector of strings is a
  `TypeError`.
