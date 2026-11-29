package fsmod

// Open files (TODO.md Q83): fs::open gives an fs::File to read and write a
// piece at a time; fs::stdin(), fs::stdout() and fs::stderr() give the
// program's standard streams as such objects, and fs::memory() a file in
// memory (Q96).
//
//	with (local log = fs::open("app.log", "a")) log->println(time::now(), "started");
//
// Reads and writes are buffered. A file the program did not close is
// closed when its program ends (VM.End calls openFiles.End).

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/maarten-boot/kukel/internal/native"
	"github.com/maarten-boot/kukel/internal/value"
)

// File is the class fs::File. It has no constructor: files come from
// fs::open and the standard streams.
var File = &native.Class{
	Name: "File",
	Methods: map[string]value.NativeMethod{
		"readline": method("readline", 0, 0, readline),
		"read":     method("read", 0, 1, read),
		"write":    method("write", 1, -1, write),
		"print":    method("print", 0, -1, printer("")),
		"println":  method("println", 0, -1, printer("\n")),
		"seek":     method("seek", 1, 2, seek),
		"tell":     method("tell", 0, 0, tell),
		"truncate": method("truncate", 0, 1, truncate),
		"lock":     method("lock", 0, 2, lock),
		"unlock":   method("unlock", 0, 0, unlock),
		"flush":    method("flush", 0, 0, flush),
		"close":    method("close", 0, 0, closeFile),
		"iter":     method("iter", 0, 0, lines),
		"text":     method("text", 0, 0, text),
		"closed": method("closed", 0, 0, func(a native.Args, env value.Env, f *file) (value.Value, error) {
			return value.MakeBool(f.closed), nil
		}),
		"name": method("name", 0, 0, func(a native.Args, env value.Env, f *file) (value.Value, error) {
			if f.mem != nil {
				return value.NilValue, nil
			}
			return value.MakeString(f.name), nil
		}),
		"mode": method("mode", 0, 0, func(a native.Args, env value.Env, f *file) (value.Value, error) {
			return value.MakeString(f.mode), nil
		}),
	},
	Show: func(o *value.ObjectObj) string {
		f := o.State.(*file)
		switch {
		case f.std != 0:
			return "fs::File(" + f.name + ")"
		case f.mem != nil && f.closed:
			return "fs::File(<memory>, closed)"
		case f.mem != nil:
			return fmt.Sprintf("fs::File(<memory>, %d bytes)", len(f.mem.data))
		case f.closed:
			return fmt.Sprintf("fs::File(%q, closed)", f.name)
		}
		return fmt.Sprintf("fs::File(%q, %q)", f.name, f.mode)
	},
}

// The standard streams (file.std).
const (
	stdin = 1 + iota
	stdout
	stderr
)

// handle is what a file reads, writes and moves in: an *os.File, or a
// memFile.
type handle interface {
	io.ReadWriteSeeker
	Truncate(size int64) error
	Close() error
}

// file is the Go part of an fs::File.
type file struct {
	name, mode    string
	std           int // 0, or stdin, stdout, stderr
	f             handle
	mem           *memFile      // the file of fs::memory, or nil
	r             *bufio.Reader // nil when not open for reading
	w             *bufio.Writer // nil when not open for writing (and for the standard streams)
	env           value.Env     // of a standard stream: the interpreter whose streams it uses
	reads, writes bool          // open for reading, for writing
	waits         bool          // reading is a wait: standard input, a pipe, a terminal, a device
	pipe          bool          // a pipe to a program (NewPipe): each write goes out at once
	closed        bool
	locked        string      // "", "shared" or "exclusive"
	open          *openFiles  // the interpreter's open files
	self          value.Value // the fs::File object

	// A task that reads a file that waits (a pipe, a terminal) reads on a
	// goroutine while other tasks run (native.Await): reading marks it,
	// and what it read for a task that was cancelled meanwhile is kept
	// for the next read.
	reading native.Busy
	locking native.Busy // a task waits for its lock on a goroutine
	kept    string
	hasKept bool
}

