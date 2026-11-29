package taskmod_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/maarten-boot/kukel"
)

// run runs src (use task; is added) and gives what it printed (standard
// output, then standard error), the exit code and the error.
func run(t *testing.T, src string, opts kukel.Options) (string, int, error) {
	t.Helper()
	p, err := kukel.CompileSource("t.kkl", "use task;\n"+src, kukel.CompileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var out, errOut strings.Builder
	opts.Stdout, opts.Stderr = &out, &errOut
	in, err := kukel.New(p, opts)
	if err != nil {
		t.Fatal(err)
	}
	code, err := in.Run()
	in.Close()
	return out.String() + errOut.String(), code, err
}

func TestTasks(t *testing.T) {
	tests := []struct {
		name, src, want string
		code            int
	}{
		{"channel and join", `
worker(ch, n) { for (local i = 0; i < n; i++) ch->send(i); ch->close(); return "sent " + str(n); }
main() {
    local ch = task::chan();
    local t = task::spawn(worker, ch, 3);
    for (local v in ch) println("got", v);
    println(t->join(), t, t->done());
}`, "got 0\ngot 1\ngot 2\nsent 3 task::Task(1 worker) true\n", 0},
		{"turns in order", `
ping(name, n) { for (local i = 0; i < n; i++) { println(name, i); task::pass(); } }
main() { task::spawn(ping, "a", 3); task::spawn(ping, "b", 3); task::wait(); }`,
			"a 0\nb 0\na 1\nb 1\na 2\nb 2\n", 0},
		{"main is task 0", `main() { local m = task::current(); println(m, m->id(), m->name(), m->done()); }`,
			"task::Task(0 main) 0 main false\n", 0},
		{"buffered", `main() { local b = task::chan(2); b->send(1); b->send(2); println(str(b), b->len(), b->cap()); println(b->recv(), b); }`,
			"task::Chan(2/2) 2 2\n1 task::Chan(1/2)\n", 0},
		{"buffered sender waits", `
main() {
    local b = task::chan(1);
    local t = task::spawn(fn() { for (local i = 0; i < 3; i++) { b->send(i); println("sent", i); } b->close(); });
    task::pass();
    for (local v in b) println("got", v);
}`, "sent 0\ngot 0\ngot 1\nsent 1\nsent 2\ngot 2\n", 0},
		{"alt", `
main() {
    local a = task::chan(), b = task::chan(1);
    b->send("x");
    println(task::alt([a, b]));
    println(task::alt([a], 0));
    println(task::alt([a], 0.01));
    task::spawn(fn() { a->send(5); });
    println(task::alt([b, a]));
    a->close();
    println(task::alt([b, a]));
}`, "[1, \"x\"]\n[nil, nil]\n[nil, nil]\n[1, 5]\n[1, nil]\n", 0},
		{"alt waits on many", `
main() {
    local cs = [task::chan(), task::chan(), task::chan()];
    for (local i = 0; i < 20; i++) {
        task::spawn(fn(c, v) { c->send(v); }, cs[i % 3], i);
        local r = task::alt(cs);
        if (r[1] != i) println("wrong", r, i);
    }
    println("ok");
}`, "ok\n", 0},
		{"sleep", `main() { local s = task::spawn(fn() { task::sleep(0.02); return "slept"; }); println(s->join()); task::sleep(0); }`, "slept\n", 0},
		{"exception through join", `
main() {
    local bad = task::spawn(fn() { throw new Error("boom"); });
    try { bad->join(); } catch (e) { println(e->kind, e->message, len(e->trace) > 0); }
    try { bad->join(); } catch (e) { println("again", e->message); }
}`, "Error boom true\nagain boom\n", 0},
		{"cancel a waiting task", `
main() {
    local c = task::spawn(fn() { try { task::sleep(10); } finally { println("finally runs"); } });
    task::pass();
    c->cancel();
    try { c->join(); } catch (e) { println(e->kind, e->message); }
}`, "finally runs\nCancelledError task 1 (main/fn@4) was cancelled\n", 0},
		{"cancel a running task", `
main() {
    local c = task::spawn(fn() { task::current()->cancel(); println("runs on"); task::pass(); println("never"); });
    try { c->join(); } catch (e) { println(e->kind); }
}`, "runs on\nCancelledError\n", 0},
		{"cancel before start", `
main() {
    local t = task::spawn(fn() { println("never"); });
    t->cancel();
    try { t->join(); } catch (e) { println(e->kind); }
    println(t->done());
}`, "CancelledError\ntrue\n", 0},
		{"closed channel", `
main() {
    local c = task::chan(1);
    c->send(5); c->close(); c->close();
    println(c->recv(), c->recv(), c->closed());
    try { c->send(1); } catch (e) { println(e->message); }
    local d = task::chan();
    local s = task::spawn(fn() { try { d->send(1); } catch (x) { println("sender:", x->message); } });
    local e = task::chan();
    local r = task::spawn(fn() { println("receiver:", e->recv()); });
    task::pass();
    d->close(); e->close();
    s->join(); r->join();
}`, "5 nil true\ntask::Chan::send: the channel is closed\nsender: task::Chan::send: the channel was closed\nreceiver: nil\n", 0},
		{"spawn a built-in", `main() { local t = task::spawn(task::sleep, 0.01); println(t->join()); task::spawn(println, "from println")->join(); }`,
			"nil\nfrom println\n", 0},
		{"wait gives the code", `main() { task::spawn(fn() { task::sleep(0.01); println("task"); }); return task::wait(3); }`, "task\n", 3},
		{"main ends the tasks", `main() { task::spawn(fn() { println("never"); }); println("main"); }`, "main\n", 0},
		{"unjoined failure is reported", `main() { task::spawn(fn() { throw new Error("nobody joins me"); }); task::wait(); println("main goes on"); }`,
			"main goes on\ntask 1 (main/fn@2) failed: Error: nobody joins me\n  at main/fn@2 (t.kkl:2)\n", 0},
		{"exit in a task ends the program", `main() { task::spawn(fn() { exit(7); }); task::pass(); println("never"); }`, "", 7},
		{"generator step waits", `
g(c) { for (local i = 0; i < 3; i++) yield c->recv(); }
main() {
    local c = task::chan(5);
    task::spawn(fn() { for (local i = 0; i < 3; i++) { c->send(i * 10); task::pass(); } });
    for (local x in g(c)) println(x);
}`, "0\n10\n20\n", 0},
		{"trysend", `
main() {
    local b = task::chan(1), u = task::chan();
    println(b->trysend(1), b->trysend(2), b->recv(), u->trysend(3));
    local t = task::spawn(fn() { return u->recv(); });
    task::pass();
    println(u->trysend(4), t->join());
    b->close();
    try { b->trysend(5); } catch (e) { println(e->message); }
}`, "true false 1 false\ntrue 4\ntask::Chan::trysend: the channel is closed\n", 0},
		{"wait in a sort comparator", `
main() {
    local c = task::chan();
    task::spawn(fn() { for (local i = 0; i < 3; i++) { println("tick", i); c->send(i); } });
    local v = [3, 1, 2];
    sort(v, fn(a, b) { println("cmp", c->recv()); return a < b; });
    println(v);
}`, "tick 0\ntick 1\ncmp 0\ncmp 1\ntick 2\ncmp 2\n[1, 2, 3]\n", 0},
		{"wait in a generator's next()", `
g(c) { while (true) yield c->recv(); }
main() {
    local c = task::chan();
    task::spawn(fn() { c->send(7); c->send(8); });
    local it = g(c);
    println(it->next(), it->next());
}`, "7 8\n", 0},
		{"wait in a task inside a call from Go", `
main() {
    local c = task::chan();
    local t = task::spawn(fn() { local v = [2, 1]; sort(v, fn(a, b) { return c->recv() < 0 || a < b; }); return v; });
    task::spawn(fn() { c->send(1); println("sent"); });
    println(t->join());
}`, "sent\n[1, 2]\n", 0},
		{"a wait in place over another", `
main() {
    local c1 = task::chan(), c2 = task::chan();
    local a = task::spawn(fn() { sort([2, 1], fn(x, y) { println("a got", c1->recv()); return x < y; }); println("a done"); });
    local b = task::spawn(fn() {
        try { sort([2, 1], fn(x, y) { return c2->recv(); }); } catch (e) { println(e->message); }
    });
    task::spawn(fn() { c1->send(1); println("sent to a"); });
    a->join(); b->join();
}`, "sent to a\ntask 2 (main/fn@6) waits inside a call from Go, and the tasks that could run (1 (main/fn@5)) wait in calls from Go under it: they go on only after its wait\na got 1\na done\n", 0},
		{"many tasks", `
main() {
    local ts = [];
    for (local i = 0; i < 100000; i++) push(ts, task::spawn(fn(x) { task::pass(); return x * 2; }, i));
    local s = 0;
    for (local t in ts) s += t->join();
    println(s);
}`, "9999900000\n", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, code, err := run(t, tt.src, kukel.Options{})
			if err != nil || out != tt.want || code != tt.code {
				t.Errorf("got %v, exit %d:\n%q\nwant exit %d:\n%q", err, code, out, tt.code, tt.want)
			}
		})
	}
}

