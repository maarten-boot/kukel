//go:build !no9p

package p9mod

import (
	"errors"
	"io/fs"
	"net"

	"github.com/hugelgupf/p9/linux"
	"os"
	"sort"
	"strconv"
	"time"

	"github.com/maarten-boot/kukel/internal/modules/fsmod"
	"github.com/maarten-boot/kukel/internal/modules/timemod"
	"github.com/maarten-boot/kukel/internal/native"
	"github.com/maarten-boot/kukel/internal/value"
)

// NetError is the kind of the exceptions for network problems: a server
// that cannot be reached, an address that cannot be listened on.
const NetError = "NetError"

// Client is the class p9::Client: what p9::dial gives.
var Client = &native.Class{Name: "Client"}

// Tree is the class p9::Tree: the directories and files a server serves.
var Tree = &native.Class{Name: "Tree"}

// Disk is the class p9::Disk: a directory of the local disk, for
// p9::serve and Tree::mount.
var Disk = &native.Class{Name: "Disk"}

// Server is the class p9::Server: what p9::serve gives.
var Server = &native.Class{Name: "Server"}

func init() {
	Client.Methods = map[string]value.NativeMethod{
		"version": clientMethod("version", 0, 0, func(a native.Args, c *client) (value.Value, error) {
			return value.MakeString(c.r.version()), nil
		}),
		"readdir": clientPathMethod("readdir", 1, func(a native.Args, c *client, p string) (value.Value, error) {
			v, err := c.do(func() (any, error) { return c.r.readdir(p) }, nil)
			if err != nil {
				return value.NilValue, c.fail(a, p, err)
			}
			es := v.([]entry)
			sort.Slice(es, func(i, j int) bool { return es[i].name < es[j].name })
			out := make([]value.Value, len(es))
			for i, e := range es {
				out[i] = e.value()
			}
			return value.MakeVector(out), nil
		}),
		"stat": clientPathMethod("stat", 1, func(a native.Args, c *client, p string) (value.Value, error) {
			v, err := c.do(func() (any, error) { return c.r.stat(p) }, nil)
			if err != nil {
				return value.NilValue, c.fail(a, p, err)
			}
			return v.(entry).value(), nil
		}),
		"exists": clientPathMethod("exists", 1, func(a native.Args, c *client, p string) (value.Value, error) {
			_, err := c.do(func() (any, error) { return c.r.stat(p) }, nil)
			switch {
			case err == nil:
				return value.MakeBool(true), nil
			case notFound(err) && !c.closed:
				return value.MakeBool(false), nil
			}
			return value.NilValue, c.fail(a, p, err)
		}),
		"read": clientPathMethod("read", 1, func(a native.Args, c *client, p string) (value.Value, error) {
			v, err := c.do(func() (any, error) { return c.r.read(p) }, nil)
			if err != nil {
				return value.NilValue, c.fail(a, p, err)
			}
			return value.MakeString(string(v.([]byte))), nil
		}),
		"write": clientPathMethod("write", 2, func(a native.Args, c *client, p string) (value.Value, error) {
			data, err := a.String(1)
			if err != nil {
				return value.NilValue, err
			}
			if _, err := c.do(func() (any, error) { return nil, c.r.write(p, []byte(data)) }, nil); err != nil {
				return value.NilValue, c.fail(a, p, err)
			}
			return value.NilValue, nil
		}),
		"mkdir": clientPathMethod("mkdir", 1, func(a native.Args, c *client, p string) (value.Value, error) {
			if _, err := c.do(func() (any, error) { return nil, c.r.mkdir(p) }, nil); err != nil {
				return value.NilValue, c.fail(a, p, err)
			}
			return value.NilValue, nil
		}),
		"rename": clientPathMethod("rename", 2, func(a native.Args, c *client, p string) (value.Value, error) {
			to, err := a.String(1)
			if err != nil {
				return value.NilValue, err
			}
			if len(names(to)) == 0 { // as for the source (clientPathMethod)
				return value.NilValue, a.Errorf(value.IOError, "%s: %s", to, topRefused)
			}
			if _, err := c.do(func() (any, error) { return nil, c.r.rename(p, to) }, nil); err != nil {
				return value.NilValue, c.fail(a, p+" -> "+to, err)
			}
			return value.NilValue, nil
		}),
		"remove": clientPathMethod("remove", 1, func(a native.Args, c *client, p string) (value.Value, error) {
			if _, err := c.do(func() (any, error) { return nil, c.r.remove(p) }, nil); err != nil {
				return value.NilValue, c.fail(a, p, err)
			}
			return value.NilValue, nil
		}),
		"close": clientMethod("close", 0, 0, func(a native.Args, c *client) (value.Value, error) {
			if !c.closed {
				c.closed = true
				c.r.close()
			}
			return value.NilValue, nil
		}),
		"closed": clientMethod("closed", 0, 0, func(a native.Args, c *client) (value.Value, error) {
			return value.MakeBool(c.closed), nil
		}),
	}
	Client.Show = func(o *value.ObjectObj) string {
		c := o.State.(*client)
		if c.closed {
			return "p9::Client(" + c.url + ", closed)"
		}
		return "p9::Client(" + c.url + ", " + c.r.version() + ")"
	}

	Tree.New = newTree9
	Tree.Methods = map[string]value.NativeMethod{
		"file":   treeMethod("file", 2, 3, treeFile),
		"dir":    treeMethod("dir", 1, 1, treeDir),
		"remove": treeMethod("remove", 1, 1, treeRemove),
		"mount":  treeMethod("mount", 2, 2, treeMount),
	}
	Tree.Show = func(o *value.ObjectObj) string {
		t := o.State.(*tree)
		t.mu.Lock()
		defer t.mu.Unlock()
		if t.files == 1 {
			return "p9::Tree(1 file)"
		}
		return "p9::Tree(" + strconv.Itoa(t.files) + " files)"
	}

	Disk.Show = func(o *value.ObjectObj) string {
		d := o.State.(*disk)
		if d.readonly {
			return "p9::Disk(" + d.dir + ", read-only)"
		}
		return "p9::Disk(" + d.dir + ")"
	}

	Server.Methods = map[string]value.NativeMethod{
		"endpoint": func(env value.Env, this *value.ObjectObj, args []value.Value) (value.Value, error) {
			if _, err := native.Check("p9::Server::endpoint", args, 0, 0); err != nil {
				return value.NilValue, err
			}
			return value.MakeString(this.State.(*server).endpoint), nil
		},
		"close": func(env value.Env, this *value.ObjectObj, args []value.Value) (value.Value, error) {
			if _, err := native.Check("p9::Server::close", args, 0, 0); err != nil {
				return value.NilValue, err
			}
			this.State.(*server).close()
			return value.NilValue, nil
		},
		"closed": func(env value.Env, this *value.ObjectObj, args []value.Value) (value.Value, error) {
			if _, err := native.Check("p9::Server::closed", args, 0, 0); err != nil {
				return value.NilValue, err
			}
			s := this.State.(*server)
			s.mu.Lock()
			defer s.mu.Unlock()
			return value.MakeBool(s.closed), nil
		},
	}
	Server.Show = func(o *value.ObjectObj) string {
		s := o.State.(*server)
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.closed {
			return "p9::Server(" + s.endpoint + ", closed)"
		}
		return "p9::Server(" + s.endpoint + ")"
	}

	native.Register(&native.Module{
		Name:    "p9",
		Doc:     "the 9P file protocol (9P2000 and 9P2000.L): a client, and a server of trees the program builds and of disk directories",
		Funcs:   map[string]native.Func{"dial": dial9, "serve": serve9, "disk": disk9},
		Classes: []*native.Class{Client, Tree, Disk, Server},
	})
}