// modes are the modes of fs::open, with the flags of each.
var modes = map[string]int{
	"r":  os.O_RDONLY,
	"r+": os.O_RDWR,
	"w":  os.O_WRONLY | os.O_CREATE | os.O_TRUNC,
	"w+": os.O_RDWR | os.O_CREATE | os.O_TRUNC,
	"a":  os.O_WRONLY | os.O_CREATE | os.O_APPEND,
	"a+": os.O_RDWR | os.O_CREATE | os.O_APPEND,
	"x":  os.O_WRONLY | os.O_CREATE | os.O_EXCL,
	"x+": os.O_RDWR | os.O_CREATE | os.O_EXCL,
}

const bufSize = 64 << 10

// fs::open(path [, mode]): an fs::File.
func open(env value.Env, args []value.Value) (value.Value, error) {
	a, err := native.Check("fs::open", args, 1, 2)
	if err != nil {
		return value.NilValue, err
	}
	path, err := a.String(0)
	if err != nil {
		return value.NilValue, err
	}
	mode := "r"
	if a.Has(1) {
		if mode, err = a.String(1); err != nil {
			return value.NilValue, err
		}
	}
	flags, ok := modes[mode]
	if !ok {
		return value.NilValue, a.Errorf(value.ValueError, `the mode %q is not one of "r", "w", "a" and "x", with or without "+"`, mode)
	}
	var osf *os.File
	if info, err := os.Stat(path); err == nil && info.Mode()&fs.ModeNamedPipe != 0 {
		// Opening a FIFO waits for its other end; other tasks run meanwhile.
		v, err := native.Await(env, nil, func() (value.Value, error) {
			osf, err := os.OpenFile(path, openFlags(mode, flags), 0o644)
			return value.MakeInternal(&fifoOpened{osf, err}), nil
		}, func(v value.Value) { // the task was cancelled meanwhile
			if o := v.Obj().(*fifoOpened); o.err == nil {
				o.f.Close()
			}
		})
		if err != nil {
			return value.NilValue, err // the task waits, or was cancelled
		}
		o := v.Obj().(*fifoOpened)
		if o.err != nil {
			return value.NilValue, ioError(a, o.err)
		}
		osf = o.f
	} else if osf, err = os.OpenFile(path, openFlags(mode, flags), 0o644); err != nil {
		return value.NilValue, ioError(a, err)
	}
	info, err := osf.Stat()
	if err == nil && info.IsDir() {
		err = &fs.PathError{Op: "open", Path: path, Err: errors.New("is a directory")}
	}
	if err != nil {
		osf.Close()
		return value.NilValue, ioError(a, err)
	}
	return newFile(env, path, mode, osf, !info.Mode().IsRegular()), nil
}

// fifoOpened is the end of opening a FIFO on a goroutine (native.Await).
type fifoOpened struct {
	f   *os.File
	err error
}

// lockResult is the end of waiting for a lock on a goroutine.
type lockResult struct {
	ok, held bool // got it; holds a lock (the old one, if it did not get it)
	err      error
}

// newFile makes the fs::File of osf, opened as mode, and counts it among
// the interpreter's open files.
func newFile(env value.Env, name, mode string, osf *os.File, waits bool) value.Value {
	f := &file{name: name, mode: mode, f: osf, waits: waits,
		reads: mode[0] == 'r' || len(mode) == 2, writes: mode[0] != 'r' || len(mode) == 2}
	if f.reads {
		f.r = bufio.NewReaderSize(osf, bufSize)
	}
	if f.writes {
		f.w = bufio.NewWriterSize(osf, bufSize)
	}
	f.open = opened(env)
	f.open.files[f] = struct{}{}
	f.self = File.Object(f)
	return f.self
}

// NewPipe makes the fs::File of a pipe to or from a program the module
// process started: mode "r" reads what it writes, "w" writes to it, each
// write at once. It is one of the interpreter's open files, closed when
// the program ends if it is still open.
func NewPipe(env value.Env, name, mode string, osf *os.File) value.Value {
	v := newFile(env, name, mode, osf, true)
	v.AsObject().State.(*file).pipe = true
	return v
}

