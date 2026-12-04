// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

// Making a VM, its settings, its memory and closing it.

import (
	"errors"
	"fmt"
	"math"
	"sync/atomic"
	"time"

	"github.com/liustack/beastjs/internal/hostmem"
)

// VM is a javascript realm, with its global object, and the runtime that runs
// it. Each VM has its own memory and its own globals.
//
// A VM runs one call at a time: one goroutine uses it at a time, and a pool
// passes VMs from one goroutine to another. A call that starts while another
// goroutine runs one in the VM panics, and leaves that call and the VM as
// they were. A Go function that javascript called may call the VM again on
// its goroutine. While javascript waits in such a function, a call of
// another goroutine cannot be told from one of the function and is not always
// caught: what happens then is undefined. A call stops when its context ends,
// which any goroutine may cancel (see [VM.Eval]).
type VM struct {
	// What stays after Close. intr is set when the VM is made and never
	// changes, so that the goroutines of async calls read it. use is who may
	// call into the VM now (claim in entry.go), read by any goroutine. keep is
	// the block of memory the Go functions of the VM borrow.
	intr    *interrupter
	use     atomic.Int32
	closed  bool
	closing bool
	keep    hostmem.Keep
	// overlap is set once a Go function that javascript called found
	// another goroutine in the VM (takeBack), to the value every method but
	// Close panics with from then on.
	overlap atomic.Pointer[overlapError]

	// What Close clears in one go.
	vmState
}

// vmState is the state of a VM that Close clears (closeEngine). A field that
// is to go with the VM when it closes belongs here.
type vmState struct {
	engineState

	// id is the VM's number in vms, by which a Builtin finds it.
	id uint32
	// timeout is the eval timeout, which the outermost enter arms.
	timeout time.Duration
	// memoryLimit is the limit of setMemoryLimit, 0 for none.
	memoryLimit uintptr
	// depth counts the calls into javascript in progress, and host the calls
	// of Go functions from javascript in progress.
	depth int
	host  int
	// claimAt is the count of entries (entered) of the call that claimed the
	// VM at this level of Go functions, 0 for none, and claimFrom the state
	// it puts back when it ends (claim in entry.go).
	claimAt   int
	claimFrom int32
	// elems counts the elements and properties the conversion of results
	// made (elemStop).
	elems uint
	// snap is the snapshot of results kept for the next call (result.go).
	snap *snapshot
	// panicked is the panic of a Go function that javascript called, for the
	// Go code that called javascript to go on with (repanic).
	panicked any
	// shared are the SharedBytecodes the VM loaded, each once, which it holds
	// until Close.
	shared []*SharedBytecode
	// readingRejections is set while UnhandledRejections reads.
	readingRejections bool
	// asyncCalls counts the calls of async Go functions in flight, from
	// their start to Await applying their results, asyncBytes what they
	// are charged toward the memory limit, and asyncHead links those that
	// started and are not applied (async.go). asyncDropped counts the calls
	// a stop dropped (dropAsyncCalls) that are not given back yet: their
	// places among the calls in flight and their charge are held until
	// their goroutines return (reclaimAsync).
	asyncCalls   int
	asyncDropped int
	asyncBytes   int64
	asyncHead    *asyncCall

	// intl is what Intl and Temporal keep on the VM: its default time zone
	// (intl.go).
	intl intlVM
	// onClose are the functions of OnClose, in order.
	onClose []func()
}