// value is the map of an entry, as fs::stat gives it: name, size, dir,
// link, mode and time.
func (e entry) value() value.Value {
	m := value.NewMap()
	set := func(k string, v value.Value) { m.Set(value.MakeString(k), v) } // string keys cannot fail
	set("name", value.MakeString(e.name))
	set("size", value.MakeInt(int64(e.size)))
	set("dir", value.MakeBool(e.mode.IsDir()))
	set("link", value.MakeBool(e.mode&os.ModeSymlink != 0))
	set("mode", value.MakeString(fsmod.ModeString(e.mode)))
	set("time", timemod.Time.Object(e.mtime))
	return value.MakeMap(m)
}

func callable(v value.Value) bool {
	switch v.Kind() {
	case value.Function, value.Closure, value.Builtin, value.BoundMethod:
		return true
	}
	return false
}

// ----------------------------------------------------------------------
// The client

// client is the state of a p9::Client object.
type client struct {
	r      remote
	url    string
	l      *local
	closed bool
	busy   native.Busy // a task's request waits on a goroutine (do)
}

// p9::dial(url [, options]): connects to the 9P server at url
// ("tcp://host:port", "unix:///path"). The options (a map): "version"
// ("9P2000.L" or "9P2000"; without it 9P2000.L is tried first), "user"
// (for 9P2000; the user running the program), "aname" (the tree to attach
// to, when the server has several) and "timeout" (seconds to connect,
// default 10).
func dial9(env value.Env, args []value.Value) (value.Value, error) {
	a, err := native.Check("p9::dial", args, 1, 2)
	if err != nil {
		return value.NilValue, err
	}
	u, err := a.String(0)
	if err != nil {
		return value.NilValue, err
	}
	network, addr, err := address(u, false)
	if err != nil {
		return value.NilValue, a.Errorf(value.ValueError, "%q %v", u, err)
	}
	o := dialOptions{user: os.Getenv("USER"), timeout: 10 * time.Second}
	if o.user == "" {
		o.user, _ = owner()
	}
	if a.Has(1) {
		if err := dialOpts(a, &o); err != nil {
			return value.NilValue, err
		}
	}
	c := &client{url: u, l: localOf(env)}
	// When the program is cancelled, do returns while dial still runs: a
	// connection made after that is closed at once. One made for a task
	// that was cancelled meanwhile is closed too (drop).
	done := env.Done()
	v, err := c.do(func() (any, error) {
		got, err := dial(network, addr, o)
		if got != nil {
			select {
			case <-done:
				got.close()
				return nil, err
			default:
			}
		}
		return got, err
	}, func(v any) {
		if r, ok := v.(remote); ok && r != nil {
			r.close()
		}
	})
	if r, ok := v.(remote); ok {
		c.r = r
	}
	if err == native.ErrPark {
		return value.NilValue, err // the task waits
	}
	if err != nil {
		var refused *attachError
		switch {
		case env.Err() != nil:
			if c.r != nil {
				c.r.close()
			}
			return value.NilValue, err
		case errors.As(err, &refused):
			return value.NilValue, a.Errorf(value.IOError, "%s: the server refuses the attach to %q: %s", u, o.aname, clean(refused.err))
		}
		return value.NilValue, a.Errorf(NetError, "%s: %s", u, native.NetMessage(err))
	}
	return Client.Object(c), nil
}