// Reader gives the reader of an fs::File open for reading (with what it
// has buffered), for a module that reads it in its own goroutine from now
// on (process: onlines); nil when it is not open for reading or closed.
func Reader(v value.Value) *bufio.Reader {
	if f, ok := v.AsObject().State.(*file); ok && f.reads && !f.closed {
		return f.r
	}
	return nil
}

// Close closes an fs::File (again: nothing), as f->close() does.
func Close(v value.Value) error {
	if f, ok := v.AsObject().State.(*file); ok {
		return f.close()
	}
	return nil
}

// fs::memory([text]): an fs::File in memory, open for reading and writing
// ("r+"), that holds text at first; f->text() gives what it holds.
func memory(env value.Env, args []value.Value) (value.Value, error) {
	a, err := native.Check("fs::memory", args, 0, 1)
	if err != nil {
		return value.NilValue, err
	}
	m := &memFile{}
	if a.Has(0) {
		s, err := a.String(0)
		if err != nil {
			return value.NilValue, err
		}
		m.data = []byte(s)
	}
	f := &file{name: "<memory>", mode: "r+", f: m, mem: m, reads: true, writes: true}
	f.r = bufio.NewReaderSize(m, bufSize)
	f.w = bufio.NewWriterSize(m, bufSize)
	f.self = File.Object(f)
	return f.self, nil
}

// memFile is the handle of a file in memory.
type memFile struct {
	data []byte
	pos  int64
}

func (m *memFile) Read(p []byte) (int, error) {
	if m.pos >= int64(len(m.data)) {
		return 0, io.EOF
	}
	n := copy(p, m.data[m.pos:])
	m.pos += int64(n)
	return n, nil
}

func (m *memFile) Write(p []byte) (int, error) {
	if end := m.pos + int64(len(p)); end > int64(len(m.data)) {
		m.data = append(m.data, make([]byte, end-int64(len(m.data)))...) // past the end: zero bytes between, as a file
	}
	copy(m.data[m.pos:], p)
	m.pos += int64(len(p))
	return len(p), nil
}

func (m *memFile) Seek(off int64, whence int) (int64, error) {
	switch whence {
	case io.SeekCurrent:
		off += m.pos
	case io.SeekEnd:
		off += int64(len(m.data))
	}
	if off < 0 {
		return 0, errors.New("a position before the start")
	}
	m.pos = off
	return off, nil
}

func (m *memFile) Truncate(size int64) error {
	if size <= int64(len(m.data)) {
		m.data = m.data[:size]
	} else {
		m.data = append(m.data, make([]byte, size-int64(len(m.data)))...)
	}
	return nil
}

func (m *memFile) Close() error { return nil }

// f->text(): what a file of fs::memory holds, also what was written after
// the position.
func text(a native.Args, env value.Env, f *file) (value.Value, error) {
	if f.mem == nil {
		return value.NilValue, a.Errorf(value.ValueError, "%s is not in memory (text() is for the files of fs::memory; read() reads a file)", f.name)
	}
	if err := f.w.Flush(); err != nil {
		return value.NilValue, ioError(a, err)
	}
	return value.MakeString(string(f.mem.data)), nil
}

// fs::temp([pattern [, dir]]): a new file, open "w+", named by pattern
// with its last * made random, in dir or the system's temporary directory.
// It stays until the program removes it.
func temp(env value.Env, args []value.Value) (value.Value, error) {
	a, pattern, dir, err := tempArgs("fs::temp", args)
	if err != nil {
		return value.NilValue, err
	}
	osf, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return value.NilValue, ioError(a, err)
	}
	return newFile(env, osf.Name(), "w+", osf, false), nil
}

// fs::tempdir([pattern [, dir]]): the path of a new directory, named as
// for fs::temp.
func tempdir(env value.Env, args []value.Value) (value.Value, error) {
	a, pattern, dir, err := tempArgs("fs::tempdir", args)
	if err != nil {
		return value.NilValue, err
	}
	path, err := os.MkdirTemp(dir, pattern)
	if err != nil {
		return value.NilValue, ioError(a, err)
	}
	return value.MakeString(path), nil
}

