# The Kukel booklet

<p align="center"><img src="../Kukel-text-small.png" alt="The Kukel logo: a shield of green and blue lines around a question mark, above the word Kukel" width="160"></p>

Kukel is a small programming language with C-like syntax: classes,
closures, generators and exceptions, compiled to bytecode for a small
virtual machine written in Go. This booklet teaches it from the first
program on. Part I is the language; Part II, the modules that come with
it; the appendices, how Go programs and Kukel work together.

Every program in the booklet is run by kukel's tests, and what it prints
is what you see here. Each release on GitHub also has the whole booklet as
one PDF, `kukel-booklet-<version>.pdf`. The rules in full detail are in the
[reference](../reference.md); this booklet explains them in order.

<p align="center"><img src="components.svg" alt="Kukel's components: kukel in the centre; above it presentation, text (print, term) and gui (tk); below it storage, files (fs) and databases (db); to its right communication, net, zmq and p9" width="600"></p>

The language sits in the middle. Around it, modules connect a program to
the world: to people through text and windows (presentation), to files
and databases (storage), and to other programs (communication). Part II
takes them one by one.

## Part I: the language

1. [Getting started](01-getting-started.md): installing, the first
   program, the commands
2. [Values and types](02-values.md): numbers (also exact decimals for
   money), strings, `nil`, true and false; what is equal and what is shared
3. [Strings, vectors and maps](03-collections.md)
4. [Variables and scope](04-scope.md): `local`, `global`, `const`, and
   where a name can be seen
5. [Expressions and operators](05-expressions.md)
6. [Statements](06-statements.md): `if`, the loops, `switch`, labels,
   `with`
7. [Functions](07-functions.md): parameters, defaults, the rest of the
   arguments, recursion
8. [Closures](08-closures.md): functions as values, function literals,
   bound methods
9. [Classes and member functions](09-classes.md): objects, constructors,
   inheritance, static members
10. [Exceptions](10-exceptions.md): `throw`, `try`, `catch`, `finally`,
    and the kinds of errors
11. [Generators](11-generators.md): `yield`, `yield from`, `send`, and
    classes `for` can walk
12. [Your own modules](12-modules.md): splitting a program into files,
    and the module `iter`

## Part II: the modules

13. [Files and directories](13-files.md): whole files, open files,
    directories, paths (`fs`)
14. [Text and data](14-text.md): characters (`utf8`), patterns (`re`),
    JSON (`json`), configuration files (`toml`), bytes as text
    (`encoding`), building text (`strings`)
15. [Time and identifiers](15-time.md): dates, times and time zones
    (`time`), UUIDs (`uuid`)
16. [Databases](16-databases.md): SQLite, PostgreSQL and MySQL, and
    objects in tables (`db`)
17. [Events and workers](17-events.md): the event loop (`events`), work in
    parallel (`worker`)
18. [Tasks](18-tasks.md): functions that take turns in one interpreter,
    with channels between them; a server with a task for each connection
    (`task`)
19. [Networking](19-networking.md): TCP and UDP (`net`), messages (`zmq`),
    files over the network (`p9`)
20. [Running programs](20-programs.md): other programs from Kukel, with
    their arguments as values; pipelines, conversations, a bash script
    turned into Kukel (`proc`)
21. [The terminal](21-terminal.md): a key at a time (`term`)
22. [The tools](22-tools.md): formatting, the debugger, the profiler,
    building
23. [Windows](23-windows.md): windows, forms, menus and drawing (`tk`, in
    `kukel-tk`)

## Appendices

For Go programmers, and to look things up:

- A. [Embedding Kukel in Go](24-embedding.md): compiling, interpreters,
  calling Kukel functions, values, errors
- B. [Go in Kukel: host modules](25-host-modules.md): Go functions and
  classes that Kukel code uses
- C. [Code that is not trusted](26-untrusted.md): what a script may use,
  and how long it may run
- D. [Tables](27-tables.md): keywords, operators, statements, escapes,
  built-in functions, kinds of errors, the modules, what stays the same