func dialOpts(a native.Args, o *dialOptions) error {
	if a.V[1].Kind() != value.Map {
		return a.TypeError(1, "a map of options")
	}
	var bad error
	a.V[1].AsMap().Each(func(k, v value.Value) {
		if bad != nil {
			return
		}
		key := k.String()
		switch {
		case k.Kind() != value.String:
			bad = a.Errorf(value.ValueError, "an option is named by a string, not %s", k.Kind())
		case key == "timeout":
			if v.Kind() != value.Int && v.Kind() != value.Float {
				bad = a.Errorf(value.TypeError, "option timeout must be a number of seconds, not %s", v.Kind())
				return
			}
			secs := v.AsFloat()
			if v.Kind() == value.Int {
				secs = float64(v.AsInt())
			}
			if secs != secs || secs <= 0 {
				bad = a.Errorf(value.ValueError, "%s seconds is not a usable timeout", v.String())
				return
			}
			o.timeout = native.Duration(secs) // beyond about 292 years: no limit
		case key == "user" || key == "aname" || key == "version":
			if v.Kind() != value.String {
				bad = a.Errorf(value.TypeError, "option %s must be a string, not %s", key, v.Kind())
				return
			}
			s := v.AsString()
			switch key {
			case "user":
				o.user = s
			case "aname":
				o.aname = s
			default:
				if s != "9P2000" && s != "9P2000.L" {
					bad = a.Errorf(value.ValueError, "version %q: the versions are \"9P2000.L\" and \"9P2000\"", s)
					return
				}
				o.version = s
			}
		default:
			bad = a.Errorf(value.ValueError, "unknown option %q (the options are version, user, aname and timeout)", key)
		}
	})
	return bad
}