func tempArgs(name string, args []value.Value) (a native.Args, pattern, dir string, err error) {
	if a, err = native.Check(name, args, 0, 2); err != nil {
		return
	}
	pattern = "kukel-*"
	if a.Has(0) {
		if pattern, err = a.String(0); err != nil {
			return
		}
		if strings.ContainsAny(pattern, `/`+string(os.PathSeparator)) {
			err = a.Errorf(value.ValueError, "the pattern %q has a path separator (the directory is the second argument)", pattern)
			return
		}
	}
	if a.Has(1) {
		dir, err = a.String(1)
	}
	return
}

type stdKey int

// standard makes fs::stdin(), fs::stdout() and fs::stderr(): the same
// object each time in one interpreter.
func standard(which int, name string) native.Func {
	return func(env value.Env, args []value.Value) (value.Value, error) {
		if _, err := native.Check("fs::"+name, args, 0, 0); err != nil {
			return value.NilValue, err
		}
		return env.Local(stdKey(which), func() any {
			f := &file{name: "<" + name + ">", mode: "w", std: which, env: env, writes: true}
			if which == stdin {
				f.mode, f.r, f.reads, f.writes, f.waits = "r", env.Stdin(), true, false, true
			}
			f.self = File.Object(f)
			return f.self
		}).(value.Value), nil
	}
}

type openKey struct{}

// openFiles are the files an interpreter opened and did not close.
type openFiles struct {
	files map[*file]struct{}
}

func opened(env value.Env) *openFiles {
	return env.Local(openKey{}, func() any { return &openFiles{files: map[*file]struct{}{}} }).(*openFiles)
}

// End closes the files the program left open, when it ends (VM.End), in
// the order of their names; it gives the first failure.
func (o *openFiles) End() error {
	fs := make([]*file, 0, len(o.files))
	for f := range o.files {
		fs = append(fs, f)
	}
	sort.Slice(fs, func(i, j int) bool { return fs[i].name < fs[j].name })
	var first error
	for _, f := range fs {
		if err := f.close(); err != nil && first == nil {
			first = errors.New(native.IOMessage(err))
		}
	}
	return first
}

// method makes a member function of fs::File that checks its arguments
// and, except for close, closed, name and mode, that the file is open.
func method(name string, min, max int, fn func(a native.Args, env value.Env, f *file) (value.Value, error)) value.NativeMethod {
	full := "fs::File::" + name
	anyTime := name == "close" || name == "closed" || name == "name" || name == "mode"
	return func(env value.Env, this *value.ObjectObj, args []value.Value) (value.Value, error) {
		a, err := native.Check(full, args, min, max)
		if err != nil {
			return value.NilValue, err
		}
		f := this.State.(*file)
		if f.closed && !anyTime {
			return value.NilValue, a.Errorf(value.ValueError, "%s is closed", f.name)
		}
		if f.reading.Held() && !anyTime && name != "readline" && name != "read" && name != "iter" {
			return value.NilValue, a.Errorf(value.ValueError, "%s: a task is reading it", f.name)
		}
		if f.locking.Held() && !anyTime && name != "lock" {
			return value.NilValue, a.Errorf(value.ValueError, "%s: a task waits for its lock", f.name)
		}
		return fn(a, env, f)
	}
}

// reader is the file's reader, after what was written is written out.
func (f *file) reader(a native.Args) (*bufio.Reader, error) {
	if !f.reads {
		return nil, a.Errorf(value.ValueError, "%s is not open for reading", f.name)
	}
	if f.w != nil && f.w.Buffered() > 0 {
		if err := f.w.Flush(); err != nil {
			return nil, ioError(a, err)
		}
	}
	return f.r, nil
}