// Options are the settings of a new VM. The zero value of each field is its
// default, which suits a server, and a nil *Options is all defaults. A
// setting that makes no sense makes [NewVM] return an error that says how to
// fix it, and no VM.
type Options struct {
	// MemoryLimit is the most memory the VM may take, in bytes, as
	// [VM.MemorySize] counts it. 0 is [DefaultMemoryLimit] (128 MiB) and
	// [NoLimit] is none. A limit below 128 KiB is an error, as the VM needs
	// memory to make the error of running out of it, and a limit not far above
	// it is made but fails its first call: a new VM takes about 280 KiB. A
	// call that would pass the limit ends with an error that matches
	// [ErrOutOfMemory].
	MemoryLimit int64
	// Timeout is how long each outermost call into the VM may run
	// javascript, from when it starts, on the monotonic clock. Go functions
	// that javascript calls count, and the time [VM.Await] waits for an
	// async Go function does not. 0 is [DefaultTimeout] (10 seconds) and
	// [NoLimit] is none. A call that runs out of time ends with an error
	// that matches [ErrInterrupted] and [context.DeadlineExceeded]. The
	// context of a call can end it sooner (see [VM.Eval]). [VM.SetTimeout]
	// changes it later.
	Timeout time.Duration
	// StackDepth is how deep javascript calls may nest. 0 is 5000, and the
	// most is 10000. A deeper recursion throws a RangeError the script can
	// catch.
	StackDepth int
	// TimeZone is the default time zone of Intl and Temporal: an IANA name,
	// such as "Europe/Prague", a link, such as "US/Pacific", or an offset,
	// such as "+05:30". "" is "UTC", whatever the zone of the host. The zone
	// data is built in: the host's zoneinfo and the TZ variable are never
	// read. The local time of Date is UTC whatever the zone. A build with
	// the tag beastjs_nointl has no Intl and no Temporal: any zone but ""
	// is an error there.
	TimeZone string
	// Clock is the wall clock of the VM: Date.now(), new Date(), Intl's
	// current time and Temporal.Now read it. nil is [time.Now]. It must not
	// block, and if several VMs share it, it must be safe for concurrent
	// calls. [VM.SetClock] changes it later. It does not affect
	// performance.now(), the timeout, Atomics.wait or the random seed.
	Clock func() time.Time
	// Strip says what the functions the VM compiles from its first call on
	// leave out. The built-ins are not stripped. See [Strip].
	Strip Strip
	// TrackRejections is how many promises rejected with no handler the VM
	// keeps, oldest first, until a handler is attached (then, catch, finally
	// or an await) or [VM.UnhandledRejections] takes them, at most
	// [MaxTrackedRejections]. A rejection past the limit, or one the VM has no
	// memory to keep, is counted instead. 0 keeps none, and the VM rejects a
	// promise as it always did. A kept rejection is a small block under the
	// memory limit, which stays until it is taken. A call that a stop ends
	// forgets the rejections kept since it started.
	TrackRejections int
}

// NoLimit is the value of [Options.MemoryLimit], [Options.Timeout],
// [VM.SetTimeout] and [VM.SetGCThreshold] that takes the limit off, and what
// [VM.GCThreshold] and [MemoryUsage].MallocLimit give for none.
const NoLimit = -1

// minMemoryLimit is the least Options.MemoryLimit.
const minMemoryLimit = 128 << 10

// validStrip is every bit of a Strip.
const validStrip = StripSource | StripDebug

// check returns the error of the first setting of o that makes no sense.
func (o *Options) check() error {
	switch {
	case o.MemoryLimit < NoLimit:
		return fmt.Errorf("beastjs: Options.MemoryLimit is %d: give a number of bytes, 0 for the default of %d, or NoLimit for none", o.MemoryLimit, DefaultMemoryLimit)
	case o.MemoryLimit > 0 && o.MemoryLimit < minMemoryLimit:
		return fmt.Errorf("beastjs: Options.MemoryLimit is %d bytes, the least is %d: give more, or 0 for the default of %d", o.MemoryLimit, minMemoryLimit, DefaultMemoryLimit)
	case o.Timeout < NoLimit:
		return fmt.Errorf("beastjs: Options.Timeout is %v: give a duration, 0 for the default of %v, or NoLimit for none", o.Timeout, DefaultTimeout)
	case o.StackDepth < 0 || o.StackDepth > maxCallDepthLimit:
		return fmt.Errorf("beastjs: Options.StackDepth is %d: give a depth from 1 to %d, or 0 for the default of %d", o.StackDepth, maxCallDepthLimit, defaultMaxCallDepth)
	case o.Strip&^validStrip != 0 || o.Strip < 0:
		return fmt.Errorf("beastjs: Options.Strip is %d: give StripSource, StripDebug, both or neither", int(o.Strip))
	case o.TrackRejections < 0 || o.TrackRejections > MaxTrackedRejections:
		return fmt.Errorf("beastjs: Options.TrackRejections is %d: give a number from 0 to %d", o.TrackRejections, MaxTrackedRejections)
	}
	return checkTimeZone(o.TimeZone)
}