// do runs fn, which talks with the server, on a goroutine and waits for
// it, giving what fn gives. In a program with trees of its own (p9::Tree),
// the functions of those trees run meanwhile, on the interpreter's
// goroutine (their servers ask for them). Else the wait lets other tasks
// run (native.Await): the call comes again when fn is done, and do gives
// fn's result at once; drop, if not nil, gets a result whose task was
// cancelled meanwhile. When the program is cancelled, the connection is
// closed.
func (c *client) do(fn func() (any, error), drop func(any)) (any, error) {
	if c.l.trees > 0 {
		done := make(chan struct{})
		var v any
		var err error
		go func() {
			defer close(done)
			v, err = fn()
		}()
		if werr := c.l.wait(done); werr != nil {
			c.shut()
			return nil, werr
		}
		return v, err
	}
	env := c.l.env
	cancelled := env.Done()
	r, err := native.Await(env, &c.busy, func() (value.Value, error) {
		done := make(chan struct{})
		var d doResult
		go func() {
			defer close(done)
			d.v, d.err = fn()
		}()
		select {
		case <-done:
			return value.MakeInternal(&d), nil
		case <-cancelled: // the program was cancelled
			return value.NilValue, nil
		}
	}, func(v value.Value) {
		if d := v.Obj().(*doResult); drop != nil && d.err == nil {
			drop(d.v)
		}
	})
	if err != nil {
		return nil, err // the task waits, or was cancelled
	}
	if r.IsNil() || env.Err() != nil {
		c.shut()
		return nil, env.Err()
	}
	d := r.Obj().(*doResult)
	return d.v, d.err
}

// doResult is what fn of do gave.
type doResult struct {
	v   any
	err error
}

// shut closes the connection, when the program was cancelled.
func (c *client) shut() {
	if c.r != nil && !c.closed {
		c.closed = true
		c.r.close()
	}
}

// fail makes the exception for an error about path p: a refusal of the
// server is an IOError; a lost connection a NetError, and the client is
// closed.
func (c *client) fail(a native.Args, p string, err error) error {
	_, kukelError := err.(*value.Error)
	switch {
	case err == native.ErrPark || kukelError: // the task waits, or was cancelled (do)
		return err
	case c.l.env.Err() != nil: // cancelled: passed on as it is
		return err
	case c.closed:
		return a.Errorf(value.ValueError, "the client is closed")
	case lost(err):
		c.closed = true
		c.r.close()
		return a.Errorf(NetError, "%s: the connection is lost: %s", p, lostMessage(err))
	}
	return a.Errorf(value.IOError, "%s: %s", p, clean(err))
}

func clientMethod(name string, min, max int, fn func(a native.Args, c *client) (value.Value, error)) value.NativeMethod {
	full := "p9::Client::" + name
	always := name == "close" || name == "closed" || name == "version"
	return func(env value.Env, this *value.ObjectObj, args []value.Value) (value.Value, error) {
		a, err := native.Check(full, args, min, max)
		if err != nil {
			return value.NilValue, err
		}
		c := this.State.(*client)
		if c.closed && !always {
			return value.NilValue, a.Errorf(value.ValueError, "the client is closed")
		}
		return fn(a, c)
	}
}