// put writes s, after giving back what was read ahead.
func (f *file) put(a native.Args, s string) error {
	if !f.writes {
		return a.Errorf(value.ValueError, "%s is not open for writing", f.name)
	}
	var err error
	switch f.std {
	case stdout:
		_, err = io.WriteString(f.env.Stdout(), s)
	case stderr:
		if fl, ok := f.env.Stdout().(interface{ Flush() error }); ok {
			fl.Flush() // in order with what was printed, as eprint
		}
		_, err = io.WriteString(f.env.Stderr(), s)
	default:
		if f.r != nil && f.r.Buffered() > 0 && !f.waits { // (a pipe or terminal reads and writes apart: nothing to give back)
			if _, err := f.f.Seek(-int64(f.r.Buffered()), io.SeekCurrent); err != nil {
				return ioError(a, err)
			}
			f.r.Reset(f.f)
		}
		if _, err = f.w.WriteString(s); err == nil && f.pipe {
			err = f.w.Flush() // the program reads it now, not when 64 KiB have gathered
		}
	}
	if err != nil {
		return ioError(a, err)
	}
	return nil
}

// f->readline(): the next line without its line ending, or nil at the end.
func readline(a native.Args, env value.Env, f *file) (value.Value, error) {
	r, err := f.reader(a)
	if err != nil {
		return value.NilValue, err
	}
	var line string
	switch {
	case f.std == stdin: // shared with the built-in readline; other tasks run while it waits
		var wait error
		if line, err, wait = native.StdinLine(env); wait != nil {
			return value.NilValue, wait // the task waits, or was cancelled
		}
	case f.hasKept: // read for a task that was cancelled
		line, f.kept, f.hasKept = f.kept, "", false
	case f.waits: // a pipe or terminal: other tasks run while it waits
		v, wait := native.Await(env, &f.reading, func() (value.Value, error) {
			line, err := r.ReadString('\n')
			return value.MakeInternal(&got{line, err}), nil
		}, func(v value.Value) {
			if g := v.Obj().(*got); g.text != "" {
				f.kept, f.hasKept = g.text, true
			}
		})
		if wait != nil {
			return value.NilValue, wait // the task waits, or was cancelled
		}
		g := v.Obj().(*got)
		line, err = g.text, g.err
	default:
		line, err = r.ReadString('\n')
	}
	if err != nil && err != io.EOF {
		return value.NilValue, ioError(a, err)
	}
	if err == io.EOF && line == "" {
		return value.NilValue, nil
	}
	line = strings.TrimSuffix(line, "\n") // as the built-in readline
	line = strings.TrimSuffix(line, "\r")
	return value.MakeString(line), nil
}

// got is what a read on a goroutine got (native.Await).
type got struct {
	text string
	err  error
}

// f->iter(): a generator of the lines from where the file is, as readline
// reads them: for (local line in f).
func lines(a native.Args, env value.Env, f *file) (value.Value, error) {
	return native.Generator(env, "fs::File::iter", func() (value.Value, bool, error) {
		if f.closed {
			return value.NilValue, false, a.Errorf(value.ValueError, "%s is closed", f.name)
		}
		line, err := readline(a, env, f)
		return line, err == nil && !line.IsNil(), err
	})
}