// NewVM returns a new VM with the settings of opts, nil for all defaults
// (see [Options]). By default it may take [DefaultMemoryLimit] of memory, and
// a call into it may run for [DefaultTimeout]: a script that allocates or
// runs without end stops there, whatever it catches. It returns an error when
// a setting of opts makes no sense, or when there is no memory for the VM.
//
// Besides the built-ins of ES2023, the VM has URL and URLSearchParams, Intl,
// with the toLocale* methods and localeCompare that use it, and Temporal
// (see the package documentation). Each is made the first time a script
// uses it, so a VM that never does pays only for the names. The default
// time zone of Intl and Temporal is UTC ([Options.TimeZone]).
func NewVM(opts *Options) (*VM, error) {
	var o Options
	if opts != nil {
		o = *opts
	}
	if err := o.check(); err != nil {
		return nil, err
	}
	m, err := newBareVM()
	if err != nil {
		return nil, err
	}
	global := m.GlobalObject()
	err = m.installURL(global)
	if err == nil {
		err = m.installIntl(global)
	}
	global.Free()
	if err == nil {
		err = m.apply(&o)
	}
	if err != nil {
		m.Close()
		return nil, err
	}
	return m, nil
}

// apply gives m the settings of o, which check accepted. They come after the
// install of the built-ins, which runs under the defaults: the limit and the
// strip are for what the program runs.
func (m *VM) apply(o *Options) error {
	if o.StackDepth != 0 {
		m.setMaxStackSize(uintptr(o.StackDepth))
	}
	if o.Strip != 0 {
		m.setStrip(o.Strip)
	}
	if o.TimeZone != "" {
		if err := m.setTimeZone(o.TimeZone); err != nil {
			return err
		}
	}
	if o.Clock != nil {
		m.setClock(o.Clock)
	}
	m.timeout, _ = timeoutOf(o.Timeout) // check accepted it
	switch o.MemoryLimit {
	case 0:
	case NoLimit:
		m.setMemoryLimit(NoLimit)
	default:
		m.setMemoryLimit(o.MemoryLimit)
	}
	if o.TrackRejections > 0 {
		if err := m.trackRejections(o.TrackRejections); err != nil {
			return err
		}
	}
	return nil
}

// newBareVM returns a new VM with the settings of NewVM and only the
// built-ins of the engine, for the compile of the scripts NewVM loads
// (builtinScript). A method that takes a locale and options, such as
// Date.prototype.toLocaleString or String.prototype.localeCompare, throws a
// TypeError when it is given either, where it would ignore them and answer
// in a format of its own, until installIntl gives the VM Intl.
func newBareVM() (*VM, error) {
	m, err := newEngineVM()
	if err != nil {
		return nil, err
	}
	if err := m.setShapeCache(defaultShapeCache); err != nil {
		m.Close()
		return nil, err
	}
	m.setMemoryLimit(DefaultMemoryLimit)
	m.timeout = DefaultTimeout
	m.jsSetLocaleArgs(localeArgsRefuse)
	m.keep.Max = keepMax
	m.keep.Allow = m.mayKeep
	m.keep.Hold = m.holdHost()
	m.h.SetPressure(m.goPressure)
	return m, nil
}

// setShapeCache sets how many shapes m keeps once nothing uses them, n from 0,
// which keeps none, to math.MaxInt32/8. A shape is the list of an object's
// keys in their order. m keeps the shapes of plain objects: whose prototype is
// Object.prototype, with at most 32 keys and no symbol key that is not
// registered. The next object made with the same keys then finds its shape
// kept. A new VM keeps defaultShapeCache.
//
// The kept shapes count toward the memory limit (see [Options.MemoryLimit]),
// and each holds the atoms of its keys: about 100 bytes for a few keys, and
// about 3 KiB for 32 keys of ten characters each that no other object has, so
// 2048 such shapes take about 6 MiB. The table of atoms does not shrink once
// it grew. An allocation that would pass the memory limit lets go of all the
// kept shapes first.
func (m *VM) setShapeCache(n int) error {
	defer m.unclaim(m.holdOpen())
	if err := m.usable(); err != nil {
		return err
	}
	if n < 0 || n > math.MaxInt32/8 {
		return fmt.Errorf("beastjs: a shape cache of %d shapes", n)
	}
	if m.jsSetShapeCache(int32(n)) != 0 {
		return fmt.Errorf("beastjs: out of memory for a shape cache of %d shapes", n)
	}
	return nil
}

