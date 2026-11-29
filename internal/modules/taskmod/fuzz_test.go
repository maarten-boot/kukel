package taskmod_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/maarten-boot/kukel"
)

// The scheduler under fuzzing (docs/future.md §16.7): the bytes make a
// program of tasks that send, receive (also inside a sort comparator, where
// a task waits in place), close, alt, pass, sleep, cancel, join and spawn
// on a few channels, each step in a try that notes what it
// did. Checked: the program ends (no hang), only as it may (nil, a
// DeadlockError, the step limit), the same way twice (the scheduler is
// deterministic), and each channel delivers only values sent on it, each
// once, and to each task in the order the senders came.
func FuzzScheduler(f *testing.F) {
	for _, s := range []string{
		"",
		"\x01\x00\x01\x02\x00\x10\x01\x00\x11",
		"\x02\x00\x01\x02\x04\x00\x10\x05\x16\x18\x02\x01\x11\x08",
		"\x00\x01\x02\x03\x02\x10\x13\x06\x07\x02\x01\x06\x07",
		"\x02\x02\x02\x03\x03\x05\x00\x01\x02\x03\x04\x05\x06\x07\x08\x09",
		"\x01\x00\x00\x01\x04\x07\x07\x07\x07\x01\x02\x06\x07",
		"\x02\x01\x00\x02\x02\x09\x19\x29\x08\x18\x02\x00\x10",
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		src, wait := schedulerProgram(data)
		p, err := kukel.CompileSource("f.kkl", src, kukel.CompileOptions{})
		if err != nil {
			t.Fatalf("%v\n%s", err, src)
		}
		run := func() (string, error) {
			var out strings.Builder
			in, err := kukel.New(p, kukel.Options{Stdout: &out, Stderr: &out, StepLimit: 1_000_000, WaitTasks: wait})
			if err != nil {
				t.Fatal(err)
			}
			defer in.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_, err = in.RunContext(ctx)
			if ctx.Err() != nil {
				t.Fatalf("no end after 10 s:\n%s\n%s", src, out.String())
			}
			return out.String(), err
		}
		out, err := run()
		var ke *kukel.Error
		if err != nil && (!errors.As(err, &ke) || ke.Kind != "DeadlockError" && ke.Kind != "StepLimitError") {
			t.Fatalf("%v\n%s\n%s", err, src, out)
		}
		out2, err2 := run()
		if out2 != out || fmt.Sprint(err2) != fmt.Sprint(err) {
			t.Fatalf("two runs differ:\n%s\n%v\n%s\n%v\n%s", src, err, out, err2, out2)
		}
		if msg := checkDeliveries(out); msg != "" {
			t.Fatalf("%s\n%s\n%s", msg, src, out)
		}
	})
}