// clientPathMethod is a member function whose first argument is a path on
// the server.
func clientPathMethod(name string, n int, fn func(a native.Args, c *client, p string) (value.Value, error)) value.NativeMethod {
	return clientMethod(name, n, n, func(a native.Args, c *client) (value.Value, error) {
		p, err := a.String(0)
		if err != nil {
			return value.NilValue, err
		}
		// The same answer in both versions (9P2000.L would not even ask).
		if changes[name] && len(names(p)) == 0 {
			return value.NilValue, a.Errorf(value.IOError, "%s: %s", p, topRefused)
		}
		return fn(a, c, p)
	})
}

const topRefused = "the top directory cannot be written, made, renamed or removed"

// changes are the member functions that change the file at their path.
var changes = map[string]bool{"write": true, "mkdir": true, "rename": true, "remove": true}

// ----------------------------------------------------------------------
// The tree and the server

func newTree9(env value.Env, this *value.ObjectObj, args []value.Value) (value.Value, error) {
	if _, err := native.Check("p9::Tree::Tree", args, 0, 0); err != nil {
		return value.NilValue, err
	}
	this.State = newTree(localOf(env))
	return value.NilValue, nil
}

func treeMethod(name string, min, max int, fn func(a native.Args, t *tree, p string) error) value.NativeMethod {
	full := "p9::Tree::" + name
	return func(env value.Env, this *value.ObjectObj, args []value.Value) (value.Value, error) {
		a, err := native.Check(full, args, min, max)
		if err != nil {
			return value.NilValue, err
		}
		p, err := a.String(0)
		if err != nil {
			return value.NilValue, err
		}
		t := this.State.(*tree)
		t.mu.Lock()
		defer t.mu.Unlock()
		if err := fn(a, t, p); err != nil {
			if e, ok := err.(*fsError); ok {
				return value.NilValue, a.Errorf(value.ValueError, "%s", e.msg)
			}
			return value.NilValue, err
		}
		return value.NilValue, nil
	}
}

// t->file(path, content [, write]): a file at path (directories above it
// are made). content is a string, or a function giving the string each
// time a client opens the file. write, a function, makes the file
// writable: when a client closes the file, write(data) gets what it wrote.
// A file already at path is replaced.
func treeFile(a native.Args, t *tree, p string) error {
	content := a.V[1]
	if content.Kind() != value.String && !callable(content) {
		return a.TypeError(1, "a string or a function")
	}
	write := value.NilValue
	if a.Has(2) && !a.V[2].IsNil() {
		if !callable(a.V[2]) {
			return a.TypeError(2, "a function")
		}
		write = a.V[2]
	}
	n, err := t.make(p, false)
	if err != nil {
		return err
	}
	n.data, n.read, n.write = "", value.NilValue, write
	if content.Kind() == value.String {
		n.data = content.AsString()
	} else {
		n.read = content
	}
	n.version++
	n.mtime = time.Now()
	return nil
}

// t->mount(path, disk): the directory of the disk appears at path (a file
// or directory already there is replaced; the directories above it are
// made).
func treeMount(a native.Args, t *tree, p string) error {
	st, err := a.Object(1, Disk)
	if err != nil {
		return err
	}
	ns := names(p)
	if len(ns) == 0 {
		if len(t.root.kids) > 0 {
			return errorf(linux.ENOTEMPTY, "the tree is not empty: mount at the top only on an empty tree")
		}
		t.root.disk, t.root.rel = st.(*disk), "."
		return nil
	}
	if old := t.at(p); old != nil {
		if err := t.remove(p); err != nil {
			return err
		}
	}
	n, err := t.make(p, true)
	if err != nil {
		return err
	}
	n.disk, n.rel, n.kids = st.(*disk), ".", nil
	return nil
}