// setRegExpCache sets how many compiled regexps m keeps at most, n, and in how
// many bytes, counting their patterns and flags. It lets go of the regexps
// kept so far. 0 for either keeps none. A new VM keeps defaultRegExpCache
// in defaultRegExpCacheBytes.
//
// A regexp whose pattern and flags are strings, from a literal, new RegExp,
// RegExp, compile or the copy split makes, takes the bytecode kept for the
// same pattern and flags when it is compiled. The one used least recently goes
// when there is no room. What is kept counts toward the memory limit, and m
// does not let it go when an allocation fails, so a script that runs close to
// the limit can run out of memory with the cache on where it would not
// without it.
func (m *VM) setRegExpCache(n, bytes int) error {
	defer m.unclaim(m.holdOpen())
	if err := m.usable(); err != nil {
		return err
	}
	if n < 0 || bytes < 0 || n > math.MaxInt32/8 || uint64(bytes) > uint64(^uintptr(0)) {
		return fmt.Errorf("beastjs: a regexp cache of %d regexps in %d bytes", n, bytes)
	}
	m.jsSetRegExpCache(int32(n), uint64(bytes))
	return nil
}

// SetTimeout sets the timeout of the calls from the next one on: d above 0,
// or [NoLimit] for none. 0 and any other negative d is an error that changes
// nothing, where [Options.Timeout] reads 0 as [DefaultTimeout]: a program that
// sets what is left of a budget must not get the default or no limit when the
// budget is used up, so it checks that what is left is above 0 first. Use
// [DefaultTimeout] for the default. A pool sets it between two calls into the
// VM, such as to what is left of the time of a render.
//
// Each outermost call has d from when it starts, on the monotonic clock, so
// setting the system clock changes nothing. Each outermost call has the whole
// of d again, and d counts the time the call runs, Go functions that
// javascript calls included, but not the time [VM.Await] waits for an async Go
// function to return. The deadline of the context of the call counts all the
// time, and ends the call when it comes first (see [VM.Eval]). A d longer than
// the clock can count, about 292 years, is no timeout. A call that runs out of
// time ends with an error that matches [ErrInterrupted] and
// [context.DeadlineExceeded].
//
// The timeout holds for every method that runs javascript: the Eval methods,
// Compile and CompileModule, the Call methods, Await, RunUntilIdle, the
// callbacks of GC, UnhandledRejections, Value.Get, Value.GetValue, Value.Set,
// Value.MarshalJSON, Value.Any and [ErrorFromValue]. A method that runs no
// javascript, such as NewObject, has none. A call a Go function makes from
// javascript, on the same VM, runs in the time left to the outer call.
func (m *VM) SetTimeout(d time.Duration) error {
	if d <= 0 && d != NoLimit {
		return fmt.Errorf("beastjs: SetTimeout(%v): give a duration above 0, DefaultTimeout (%v) for the default, or NoLimit for none (a budget that is used up gives 0 or less: check before setting it)", d, DefaultTimeout)
	}
	if d == NoLimit {
		d = 0
	}
	return m.setEvalTimeout(d)
}

// timeoutOf is the timeout of a VM, 0 for none, that d means as Options.Timeout
// gives it.
func timeoutOf(d time.Duration) (time.Duration, error) {
	switch {
	case d == 0:
		return DefaultTimeout, nil
	case d == NoLimit:
		return 0, nil
	case d < 0:
		return 0, fmt.Errorf("beastjs: a timeout of %v: give a duration, 0 for the default of %v, or NoLimit for none", d, DefaultTimeout)
	}
	return d, nil
}

// setEvalTimeout sets the timeout of the next calls to d, 0 or less for none.
func (m *VM) setEvalTimeout(d time.Duration) error {
	defer m.unclaim(m.holdOpen())
	if err := m.usable(); err != nil {
		return err
	}
	m.timeout = d
	return nil
}

