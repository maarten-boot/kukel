# 18. Tasks

[The booklet](README.md) · previous: [17. Events and workers](17-events.md) · next: [19. Networking](19-networking.md)

The event loop of the last chapter waits for many things at once, but its
handlers must not wait themselves, so a conversation with a client has to
be cut into a handler for each step. *Tasks* (module `task`) let you write
it straight: a task is a function that runs in turns with others in one
interpreter. When it waits (for time, input, the network, another task)
the others run, and when what it waited for comes, it goes on where it
was. A server can have a task for each connection, each written as if it
were alone.

## Taking turns

```
use task;

count(name, n) {
    for (local i = 1; i <= n; i++) {
        println(name, i);
        task::pass();
    }
    return name + " done";
}

main() {
    local a = task::spawn(count, "a", 3);
    local b = task::spawn(count, "b", 2);
    println("started", a, b);
    println(a->join(), "/", b->join());
}
```

```
$ kukel run turns.kkl
started task::Task(1 count) task::Task(2 count)
a 1
b 1
a 2
b 2
a 3
a done / b done
```

- `task::spawn(f, args...)` makes a task that runs `f(args...)`, and gives
  a `task::Task`. It does not run at once: it runs when the running task
  waits.
- `t->join()` waits until task `t` has ended, and gives what its function
  returned.
- `task::pass()` lets the other tasks run first.
- `main` is a task too, number 0; the others are numbered as they are
  made, and print with the name of their function.

Tasks are not parallel: one runs at a time, until it waits. So the code
between two waits is never interrupted, and tasks share variables,
vectors and objects without locks. For work on several cores, use
workers (chapter 17).

## Channels

Tasks pass values to each other through *channels*:

```
use task;

numbers(out, n) {
    for (local i = 1; i <= n; i++) {
        out->send(i);
    }
    out->close();
}

squares(from, to) {
    for (local x in from) {
        to->send(x * x);
    }
    to->close();
}

main() {
    local a = task::chan(), b = task::chan(2);
    task::spawn(numbers, a, 5);
    task::spawn(squares, a, b);
    local sum = 0;

    for (local y in b) {
        println(y);
        sum += y;
    }
    println("sum", sum);
}
```

```
$ kukel run pipeline.kkl
1
4
9
16
25
sum 55
```

- `task::chan()` makes a channel; `c->send(v)` waits until a task takes
  `v`, `c->recv()` until there is a value.
- `task::chan(2)` holds up to 2 values: `send` waits only when it is
  full. `c->trysend(v)` never waits: it gives `false` when it would.
- `c->close()` says that no more values come: `for (local v in c)` ends
  when the channel is closed and empty, and `recv` then gives `nil`.

## Waiting lets the others run

The functions of the other modules that wait do so as a task does:
`time::sleep`, `readline`, the network, programs that `proc` runs,
workers, and more. While one task waits for them, the others run:

```
use task;
use time;

sleeper(name, seconds) {
    time::sleep(seconds);
    println(name, "woke after", seconds, "s");
}

main() {
    local start = time::now();
    local ts = [
        task::spawn(sleeper, "first", 0.3),
        task::spawn(sleeper, "second", 0.1),
        task::spawn(sleeper, "third", 0.2),
    ];

    for (local t in ts) {
        t->join();
    }
    println("all slept, together in less than 0.5 s:", time::now()->sub(start) < 0.5);
}
```

```
$ kukel run sleepers.kkl
second woke after 0.1 s
third woke after 0.2 s
first woke after 0.3 s
all slept, together in less than 0.5 s: true
```

Sleeps of 0.6 seconds in all take 0.3 together. In a program without
tasks nothing changes: `time::sleep` simply waits.

## Waiting for the first of several

`task::alt(chans, timeout)` waits for whichever channel has a value
first, and gives its index and the value; after `timeout` seconds without
one, `[nil, nil]`:

```
use task;

main() {
    local fast = task::chan(), slow = task::chan();
    task::spawn(fn() {
        task::sleep(0.1);
        fast->send("fast");
    });
    task::spawn(fn() {
        task::sleep(0.5);
        slow->send("slow");
    });
    println(task::alt([fast, slow]));
    println(task::alt([fast, slow], 0.1));
    println(task::alt([fast, slow], 1));
}
```