// f->read([n]): up to n bytes, or the rest; nil at the end.
func read(a native.Args, env value.Env, f *file) (value.Value, error) {
	var src io.Reader
	r, err := f.reader(a)
	if err != nil {
		return value.NilValue, err
	}
	src = r
	if a.Has(0) {
		n, err := a.Int(0)
		if err != nil {
			return value.NilValue, err
		}
		if n < 0 {
			return value.NilValue, a.Errorf(value.ValueError, "a negative number of bytes (%d)", n)
		}
		if n == 0 {
			return value.MakeString(""), nil
		}
		src = io.LimitReader(r, n)
	}
	var pending string
	if f.std == stdin { // what a readline read for a task that did not take it comes first
		if pending, err = native.StdinPending(env); err != nil {
			return value.NilValue, err
		}
		if a.Has(0) && int64(len(pending)) >= a.V[0].AsInt() {
			n := a.V[0].AsInt()
			native.StdinUnread(env, pending[n:])
			return value.MakeString(pending[:n]), nil
		}
		if a.Has(0) {
			src = io.LimitReader(r, a.V[0].AsInt()-int64(len(pending)))
		}
	}
	if f.hasKept && f.std != stdin { // read for a task that was cancelled
		pending, f.kept, f.hasKept = f.kept, "", false
		if a.Has(0) && int64(len(pending)) >= a.V[0].AsInt() {
			n := a.V[0].AsInt()
			pending, f.kept, f.hasKept = pending[:n], pending[n:], len(pending) > int(n)
			return value.MakeString(pending), nil
		}
		if a.Has(0) {
			src = io.LimitReader(r, a.V[0].AsInt()-int64(len(pending)))
		}
	}
	var data []byte
	if f.waits && f.std != stdin { // a pipe or terminal: other tasks run while it waits
		v, wait := native.Await(env, &f.reading, func() (value.Value, error) {
			data, err := io.ReadAll(src)
			return value.MakeInternal(&got{string(data), err}), nil
		}, func(v value.Value) {
			if g := v.Obj().(*got); g.text != "" {
				f.kept, f.hasKept = g.text, true
			}
		})
		if wait != nil {
			return value.NilValue, wait // the task waits, or was cancelled
		}
		g := v.Obj().(*got)
		data, err = []byte(g.text), g.err
	} else {
		if f.waits {
			w := native.Wait(env)
			data, err = io.ReadAll(src)
			w.Done()
		} else {
			data, err = io.ReadAll(src)
		}
	}
	data = append([]byte(pending), data...)
	if err != nil {
		return value.NilValue, ioError(a, err)
	}
	if len(data) == 0 {
		return value.NilValue, nil
	}
	return value.MakeString(string(data)), nil
}

// f->write(s, ...): writes the strings; gives f.
func write(a native.Args, env value.Env, f *file) (value.Value, error) {
	for i := range a.V {
		if _, err := a.String(i); err != nil {
			return value.NilValue, err
		}
	}
	for _, v := range a.V {
		if err := f.put(a, v.AsString()); err != nil {
			return value.NilValue, err
		}
	}
	return f.self, nil
}

// printer makes f->print and f->println: the values as print shows them.
func printer(end string) func(a native.Args, env value.Env, f *file) (value.Value, error) {
	return func(a native.Args, env value.Env, f *file) (value.Value, error) {
		buf := make([]byte, 0, 64)
		for i, v := range a.V {
			if i > 0 {
				buf = append(buf, ' ')
			}
			if v.Kind() == value.String {
				buf = append(buf, v.AsString()...)
			} else {
				buf = append(buf, v.String()...)
			}
		}
		return value.NilValue, f.put(a, string(append(buf, end...)))
	}
}

// noPosition is the IOError of seek and tell on a standard stream.
func (f *file) noPosition(a native.Args) error {
	return a.Errorf(value.IOError, "%s: a standard stream has no position", f.name)
}

// f->seek(offset [, whence]): the new position.
func seek(a native.Args, env value.Env, f *file) (value.Value, error) {
	off, err := a.Int(0)
	if err != nil {
		return value.NilValue, err
	}
	whence := io.SeekStart
	if a.Has(1) {
		w, err := a.String(1)
		if err != nil {
			return value.NilValue, err
		}
		switch w {
		case "start":
		case "current":
			whence = io.SeekCurrent
		case "end":
			whence = io.SeekEnd
		default:
			return value.NilValue, a.Errorf(value.ValueError, `whence must be "start", "current" or "end", not %q`, w)
		}
	}
	if f.std != 0 {
		return value.NilValue, f.noPosition(a)
	}
	if f.w != nil {
		if err := f.w.Flush(); err != nil {
			return value.NilValue, ioError(a, err)
		}
	}
	if whence == io.SeekCurrent && f.r != nil {
		off -= int64(f.r.Buffered())
	}
	pos, err := f.f.Seek(off, whence)
	if err != nil {
		return value.NilValue, ioError(a, err)
	}
	if f.r != nil {
		f.r.Reset(f.f)
	}
	return value.MakeInt(pos), nil
}

// f->tell(): the position.
func tell(a native.Args, env value.Env, f *file) (value.Value, error) {
	if f.std != 0 {
		return value.NilValue, f.noPosition(a)
	}
	pos, err := f.position(a)
	if err != nil {
		return value.NilValue, err
	}
	return value.MakeInt(pos), nil
}