// setMemoryLimit sets the most memory m may take, in bytes, as
// [VM.MemorySize] counts it. A limit below 128 KiB is taken as 128 KiB, 0
// too: it is not "no limit". [NoLimit] is no limit. A call that would pass
// the limit ends with an error that matches [ErrOutOfMemory]. A new VM has
// [DefaultMemoryLimit].
//
// A limit that is too small is not kept to, as m needs memory to make the
// error itself. How small that is is not promised.
func (m *VM) setMemoryLimit(bytes int64) {
	defer m.unclaim(m.hold())
	if bytes < 0 && bytes != NoLimit {
		panic("beastjs: setMemoryLimit of a negative number other than NoLimit")
	}
	limit := max(limitBytes(bytes), 128<<10)
	if limit != ^uintptr(0) && m.jsGetMemorySize()+m.keep.Size() > limit {
		// The block m keeps does not fit under the new limit. Giving it back
		// panics when the OS refuses it, with the limit as it was.
		m.keep.Release()
	}
	m.jsSetMemoryLimit(limit)
	if limit == ^uintptr(0) {
		limit = 0
	}
	m.memoryLimit = limit
}

// SetGCThreshold sets how much memory m may take before the engine runs a
// collection by itself (see [VM.GCThreshold]), in bytes. [NoLimit] keeps the
// engine from running one, and any other number below 0 is an error that
// changes nothing. A pool that collects between renders sets it after each
// full collection, to twice what the VM keeps or what a render needs when
// that is more, at most half way to the memory limit, as ExampleVM_GC does.
// It returns [ErrClosed] after Close and [ErrBroken] after a kill.
func (m *VM) SetGCThreshold(threshold int64) error {
	if threshold < 0 && threshold != NoLimit {
		return fmt.Errorf("beastjs: SetGCThreshold(%d): give 0 or more bytes, or NoLimit for no collection by the engine", threshold)
	}
	defer m.unclaim(m.holdOpen())
	if err := m.usable(); err != nil {
		return err
	}
	m.jsSetGCThreshold(limitBytes(threshold))
	return nil
}

// limitBytes is the count of the engine for n bytes, 0 or more, or NoLimit,
// which the engine counts as ^uintptr(0).
func limitBytes(n int64) uintptr {
	if n == NoLimit {
		return ^uintptr(0)
	}
	return uintptr(n)
}

// bytesOf is the count n of the engine as an int64, ^uintptr(0) as NoLimit.
func bytesOf(n uintptr) int64 {
	if n == ^uintptr(0) {
		return NoLimit
	}
	return int64(n)
}

// GCThreshold returns the threshold of the next collection the engine runs by
// itself. It counts the memory a collection can free: MemorySize without the
// stack of the register loop. After each full collection, of the engine or of
// [VM.GC] with FullGC, the threshold is 1.5 times what that memory is then,
// unless it is [NoLimit]: so a threshold other than the one SetGCThreshold
// set says a full collection ran since.
//
// As every method of m, it is not for use by other goroutines at the same
// time. After Close it is 0. After a kill it still answers.
func (m *VM) GCThreshold() int64 {
	defer m.unclaim(m.holdOpen())
	if m.h == nil {
		return 0
	}
	return bytesOf(m.jsGetGCThreshold())
}

// MemorySize returns the memory m takes, in bytes, as [Options.MemoryLimit]
// counts it. [VM.MemoryFree] says how much of it no block in use holds. After
// Close it is 0.
func (m *VM) MemorySize() int64 {
	defer m.unclaim(m.holdOpen())
	if m.h == nil {
		return 0
	}
	return int64(m.jsGetMemorySize())
}

// MemoryFree returns the bytes of MemorySize that no block in use holds: holes
// in the arenas, the free end of an arena, and the free blocks the caches
// keep. After a full [VM.GC], MemorySize minus MemoryFree is what the objects
// javascript reaches and the structures of the runtime take, a figure that
// stays put while the same objects are kept: it is the one to judge when to
// replace a VM. It walks the arenas, some tens of microseconds for thousands
// of them, and may be read at any time, from a Go function javascript called
// and after a kill too. After Close it is 0.
func (m *VM) MemoryFree() int64 {
	defer m.unclaim(m.holdOpen())
	if m.h == nil {
		return 0
	}
	return int64(m.jsGetMemoryFree())
}