// schedulerProgram makes the program of the bytes, and whether Run waits
// for the tasks (Options.WaitTasks). Each byte that is read past the end
// is 0. Lines it prints, with me the task (0: main; 100+: spawned by a
// step): "me s c v" before a send of v on channel c, "me r c v" after a
// recv, "me a i v" after an alt (i the channel's index), "me f c v" in a
// for loop over a channel, "me E k kind" for an exception of step k.
func schedulerProgram(data []byte) (string, bool) {
	next := func() int {
		if len(data) == 0 {
			return 0
		}
		b := data[0]
		data = data[1:]
		return int(b)
	}
	nChans := 1 + next()%3
	var caps []string
	for range nChans {
		caps = append(caps, fmt.Sprintf("task::chan(%d)", next()%3))
	}
	nTasks := 1 + next()%4
	wait := next()%2 == 1
	leaves := 100
	step := func(me, k int) string {
		op := next()
		c := (op / 16) % nChans
		ch := fmt.Sprintf("chans[%d]", c)
		v := me*1000 + k
		switch op % 11 {
		case 0:
			return fmt.Sprintf(`println(me, "s", %d, %d); %s->send(%d);`, c, v, ch, v)
		case 1:
			return fmt.Sprintf(`println(me, "r", %d, %s->recv());`, c, ch)
		case 2:
			return ch + "->close();"
		case 3:
			return "task::pass();"
		case 4:
			return "task::sleep(0);"
		case 5:
			timeout := ""
			if op/16%2 == 1 {
				timeout = ", 0"
			}
			return fmt.Sprintf(`local a = task::alt(chans%s); println(me, "a", a[0], a[1]);`, timeout)
		case 6:
			return fmt.Sprintf("tasks[%d]->cancel();", (op/16)%nTasks)
		case 7:
			return fmt.Sprintf("tasks[%d]->join();", (op/16)%nTasks)
		case 8:
			return fmt.Sprintf(`local n = 0; for (local x in %s) { println(me, "f", %d, x); if (++n == 2) break; }`, ch, c)
		case 10: // a wait in place, inside a call from Go
			return fmt.Sprintf(`sort([2, 1], fn(x, y) { println(me, "r", %d, %s->recv()); return x < y; });`, c, ch)
		default:
			leaves++
			w := leaves*1000 + k
			if op/16%2 == 0 {
				return fmt.Sprintf(`task::spawn(fn(me) { println(me, "s", %d, %d); %s->send(%d); }, %d);`, c, w, ch, w, leaves)
			}
			return fmt.Sprintf(`task::spawn(fn(me) { println(me, "r", %d, %s->recv()); }, %d);`, c, ch, leaves)
		}
	}
	body := func(me int) string {
		var b strings.Builder
		// A task ends at its CancelledError; main, which no step cancels,
		// goes on after one (of a task it joins).
		rethrow := ` if (e->kind == "CancelledError") throw e;`
		if me == 0 {
			rethrow = ""
		}
		for k := range next() % 8 {
			fmt.Fprintf(&b, "    try { %s } catch (e) { println(me, \"E\", %d, e->kind);%s }\n", step(me, k), k, rethrow)
		}
		return b.String()
	}
	var b strings.Builder
	b.WriteString("use task;\nglobal chans, tasks = [];\n")
	for i := 1; i <= nTasks; i++ {
		fmt.Fprintf(&b, "t%d(me) {\n%s}\n", i, body(i))
	}
	fmt.Fprintf(&b, "main() {\n    chans = [%s];\n", strings.Join(caps, ", "))
	for i := 1; i <= nTasks; i++ {
		fmt.Fprintf(&b, "    push(tasks, task::spawn(t%d, %d));\n", i, i)
	}
	b.WriteString("    local me = 0;\n")
	b.WriteString(body(0))
	b.WriteString(`    for (local t in tasks) {
        try { t->join(); } catch (e) { println(0, "J", t->id(), e->kind); }
    }
}
`)
	return b.String(), wait
}

// checkDeliveries checks what the channels delivered (see schedulerProgram):
// each value received on a channel was sent on it, and received once; and
// the values one task received from a channel come in the order their
// sends started (across tasks the order of the lines is that in which the
// receivers ran on, not that of the deliveries). It gives what is wrong,
// or "".
func checkDeliveries(out string) string {
	type key struct{ c, me string }
	sent := map[string][]string{} // by channel, in the order the sends started
	got := map[key][]string{}     // by channel and receiver
	seen := map[[2]string]bool{}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) != 4 {
			continue
		}
		switch f[1] {
		case "s":
			sent[f[2]] = append(sent[f[2]], f[3])
		case "r", "a", "f":
			if f[3] == "nil" {
				continue
			}
			if seen[[2]string{f[2], f[3]}] {
				return fmt.Sprintf("channel %s gave %s twice", f[2], f[3])
			}
			seen[[2]string{f[2], f[3]}] = true
			k := key{f[2], f[0]}
			got[k] = append(got[k], f[3])
		}
	}
	for k, vs := range got {
		i := 0
		for _, v := range vs {
			j := slices.Index(sent[k.c][i:], v)
			if j < 0 {
				return fmt.Sprintf("channel %s gave task %s %s, which was not sent on it after the values before it (%v of %v)", k.c, k.me, v, vs, sent[k.c])
			}
			i += j + 1
		}
	}
	return ""
}