```
$ kukel run alt.kkl
[0, "fast"]
[nil, nil]
[1, "slow"]
```

## A server with a task for each connection

```
use net;
use task;

serve(c) {
    for (local line in c) {
        c->println(upper(line));
    }
    c->close();
}

client(address, words) {
    local c = net::connect(address, 5), answers = [];

    for (local w in words) {
        c->println(w);
        push(answers, c->readline());
    }
    c->close();
    return answers;
}

main() {
    local l = net::listen("tcp://127.0.0.1:0");
    task::spawn(fn() {
        while (true) {
            task::spawn(serve, l->accept());
        }
    });
    local a = task::spawn(client, l->endpoint(), ["one", "two"]);
    local b = task::spawn(client, l->endpoint(), ["three"]);
    println(a->join(), b->join());
}
```

```
$ kukel run upper.kkl
["ONE", "TWO"] ["THREE"]
```

One task accepts connections and starts a task for each; each serves its
client line by line, as if it were alone, while the two clients (tasks
here too) talk to the server at the same time. A larger example,
`examples/tchat.kkl`, is a chat server: a task keeps who is there, and
each member's lines go out through a channel of its own.

A read can also have a time limit (`c->timeout(seconds)`), and
`net::timedout(e)` tells such a `NetError` from a broken connection.

## Stopping tasks, and errors

```
use task;

worker() {
    try {
        while (true) {
            task::sleep(0.05);
        }
    } catch (e) {
        println("worker:", e->kind);
    } finally {
        println("worker: cleaned up");
    }
    return "stopped";
}

fails() {
    task::pass();
    throw new Error("out of paper");
}

main() {
    local w = task::spawn(worker), f = task::spawn(fails);
    task::sleep(0.12);
    w->cancel();
    println(w->join());

    try {
        f->join();
    } catch (e) {
        println("joined:", e->message);
    }

    try {
        task::chan()->recv();
    } catch (e) {
        println(e->kind + ":", e->message);
    }
}
```

```
$ kukel run cancel.kkl
worker: CancelledError
worker: cleaned up
stopped
joined: out of paper
DeadlockError: main waits, and there is no other task that could wake it
```

- `t->cancel()` throws a `CancelledError` in `t` at its next wait (or the
  one it is in). It may catch it, and its `finally` blocks run.
- A task that ends with an exception throws it again in each task that
  joins it. One that nobody joins is reported on standard error when the
  program ends (`task 2 (fails) failed: Error: ...`), unless it was
  cancelled.
- When every task waits and nothing can wake them, the waiting `main` gets
  a `DeadlockError`, instead of hanging for ever.

## When `main` returns

The program ends when `main` returns, and the tasks still running end
with it. To wait for them, return `task::wait()` (or `task::wait(code)`
for an exit code), or run the program with `kukel run -tasks wait`:

```
use task;

main() {
    task::spawn(fn() {
        task::sleep(0.1);
        println("the task ends last");
    });
    println("main returns");
    return task::wait();
}
```

```
$ kukel run wait.kkl
main returns
the task ends last
```

## Waiting inside a call from Go

A task may also wait inside a function that a built-in calls: a `sort`
comparator, a generator's `next()`, an event handler. The built-in's own
work stays on the Go stack meanwhile, which all tasks share: such a task
runs the other tasks on top of its wait. So a second task that also waits
inside such a call goes on only after the first's wait has ended, and a
`DeadlockError` names it when the first could only be woken through it.
Programs seldom meet this; when they do, move the wait out of the call
(receive the values first, then sort).

## Tasks, events or workers?

| Use | When |
|---|---|
| tasks | many things that wait (connections, timers, programs), each written as a plain function |
| the event loop | short handlers for events, also of windows (`tk`) |
| workers | work for the processor, on several cores; each in an interpreter of its own |

They mix: a task may run `events::run()`, and a worker may use tasks of
its own.

[The booklet](README.md) · previous: [17. Events and workers](17-events.md) · next: [19. Networking](19-networking.md)