// f->flush(): writes out what is buffered.
func flush(a native.Args, env value.Env, f *file) (value.Value, error) {
	var err error
	switch {
	case f.std == stdout || f.std == stderr:
		for _, w := range []io.Writer{f.env.Stdout(), f.env.Stderr()} { // (native.Flush drops the error)
			if fl, ok := w.(interface{ Flush() error }); ok && err == nil {
				err = fl.Flush()
			}
		}
	case f.w != nil:
		err = f.w.Flush()
	}
	if err != nil {
		return value.NilValue, ioError(a, err)
	}
	return value.NilValue, nil
}

// f->close(): flushes and closes; a closed file is left alone, and a
// standard stream is only flushed.
func closeFile(a native.Args, env value.Env, f *file) (value.Value, error) {
	if f.std != 0 {
		return flush(a, env, f)
	}
	if err := f.close(); err != nil {
		return value.NilValue, ioError(a, err)
	}
	return value.NilValue, nil
}

// close closes the file once, writing out what is buffered first (and
// giving up its lock).
func (f *file) close() error {
	if f.closed {
		return nil
	}
	f.closed = true
	if f.open != nil { // (not for a file in memory)
		delete(f.open.files, f)
	}
	var err error
	if f.w != nil {
		err = f.w.Flush()
	}
	if f.locked != "" {
		f.locked = ""
		if uerr := unlockFile(f.f.(*os.File)); err == nil {
			err = uerr
		}
	}
	if cerr := f.f.Close(); err == nil {
		err = cerr
	}
	return err
}

// position is where the program is in the file: the system's position,
// less what was read ahead, after what is buffered is written out.
func (f *file) position(a native.Args) (int64, error) {
	if f.w != nil {
		if err := f.w.Flush(); err != nil { // (in append mode the position is known only after)
			return 0, ioError(a, err)
		}
	}
	pos, err := f.f.Seek(0, io.SeekCurrent)
	if err != nil {
		return 0, ioError(a, err)
	}
	if f.r != nil {
		pos -= int64(f.r.Buffered())
	}
	return pos, nil
}

// f->truncate([size]): cuts (or extends) the file to size bytes, by
// default to the position; the position stays.
func truncate(a native.Args, env value.Env, f *file) (value.Value, error) {
	if !f.writes {
		return value.NilValue, a.Errorf(value.ValueError, "%s is not open for writing", f.name)
	}
	if f.std != 0 {
		return value.NilValue, a.Errorf(value.IOError, "%s: a standard stream cannot be truncated", f.name)
	}
	pos, err := f.position(a)
	if err != nil {
		return value.NilValue, err
	}
	size := pos
	if a.Has(0) {
		if size, err = a.Int(0); err != nil {
			return value.NilValue, err
		}
		if size < 0 {
			return value.NilValue, a.Errorf(value.ValueError, "a negative size (%d)", size)
		}
	}
	if err := f.f.Truncate(size); err != nil {
		return value.NilValue, ioError(a, err)
	}
	if f.r != nil && f.r.Buffered() > 0 { // what was read ahead may be gone: read again from the position
		if _, err := f.f.Seek(pos, io.SeekStart); err != nil {
			return value.NilValue, ioError(a, err)
		}
		f.r.Reset(f.f)
	}
	return value.NilValue, nil
}