func TestTaskErrors(t *testing.T) {
	tests := []struct{ name, src, want string }{
		{"deadlock of main", `main() { task::chan()->recv(); }`, "DeadlockError: main waits, and there is no other task that could wake it"},
		{"deadlock of all", `main() { local c = task::chan(); task::spawn(fn() { c->recv(); }); c->recv(); }`, "DeadlockError: all tasks wait, and nothing can wake them (1 besides main)"},
		{"wait in next() for nothing", `g() { yield task::chan()->recv(); } main() { g()->next(); }`, "DeadlockError: main waits, and there is no other task that could wake it"},
		{"join itself", `main() { task::current()->join(); }`, "ValueError: task 0 (main) cannot join itself"},
		{"wait outside main", `main() { task::spawn(fn() { task::wait(); })->join(); }`, "ValueError: task::wait: only main can wait for all tasks"},
		{"spawn a value", `main() { task::spawn(3); }`, "TypeError: task::spawn: argument 1 must be a function, not int"},
		{"bad capacity", `main() { task::chan(-1); }`, "ValueError: task::chan: the capacity -1 is not from 0 to 2**30"},
		{"alt of nothing", `main() { task::alt([]); }`, "ValueError: task::alt: no channels and no timeout"},
		{"alt of a value", `main() { task::alt([1]); }`, "TypeError: task::alt: element 1 of argument 1 must be a task::Chan, not int"},
		{"negative sleep", `main() { task::sleep(-1); }`, "ValueError: task::sleep: -1 seconds is not a time to sleep"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := run(t, tt.src, kukel.Options{})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got %v, want %q", err, tt.want)
			}
		})
	}
}