// setMaxStackSize sets how deep javascript calls may nest, 0 for the default
// of 5000, at most 10000. A deeper recursion throws a RangeError the script
// can catch.
func (m *VM) setMaxStackSize(threshold uintptr) {
	defer m.unclaim(m.hold())
	m.jsSetMaxStackSize(threshold)
}

// setStrip sets what the functions m compiles from now on leave out: those of
// the Eval methods and Compile, and those of a script's own eval and new
// Function. With [StripSource] the toString of a function shows [native
// code]. [StripDebug] leaves out file names and line and column numbers, so
// that a stack frame shows only the name of its function, and the source
// too. Functions compiled before stay as they are.
//
// The bytecode of [VM.Compile] keeps what it left out in every VM that loads
// it. Compiled on a VM of its own with both, a polyfill looks like a built-in
// function.
func (m *VM) setStrip(s Strip) {
	defer m.unclaim(m.hold())
	m.jsSetStripInfo(int32(s))
}

// errCloseInCall is the error of Close during a call into the VM.
var errCloseInCall = errors.New("beastjs: Close while the VM runs a call")

// Close frees m and all it holds, then runs the functions of [VM.OnClose].
// It cancels the context of the calls of async Go functions in flight
// ([Async]) and drops what they return.
//
// Close of a closed VM does nothing and returns nil, so a deferred Close
// after an explicit one is fine. When the OS refuses to take some memory
// back, Close returns an error, and a Close after it tries what is left
// again: the error only says that some memory was not given back when Close
// returned.
//
// A fault of the engine as it frees m is an error that matches [ErrBroken],
// and a Close after it frees what is left. A step of Close that panics, such
// as a function of OnClose, does not keep the others from running: the
// other functions of OnClose run too. Close then panics with the first panic.
// Close from a function of OnClose returns nil, and so does a Close of
// another goroutine while they run. Close during a call into m,
// such as from a Go function that javascript called, returns an error and
// changes nothing: a Close after the call closes m. Close while another
// goroutine runs a call in m panics, as such a call does.
func (m *VM) Close() (err error) {
	from := m.claim(false)
	defer func() { m.unclaim(from) }()
	if m.closing {
		// A function of OnClose, which runs with m lent.
		return nil
	}
	if m.overlap.Load() != nil {
		// What the two goroutines left of the counts is not to be trusted
		// (takeBack): m is closed as it is.
		from = useIdle
	} else if from == useLent || m.entered != 0 {
		return errCloseInCall
	}
	var first any
	step := func(f func()) {
		defer func() {
			if p := recover(); p != nil && first == nil {
				first = p
			}
		}()
		f()
	}
	if m.closed {
		step(m.keep.Release)
		step(func() { err = m.closeEngineAgain() })
		if first != nil {
			panic(first)
		}
		return err
	}
	m.closed = true
	m.closing = true
	defer func() { m.closing = false }()
	m.forgetFuncs()
	if s := m.intr.async.Load(); s != nil {
		// The calls in flight see their context canceled, and what they
		// return is dropped.
		s.close()
	}

	// closeEngine clears vmState: what the steps after it need is taken now.
	id, onClose, shared := m.id, m.onClose, m.shared
	// The block goes first: a block given back after it, by a function of
	// OnClose, goes straight to the OS.
	step(m.keep.Close)
	step(func() {
		// A fault of the engine as it frees m is the error of Close, and a
		// Close after it frees what is left (closeEngineAgain).
		defer func() {
			if p := recover(); p != nil {
				if !isFault(p) {
					panic(p)
				}
				err = &faultError{p}
			}
		}()
		err = m.closeEngine()
	})
	step(func() { forgetVM(id) })
	for _, b := range shared {
		step(b.drop)
	}
	for _, f := range onClose {
		// m lent, as to a Go function: f may call Close, which returns nil.
		step(func() { m.lend(f) })
	}
	if first != nil {
		panic(first)
	}
	return err
}

// OnClose makes Close run f once m is freed, so f must not use m. Each
// function runs once, in the order given. Nothing else runs them: not the
// GC, and not for a VM that is never closed. A package that keeps something
// for each VM in a table of its own drops it here, so that the table does not
// keep the VM alive.
func (m *VM) OnClose(f func()) {
	defer m.unclaim(m.hold())
	m.onClose = append(m.onClose, f)
}