// t->dir(path): a directory at path (and those above it).
func treeDir(a native.Args, t *tree, p string) error {
	_, err := t.make(p, true)
	return err
}

// t->remove(path): takes the file or directory at path (and all in it)
// out of the tree. Clients that have it open still read what they read.
func treeRemove(a native.Args, t *tree, p string) error {
	return t.remove(p)
}

// p9::serve(tree, url): serves the tree (or a disk directory) at url ("tcp://*:564", port 0 for
// a free port; "unix:///path"), in both versions, until the server is
// closed; events::run() keeps going meanwhile. Gives a p9::Server.
func serve9(env value.Env, args []value.Value) (value.Value, error) {
	a, err := native.Check("p9::serve", args, 2, 2)
	if err != nil {
		return value.NilValue, err
	}
	var t *tree
	switch {
	case Tree.Derived(a.V[0]):
		st, err := a.Object(0, Tree)
		if err != nil {
			return value.NilValue, err
		}
		t = st.(*tree)
		if t.local.env != env {
			return value.NilValue, a.Errorf(value.ValueError, "the tree belongs to another interpreter")
		}
	case Disk.Derived(a.V[0]):
		st, err := a.Object(0, Disk)
		if err != nil {
			return value.NilValue, err
		}
		t = newTree(localOf(env))
		t.root.disk, t.root.rel, t.root.kids = st.(*disk), ".", nil
	default:
		return value.NilValue, a.TypeError(0, "a p9::Tree or a p9::Disk")
	}
	u, err := a.String(1)
	if err != nil {
		return value.NilValue, err
	}
	network, addr, err := address(u, true)
	if err != nil {
		return value.NilValue, a.Errorf(value.ValueError, "%q %v", u, err)
	}
	ln, err := net.Listen(network, addr)
	if err != nil {
		return value.NilValue, a.Errorf(NetError, "%s: %s", u, native.NetMessage(err))
	}
	endpoint := u
	if network == "tcp" {
		endpoint = "tcp://" + ln.Addr().String()
	}
	return Server.Object(newServer(t, ln, endpoint)), nil
}

// p9::disk(dir [, options]): the directory dir of the local disk, for
// p9::serve and Tree::mount. Clients see what is in it, and only that.
// The option "readonly" (default true) set to false lets them change it:
// write, make, rename and remove files and directories.
func disk9(env value.Env, args []value.Value) (value.Value, error) {
	a, err := native.Check("p9::disk", args, 1, 2)
	if err != nil {
		return value.NilValue, err
	}
	dir, err := a.String(0)
	if err != nil {
		return value.NilValue, err
	}
	readonly := true
	if a.Has(1) {
		if a.V[1].Kind() != value.Map {
			return value.NilValue, a.TypeError(1, "a map of options")
		}
		var bad error
		a.V[1].AsMap().Each(func(k, v value.Value) {
			switch {
			case bad != nil:
			case k.Kind() != value.String || k.AsString() != "readonly":
				bad = a.Errorf(value.ValueError, "unknown option %q (the option is readonly)", k.String())
			case v.Kind() != value.Bool:
				bad = a.Errorf(value.TypeError, "option readonly must be true or false, not %s", v.Kind())
			default:
				readonly = v.AsBool()
			}
		})
		if bad != nil {
			return value.NilValue, bad
		}
	}
	d, err := openDisk(dir, readonly)
	if err != nil {
		// The directory and what went wrong, without Go's name of the
		// operation, as module fs gives them ("p9::disk: nope: no such
		// file or directory").
		var pe *fs.PathError
		if errors.As(err, &pe) {
			return value.NilValue, a.Errorf(value.IOError, "%s: %v", dir, pe.Err)
		}
		return value.NilValue, a.Errorf(value.IOError, "%s", native.IOMessage(err))
	}
	return Disk.Object(d), nil
}