// Options.WaitTasks (kukel run -tasks wait): Run waits for the tasks when
// main returns; tasks that wait for ever are a DeadlockError.
func TestWaitTasks(t *testing.T) {
	src := `main() { task::spawn(fn() { task::sleep(0.01); println("task"); }); println("main"); return 2; }`
	if out, code, err := run(t, src, kukel.Options{}); err != nil || out != "main\n" || code != 2 {
		t.Errorf("without: %v, %d, %q", err, code, out)
	}
	if out, code, err := run(t, src, kukel.Options{WaitTasks: true}); err != nil || out != "main\ntask\n" || code != 2 {
		t.Errorf("with: %v, %d, %q", err, code, out)
	}
	_, _, err := run(t, `main() { local c = task::chan(); task::spawn(fn() { c->recv(); }); }`, kukel.Options{WaitTasks: true})
	if err == nil || !strings.Contains(err.Error(), "DeadlockError") {
		t.Errorf("deadlock: %v", err)
	}
}

// Cancelling the interpreter (a context) stops it while it waits for a
// timer.
func TestCancelWhileSleeping(t *testing.T) {
	p, err := kukel.CompileSource("t.kkl", "use task;\nmain() { task::spawn(fn() { task::sleep(100); })->join(); }", kukel.CompileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	in, err := kukel.New(p, kukel.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = in.RunContext(ctx)
	var ke *kukel.Error
	if !errors.As(err, &ke) || ke.Kind != "CancelledError" || time.Since(start) > 5*time.Second {
		t.Errorf("got %v after %v", err, time.Since(start))
	}
}

// runWith runs src (use task; and use names are added) with stdin.
func runWith(t *testing.T, src string, stdin io.Reader, uses ...string) (string, error) {
	t.Helper()
	head := "use task;\n"
	for _, u := range uses {
		head += "use " + u + ";\n"
	}
	p, err := kukel.CompileSource("t.kkl", head+src, kukel.CompileOptions{StandardModules: kukel.StandardModules()})
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	in, err := kukel.New(p, kukel.Options{Stdout: &out, Stderr: &out, Stdin: stdin})
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	_, err = in.Run()
	return out.String(), err
}

// Waits of Go functions (time::sleep, readline, worker, net) let the
// other tasks run (docs/future.md §16.4, step 4).
func TestWaitsLetOthersRun(t *testing.T) {
	start := time.Now()
	out, err := runWith(t, `
main() {
    local ts = [];
    for (local i = 0; i < 5; i++) push(ts, task::spawn(fn(n) { time::sleep(0.2); return n; }, i));
    local s = 0;
    for (local x in ts) s += x->join();
    time::sleep(0.01);
    println(s);
}`, nil, "time")
	if err != nil || out != "10\n" || time.Since(start) > 900*time.Millisecond {
		t.Errorf("sleeps: %v, %q after %v (5 sleeps of 0.2 s at the same time)", err, out, time.Since(start))
	}

	out, err = runWith(t, `
main() {
    local r = task::spawn(fn() { return readline(); });
    local b = task::spawn(fn() { println("b runs"); });
    println("got", r->join(), readline(), readline());
}`, strings.NewReader("a\nz\n"))
	if err != nil || out != "b runs\ngot a z nil\n" {
		t.Errorf("readline: %v, %q", err, out)
	}

	out, err = runWith(t, `
main() {
    local ln = net::listen("tcp://127.0.0.1:0");
    local client = task::spawn(fn() { local c = net::connect(ln->endpoint()); c->close(); return "connected"; });
    println(len(net::lookup("localhost")) > 0);
    println(client->join());
    ln->close();
}`, nil, "net")
	if err != nil || out != "true\nconnected\n" {
		t.Errorf("net: %v, %q", err, out)
	}

	out, err = runWith(t, `
echo() { for (local m = worker::receive(); m != nil; m = worker::receive()) worker::send(m * 2); }
main() {
    local w = worker::start(echo);
    local ticks = 0;
    local ticker = task::spawn(fn() { while (!w->done()) { ticks++; task::sleep(0.005); } });
    local r = task::spawn(fn() { w->send(21); local v = w->receive(); w->stop(); w->wait(); return v; });
    println(r->join());
    ticker->join();
    println(ticks > 0);
}`, nil, "worker")
	if err != nil || out != "42\ntrue\n" {
		t.Errorf("worker: %v, %q", err, out)
	}
}

// A task cancelled while it waits for standard input loses nothing: the
// line read for it goes to the next readline.
func TestCancelledReadKeepsLine(t *testing.T) {
	pr, pw := io.Pipe()
	go func() {
		time.Sleep(100 * time.Millisecond)
		pw.Write([]byte("kept\nnext\n"))
		pw.Close()
	}()
	out, err := runWith(t, `
main() {
    local a = task::spawn(fn() { return readline(); });
    task::pass();
    a->cancel();
    try { a->join(); } catch (e) { println(e->kind); }
    println(readline(), readline(), readline());
}`, pr)
	if err != nil || out != "CancelledError\nkept next nil\n" {
		t.Errorf("%v, %q", err, out)
	}
}

// A server written with tasks: one accepts, one per connection, and the
// clients run at the same time in the same interpreter.
func TestTaskServer(t *testing.T) {
	out, err := runWith(t, `
serve(c) {
    for (local line = c->readline(); line != nil; line = c->readline()) c->println(upper(line));
    c->close();
}

client(addr, name, n) {
    local c = net::connect(addr);
    local got = [];
    for (local i = 0; i < n; i++) {
        c->println(name + str(i));
        push(got, c->readline());
        task::pass();
    }
    c->close();
    return join(got, ",");
}

main() {
    local ln = net::listen("tcp://127.0.0.1:0");
    local acceptor = task::spawn(fn() {
        for (local i = 0; i < 3; i++) task::spawn(serve, ln->accept());
    });
    local cs = [];
    for (local name in ["a", "b", "c"]) push(cs, task::spawn(client, ln->endpoint(), name, 3));
    for (local c in cs) println(c->join());
    acceptor->join();
    println(ln->accept(0.05));
    ln->close();
}`, nil, "net")
	if err != nil || out != "A0,A1,A2\nB0,B1,B2\nC0,C1,C2\nnil\n" {
		t.Errorf("%v, %q", err, out)
	}
}

// Part 2 of step 4: the event loop, programs, pipes, zmq and UDP wait as
// tasks do.
func TestMoreWaitsLetOthersRun(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	tests := []struct {
		name, src, want string
		uses            []string
	}{
		{"event loop", `
main() {
    local ticks = 0, stop = false;
    local ticker = task::spawn(fn() { while (!stop) { ticks++; task::sleep(0.005); } });
    local loop = task::spawn(fn() {
        events::after(0.08, fn() { println("timer"); });
        events::run();
        stop = true;
    });
    loop->join(); ticker->join();
    println(ticks > 3);
}`, "timer\ntrue\n", []string{"time", "events"}},
		{"programs at the same time", `
main() {
    local t0 = time::now();
    local ps = [];
    for (local i = 0; i < 3; i++) push(ps, task::spawn(fn() { return proc::run(["sh", "-c", "sleep 0.2"])["code"]; }));
    for (local p in ps) print(p->join(), "");
    println();
    println(time::now()->sub(t0) < 0.5);
}`, "0 0 0 \ntrue\n", []string{"time", "proc"}},
		{"a pipe", `
main() {
    local p = proc::start(["sh", "-c", "sleep 0.05; echo one; sleep 0.05; echo two"], {"out": "pipe"});
    local ticks = 0, done = false;
    local ticker = task::spawn(fn() { while (!done) { ticks++; task::sleep(0.005); } });
    local reader = task::spawn(fn() { local got = []; for (local l in p->stdout()) push(got, l); p->wait(); done = true; return got; });
    println(reader->join());
    ticker->join();
    println(ticks > 3);
}`, "[\"one\", \"two\"]\ntrue\n", []string{"time", "proc"}},
		{"zmq", `
main() {
    local pull = new zmq::Socket("PULL");
    pull->bind("tcp://127.0.0.1:0");
    local r = task::spawn(fn() { return pull->receive(5); });
    local s = task::spawn(fn() {
        local push = new zmq::Socket("PUSH");
        push->connect(pull->endpoint());
        task::sleep(0.05);
        push->send("over zmq");
        push->close();
    });
    println(r->join());
    s->join();
    pull->close();
}`, "over zmq\n", []string{"zmq"}},
		{"udp", `
main() {
    local u = net::udp("udp://127.0.0.1:0");
    local r = task::spawn(fn() { return u->receive(5)[0]; });
    task::spawn(fn() { local c = net::udp("udp://127.0.0.1:0"); c->sendto("datagram", u->endpoint()); c->close(); });
    println(r->join());
    u->close();
}`, "datagram\n", []string{"net"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, u := range tt.uses {
				if u != "proc" && !slices.Contains(kukel.StandardModules(), u) {
					t.Skipf("no module %s in this kukel", u)
				}
			}
			out, err := runWith(t, tt.src, nil, tt.uses...)
			if err != nil || out != tt.want {
				t.Errorf("%v:\n%q\nwant\n%q", err, out, tt.want)
			}
		})
	}
}

// The profiler with tasks: a time in which every task waits (here, the
// task's time::sleep, with main in join) shows on the line that waits for
// wall time, and is left out with CPU (it was counted as running time).
func TestProfileTasks(t *testing.T) {
	src := `use task;
use time;
busy(n) {
    local s = 0;
    for (local i = 0; i < n; i++) s += i;
    return s;
}
sleeper() {
    busy(100000);
    time::sleep(0.3);
    return busy(100000);
}
main() {
    task::spawn(sleeper)->join();
}
`
	p, err := kukel.CompileSource("p.kkl", src, kukel.CompileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	report := func(cpu bool) string {
		prof := kukel.NewProfile(kukel.ProfileOptions{CPU: cpu})
		in, err := kukel.New(p, kukel.Options{Profile: prof})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := in.Run(); err != nil {
			t.Fatal(err)
		}
		in.Close()
		var b strings.Builder
		prof.WriteReport(&b)
		return b.String()
	}
	total := func(r string) float64 { // "0.305 s in 5 samples, ..."
		var s float64
		fmt.Sscanf(r, "%f s in", &s)
		return s
	}
	lineTime := func(r, text string) float64 { // "    0.301 s  98.5%  p.kkl:10  time::sleep(0.3);"
		for _, l := range strings.Split(r, "\n") {
			if strings.HasSuffix(l, text) {
				var s float64
				fmt.Sscanf(strings.TrimSpace(l), "%f s", &s)
				return s
			}
		}
		return -1
	}
	if r := report(false); total(r) < 0.29 || lineTime(r, "time::sleep(0.3);") < 0.28 {
		t.Errorf("wall time: the sleep should show on its line:\n%s", r)
	} else if lineTime(r, "1  sleeper") < 0.28 || !strings.Contains(r, "\nTasks, by the function they run") {
		t.Errorf("wall time: the task sleeper should have the time:\n%s", r)
	}
	if r := report(true); lineTime(r, "time::sleep(0.3);") > 0.1 { // (the busy loops' time depends on the machine)
		t.Errorf("CPU: the sleep should be left out:\n%s", r)
	}
}

// The waits that held up all tasks until v1.11: a file's lock, opening a
// FIFO, zmq::poll, term::key and a p9 client; each lets a ticker task run.
func TestLastWaitsLetOthersRun(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	ticker := `
ticking(f) {
    local ticks = 0, done = false;
    local t = task::spawn(fn() { while (!done) { ticks++; task::sleep(0.005); } });
    local r = f();
    done = true;
    t->join();
    return [r, ticks > 3];
}
`
	tests := []struct {
		name, src, want string
		uses            []string
		stdin           func() io.Reader
		unix            bool
	}{
		{"lock", ticker + `
main() {
    local a = fs::open("l.txt", "w"), b = fs::open("l.txt", "w");
    a->lock();
    task::spawn(fn() { time::sleep(0.1); a->unlock(); });
    println(ticking(fn() { return b->lock(); }));
}`, "[true, true]\n", []string{"fs", "time"}, nil, true},
		{"fifo", ticker + `
main() {
    proc::run(["mkfifo", "f.fifo"]);
    task::spawn(fn() { time::sleep(0.1); local w = fs::open("f.fifo", "w"); w->write("through\n"); w->close(); });
    println(ticking(fn() { local r = fs::open("f.fifo"); local l = r->readline(); r->close(); return l; }));
}`, "[\"through\", true]\n", []string{"fs", "time", "proc"}, nil, true},
		{"zmq poll", ticker + `
main() {
    local pull = new zmq::Socket("PULL");
    pull->bind("tcp://127.0.0.1:0");
    task::spawn(fn() {
        local push = new zmq::Socket("PUSH");
        push->connect(pull->endpoint());
        time::sleep(0.1);
        push->send("polled");
        push->close();
    });
    println(ticking(fn() { return zmq::poll([pull], 5)->receive(); }));
    pull->close();
}`, "[\"polled\", true]\n", []string{"zmq", "time"}, nil, false},
		{"term key", ticker + `
main() { println(ticking(fn() { return term::key(); })); }`, "[\"x\", true]\n", []string{"term"}, func() io.Reader { return slowReader("x", 100*time.Millisecond) }, false},
		{"p9 client", ticker + `
server() {
    local t = new p9::Tree();
    t->file("/motd", "hello\n");
    local s = p9::serve(t, "tcp://127.0.0.1:0");
    worker::send(s->endpoint());
    worker::receive();
    s->close();
}
main() {
    local w = worker::start(server);
    local addr = w->receive();
    println(ticking(fn() { local c = p9::dial(addr); time::sleep(0.05); local m = c->read("/motd"); c->close(); return m; }));
    w->send("stop");
    w->wait();
}`, "[\"hello\\n\", true]\n", []string{"p9", "worker", "time"}, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.unix && runtime.GOOS == "windows" {
				t.Skip("unix only")
			}
			for _, u := range tt.uses {
				if u != "proc" && !slices.Contains(kukel.StandardModules(), u) {
					t.Skipf("no module %s in this kukel", u)
				}
			}
			var stdin io.Reader
			if tt.stdin != nil {
				stdin = tt.stdin()
			}
			out, err := runWith(t, tt.src, stdin, tt.uses...)
			if err != nil || out != tt.want {
				t.Errorf("%v:\n%q\nwant\n%q", err, out, tt.want)
			}
		})
	}
}

// slowReader gives s after d (as a person typing would).
func slowReader(s string, d time.Duration) io.Reader {
	r, w := io.Pipe()
	go func() {
		time.Sleep(d)
		w.Write([]byte(s))
		w.Close()
	}()
	return r
}

// Waits inside calls from Go (here, event handlers, in main and in a task;
// one of them a Go function, task::sleep) wait in place: the other tasks
// run meanwhile.
func TestWaitsInHandlers(t *testing.T) {
	for _, where := range []string{"main", "task"} {
		t.Run(where, func(t *testing.T) {
			src := `
loop() {
    events::after(0, fn() { time::sleep(0.05); println("handler slept"); });
    events::after(0, task::sleep, 0.05);
    events::run();
    println("run done");
}
main(args) {
    local tick = task::spawn(fn() { for (local i = 0; i < 3; i++) { println("tick", i); task::sleep(0.02); } });
    if (args[0] == "main") loop(); else task::spawn(loop)->join();
    tick->join();
}`
			out, err := runWithArgs(t, src, []string{where}, "events", "time")
			if err != nil {
				t.Fatal(err, out)
			}
			if i, j := strings.Index(out, "tick 1"), strings.Index(out, "handler slept"); i < 0 || j < 0 || i > j || !strings.Contains(out, "run done\n") {
				t.Errorf("the ticks should run while the handler sleeps:\n%s", out)
			}
		})
	}
}

// runWithArgs runs src (use task; and use names are added) with args for
// main.
func runWithArgs(t *testing.T, src string, args []string, uses ...string) (string, error) {
	t.Helper()
	head := "use task;\n"
	for _, u := range uses {
		head += "use " + u + ";\n"
	}
	p, err := kukel.CompileSource("t.kkl", head+src, kukel.CompileOptions{StandardModules: kukel.StandardModules()})
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	in, err := kukel.New(p, kukel.Options{Stdout: &out, Stderr: &out})
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	_, err = in.Run(args...)
	return out.String(), err
}

// The memory of a task that waits: 100 000 tasks waiting on a channel
// (alive when Run returns, until Close), measured on the heap.
func TestTaskMemory(t *testing.T) {
	const n = 100000
	p, err := kukel.CompileSource("t.kkl", `use task;
main() {
    local c = task::chan();
    for (local i = 0; i < 100000; i++) task::spawn(fn(c) { c->recv(); }, c);
    task::pass();
}`, kukel.CompileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	in, err := kukel.New(p, kukel.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	if _, err := in.Run(); err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	per := (int64(after.HeapAlloc) - int64(before.HeapAlloc)) / n
	t.Logf("%d bytes a waiting task", per)
	if per > 2000 {
		t.Errorf("%d bytes a waiting task, more than 2000 (it was 1267 with a stack of 16 values; 64, 3060)", per)
	}
}

// A task whose wait has ended keeps its resource until it takes what it
// waited for: another task that runs first (here, one busy when the wait
// ended) waits its turn instead of taking the line, or using an accept
// that was already used (cross-check 13: the other task got "" for
// readline, and an accept that never ended).
func TestResourceKeptUntilTaken(t *testing.T) {
	busy := `
spin() { local s = 0; for (local i = 0; i < 3000000; i++) s += i; task::pass(); }
`
	out, err := runWith(t, busy+`
main() {
    local got = {};
    local a = task::spawn(fn() { got["a"] = readline(); });
    local c = task::spawn(fn() { spin(); got["c"] = readline(); });
    a->join(); c->join();
    println(got["a"], got["c"]);
}`, strings.NewReader("one\ntwo\n"))
	if err != nil || out != "one two\n" {
		t.Errorf("readline: %v, %q", err, out)
	}
	out, err = runWith(t, busy+`
main() {
    local l = net::listen("tcp://127.0.0.1:0");
    local c1 = net::connect(l->endpoint(), 5);
    time::sleep(0.2);
    local a = task::spawn(fn() { return l->accept(5) != nil; });
    local c = task::spawn(fn() { spin(); return l->accept(5) != nil; });
    task::pass();
    time::sleep(0.3);
    local c2 = net::connect(l->endpoint(), 5);
    println(a->join(), c->join());
}`, nil, "net", "time")
	if err != nil || out != "true true\n" {
		t.Errorf("accept: %v, %q", err, out)
	}
}

// The waits of Go functions still running when the program ends (more
// than the 16 the VM's channel holds) leave no goroutine behind once the
// interpreter is closed (cross-check 13: 24 of 40 blocked for ever).
func TestNoGoroutinesLeftAfterEnd(t *testing.T) {
	p, err := kukel.CompileSource("t.kkl", `use task;
use time;
main() {
    for (local i = 0; i < 40; i++) task::spawn(fn() { time::sleep(0.1); });
    task::pass();
}`, kukel.CompileOptions{StandardModules: kukel.StandardModules()})
	if err != nil {
		t.Fatal(err)
	}
	before := runtime.NumGoroutine()
	in, err := kukel.New(p, kukel.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := in.Run(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond) // the sleeps end, with no one to take them
	in.Close()
	deadline := time.Now().Add(5 * time.Second)
	for runtime.NumGoroutine() > before+2 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if n := runtime.NumGoroutine(); n > before+2 {
		t.Errorf("%d goroutines left (%d before)", n, before)
	}
}

// Cross-check 13: the timer of a wait that is over keeps no one waiting
// (a deadlock came only when a cancelled sleep's time was up); the timers
// of tasks that wait in place under the waiting one do not put off its
// DeadlockError; a cancelled task that nobody joins is not reported as
// failed; alt with a long timeout in a loop still runs (its timers are
// dropped as they go stale).
func TestSchedulerCrossCheck13(t *testing.T) {
	tests := []struct{ name, src, want string }{
		{"stale timer", `
main() {
    local t = task::spawn(fn() { try { task::sleep(30); } catch (e) {} });
    task::pass();
    t->cancel();
    t->join();
    try { task::chan()->recv(); } catch (e) { println(e->kind); }
}`, "DeadlockError\n"},
		{"timers under a wait in place", `
main() {
    local c = task::chan(), done = task::chan();
    task::spawn(fn() {
        try { sort([2, 1], fn(a, b) { c->recv(); return a < b; }); } catch (e) { println(e->kind); }
        done->close();
    });
    task::alt([done], 30); // main waits in place, under the task, with a timer
}`, "DeadlockError\n"},
		{"cancelled, not joined", `
main() {
    local t = task::spawn(fn() { task::sleep(30); });
    local u = task::spawn(fn() { println("never"); });
    u->cancel(); // before it starts
    task::pass();
    t->cancel(); // while it sleeps
    task::pass();
    println(t->done(), u->done());
}`, "true true\n"},
		{"a generator another task waits in", `
g(c) { while (true) yield c->recv(); }
main() {
    local c = task::chan(), it = g(c);
    local a = task::spawn(fn() { return it->next(); });
    task::spawn(fn() { try { it->next(); } catch (e) { println(e->message); } });
    task::spawn(fn() { c->send(7); });
    println(a->join());
}`, "the generator g is already running: task 1 (main/fn@6) waits in its step\n7\n"},
		{"alt in a loop", `
main() {
    local c = task::chan(1);
    for (local i = 0; i < 100000; i++) { c->send(i); task::alt([c], 3600); }
    println("done");
}`, "done\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			start := time.Now()
			out, _, err := run(t, tt.src, kukel.Options{})
			if err != nil || out != tt.want || time.Since(start) > 5*time.Second {
				t.Errorf("%v after %v:\n%q\nwant\n%q", err, time.Since(start), out, tt.want)
			}
		})
	}
}