// f->lock([kind [, timeout]]): takes (or changes) the lock on the whole
// file, waiting until it is free, at most timeout seconds; whether it got
// it. A waiting flock cannot be interrupted, so it tries again and again,
// a little longer apart each time, and stops when the program is
// cancelled.
func lock(a native.Args, env value.Env, f *file) (value.Value, error) {
	kind := "exclusive"
	if a.Has(0) {
		var err error
		if kind, err = a.String(0); err != nil {
			return value.NilValue, err
		}
		if kind != "exclusive" && kind != "shared" {
			return value.NilValue, a.Errorf(value.ValueError, `the kind of lock must be "exclusive" or "shared", not %q`, kind)
		}
	}
	limit, timed := time.Duration(0), a.Has(1)
	if timed {
		var err error
		if limit, err = a.Seconds(1, "a usable timeout"); err != nil {
			return value.NilValue, err
		}
	}
	if f.std != 0 {
		return value.NilValue, a.Errorf(value.IOError, "%s: a standard stream cannot be locked", f.name)
	}
	if f.mem != nil {
		return value.NilValue, a.Errorf(value.ValueError, "a file in memory cannot be locked (no other program can see it)")
	}
	if v, err, again := native.Resumed(env); again { // the call again after waiting for the lock
		if err != nil {
			return value.NilValue, err // cancelled
		}
		return f.applyLock(a, env, kind, v.Obj().(*lockResult))
	}
	if f.locked == kind {
		return value.True, nil
	}
	// What was written before goes out first (a shared lock on Windows
	// stops even the holder from writing), and what was read ahead goes
	// back: under the lock, reading starts from the file as it is.
	if f.w != nil {
		if err := f.w.Flush(); err != nil {
			return value.NilValue, ioError(a, err)
		}
	}
	if f.r != nil && f.r.Buffered() > 0 {
		if _, err := f.f.Seek(-int64(f.r.Buffered()), io.SeekCurrent); err != nil {
			return value.NilValue, ioError(a, err)
		}
		f.r.Reset(f.f)
	}
	try := func() (bool, error) {
		ok, kept, err := tryLock(f.f.(*os.File), kind == "exclusive", f.locked != "")
		switch {
		case ok:
			f.locked = kind
		case !kept:
			f.locked = "" // a failed change of kind that lost the old lock
		}
		if err != nil {
			return false, ioError(a, err)
		}
		return ok, nil
	}
	if ok, err := try(); ok || err != nil || (timed && limit == 0) {
		return value.MakeBool(ok), err
	}
	// Try again and again on a goroutine, while other tasks run.
	osf, exclusive, held, done := f.f.(*os.File), kind == "exclusive", f.locked != "", env.Done()
	v, err := native.Await(env, &f.locking, func() (value.Value, error) {
		deadline := time.Now().Add(limit)
		for pause := time.Millisecond; ; pause = min(2*pause, 50*time.Millisecond) {
			if timed {
				if left := time.Until(deadline); left <= 0 {
					return value.MakeInternal(&lockResult{held: held}), nil
				} else if pause > left {
					pause = left
				}
			}
			select {
			case <-time.After(pause):
			case <-done: // the program was cancelled
				return value.MakeInternal(&lockResult{held: held}), nil
			}
			ok, kept, err := tryLock(osf, exclusive, held)
			held = ok || kept && held
			if ok || err != nil {
				return value.MakeInternal(&lockResult{ok, held, err}), nil
			}
		}
	}, func(v value.Value) { // the task was cancelled: the file is as the waiting left it
		if r := v.Obj().(*lockResult); r.ok {
			f.locked = kind
		} else if !r.held {
			f.locked = ""
		}
	})
	if err != nil {
		return value.NilValue, err // the task waits, or was cancelled
	}
	return f.applyLock(a, env, kind, v.Obj().(*lockResult))
}

// applyLock takes in what waiting for a lock of kind ended with.
func (f *file) applyLock(a native.Args, env value.Env, kind string, r *lockResult) (value.Value, error) {
	switch {
	case r.ok:
		f.locked = kind
	case !r.held:
		f.locked = "" // a failed change of kind that lost the old lock
	}
	if r.err != nil {
		return value.NilValue, ioError(a, r.err)
	}
	if err := env.Err(); err != nil {
		return value.NilValue, err
	}
	return value.MakeBool(r.ok), nil
}

// f->unlock(): writes out what is buffered (written under the lock), then
// gives up the lock (none: nothing).
func unlock(a native.Args, env value.Env, f *file) (value.Value, error) {
	if f.locked == "" {
		return value.NilValue, nil
	}
	var err error
	if f.w != nil {
		err = f.w.Flush()
	}
	f.locked = ""
	if uerr := unlockFile(f.f.(*os.File)); err == nil {
		err = uerr
	}
	if err != nil {
		return value.NilValue, ioError(a, err)
	}
	return value.NilValue, nil
}
