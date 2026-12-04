// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

//go:build testhooks

package beastjs // import "github.com/liustack/beastjs"

// A stop at many places of many kinds of work, each at a poll fixed by
// InterruptAtPoll, so that it lands at the same place on any machine. Each
// case runs X on a VM that never stops (the reference), then on other VMs
// stops X at 12 places, and checks what docs/use/api.md says of a VM after
// a stop: no job of the stopped call is left, and X run again twice gives
// what it gives on the reference, with the same memory after RunGC, give or
// take a block of the allocator. The cases with a state reason keep state
// javascript itself left halfway, as V8 does: their results may differ, and
// only the first check holds for them.

import (
	"errors"
	"fmt"
	"testing"
)

type workStop struct {
	name  string
	setup string
	run   string
	// read is the expression of the result of a run, a string.
	read string
	// nowarm: no run before the stopped one (state made once, such as a
	// memo, is made by the run the stop cuts).
	nowarm bool
	// state, when set, says what javascript keeps halfway after a stop: the
	// results after may differ, and memory is not compared.
	state string
	// ownMemory: the case keeps more with each run, so memory is not
	// compared.
	ownMemory bool
}

// workStopRun is one run as a render is: the script, the jobs, the read.
func workStopRun(m *VM, c workStop) (string, error) {
	if _, err := m.Eval(bg, c.run, EvalGlobal); err != nil {
		return "", err
	}
	if _, err := m.ExecutePendingJobs(bg); err != nil {
		return "", err
	}
	read := c.read
	if read == "" {
		read = `String(globalThis.__out)`
	}
	v, err := m.Eval(bg, read, EvalGlobal)
	if err != nil {
		return "", err
	}
	return fmt.Sprint(v), nil
}

func workStopVM(t *testing.T, c workStop) *VM {
	t.Helper()
	m := newTestVM(t)
	if c.setup != "" {
		if _, err := m.Eval(bg, c.setup, EvalGlobal); err != nil {
			t.Fatalf("setup: %v", err)
		}
	}
	return m
}

type memNums struct{ used, objs, malloc int64 }

func memOf(m *VM) memNums {
	m.GC(bg, FullGC)
	u := m.MemoryUsage()
	return memNums{u.MemoryUsedSize, u.ObjCount, u.MallocSize}
}

func runWorkStop(t *testing.T, c workStop) {
	ref := workStopVM(t, c)
	var want string
	var err error
	if !c.nowarm {
		if want, err = workStopRun(ref, c); err != nil {
			t.Fatalf("reference warm run: %v", err)
		}
	}
	p0 := ref.h.Polls()
	first, err := workStopRun(ref, c)
	if err != nil {
		t.Fatalf("reference run: %v", err)
	}
	span := ref.h.Polls() - p0
	if c.nowarm {
		want = first
	} else if first != want {
		t.Fatalf("reference runs differ: %q, %q", want, first)
	}
	if _, err := workStopRun(ref, c); err != nil {
		t.Fatalf("reference run 3: %v", err)
	}
	refMem := memOf(ref)
	const n = 12
	stops := 0
	for k := range int64(n) {
		at := max(1, (2*k+1)*span/(2*n))
		m := workStopVM(t, c)
		if !c.nowarm {
			if _, err := workStopRun(m, c); err != nil {
				t.Fatalf("warm run: %v", err)
			}
		}
		m.h.InterruptAtPoll(m.h.Polls() + at)
		_, serr := workStopRun(m, c)
		m.h.InterruptAtPoll(0)
		if serr == nil {
			// The poll came where the run read the flag no more, and the
			// next call cleared it.
			m.Close()
			continue
		}
		stops++
		var e *Error
		if !errors.As(serr, &e) || !e.uncatchable || !e.interrupted || errors.Is(serr, ErrBroken) {
			t.Fatalf("stop at %d of %d polls: %v, want interrupted", at, span, serr)
		}
		if left, err := m.ExecutePendingJobs(bg); left != 0 || err != nil {
			t.Errorf("stop at %d of %d polls: %d jobs of the stopped run left (%v)", at, span, left, err)
		}
		var got []string
		for range 2 {
			s, err := workStopRun(m, c)
			if err != nil {
				t.Fatalf("stop at %d of %d polls: a run after: %v", at, span, err)
			}
			got = append(got, s)
		}
		if c.state != "" {
			m.Close()
			continue
		}
		if got[0] != want || got[1] != want {
			t.Errorf("stop at %d of %d polls: runs after gave %.80q, %.80q, want %.80q", at, span, got[0], got[1], want)
		}
		d := memOf(m)
		d = memNums{d.used - refMem.used, d.objs - refMem.objs, d.malloc - refMem.malloc}
		// the allocator may keep a block of 4 KiB more or less
		if !c.ownMemory && (d.objs != 0 || d.used < -256 || d.used > 256 || d.malloc < -8192 || d.malloc > 8192) {
			t.Errorf("stop at %d of %d polls: memory after RunGC differs from the reference by %+v", at, span, d)
		}
		m.Close()
	}
	if stops < n*3/4 {
		t.Errorf("%d of %d places stopped the run", stops, n)
	}
}

func TestDurableStops(t *testing.T) {
	for _, c := range workStops {
		t.Run(c.name, func(t *testing.T) { runWorkStop(t, c) })
	}
}

var workStops = []workStop{
	{
		name: "async chain",
		setup: `async function step(i){ await null; let s=0; for(let k=0;k<200;k++) s+=k*i; return s }
async function job(n){ let t=0; for(let i=0;i<n;i++){ t+= await step(i) } return t }`,
		run: `globalThis.__out='pending'; job(200).then(v=>{__out='ok:'+v}); 0`,
	},
	{
		name: "then chain",
		run:  `globalThis.__out='pending'; (function(){ let p=Promise.resolve(0); for(let i=0;i<3000;i++) p=p.then(v=>v+i); p.then(v=>{__out='ok:'+v}) })(); 0`,
	},
	{
		name:  "async generator for await",
		setup: `async function* gen(n){ for(let i=0;i<n;i++){ await null; yield i } }`,
		run:   `globalThis.__out='pending'; (async()=>{ let s=0; for await (const x of gen(1500)) s+=x; __out='ok:'+s })(); 0`,
	},
	{
		name:  "combinators",
		setup: `async function step(i){ await null; let s=0; for(let k=0;k<100;k++) s+=k*i; return s }`,
		run: `globalThis.__out='pending';
Promise.all(Array.from({length:300},(_, i)=>step(i)))
 .then(a=>Promise.allSettled(a.map(x=>Promise.resolve(x))))
 .then(r=>Promise.race(r.map(x=>Promise.resolve(x.value))))
 .then(v=>Promise.any([v]).then(w=>{__out='ok:'+w})); 0`,
	},
	{
		name:   "memoized promise",
		state:  "the memo holds the promise of the stopped run, pending for good",
		nowarm: true,
		setup:  `var cache; function load(){ return cache ??= (async()=>{ let s=0; for(let i=0;i<300;i++){ await null; s+=i } return s })() }`,
		run:    `globalThis.__out='pending'; load().then(v=>{__out='ok:'+v}); 0`,
	},
	{
		name: "stale jobs of the stopped run",
		setup: `globalThis.__done=0; async function step(i){ await null; return i }
async function job(n){ let t=0; for(let i=0;i<n;i++){ t+= await step(i) } __done++; return t }`,
		run:  `globalThis.__start=__done; globalThis.__out='pending'; job(300).then(v=>{__out='ok:'+v}); 0`,
		read: `__out + ' runs finished in this run: ' + (__done-__start)`,
	},
	{
		name:  "try finally restore",
		state: "the finally that undoes lock++ did not run",
		setup: `globalThis.lock=0; function work(){ let s=0; for(let i=0;i<20000;i++) s+=i; return s }`,
		run:   `globalThis.__out = (function(){ lock++; try { return 'ok:'+work()+':'+lock } finally { lock-- } })(); 0`,
	},
	{
		name:   "generator stopped mid body",
		state:  "the stop closed the generator",
		setup:  `function* g(){ let s=0; for(let i=0;i<20000;i++){ s+=i } yield s; yield 2 } globalThis.it=g();`,
		run:    `globalThis.__out = 'ok:' + JSON.stringify(it.next()); 0`,
		nowarm: true,
	},
	{
		name:  "AsyncLocalStorage-like context left set",
		state: "the finally that puts ctx back did not run",
		setup: `globalThis.ctx = undefined; function run(c, f){ const prev = ctx; ctx = c; try { return f() } finally { ctx = prev } }`,
		run:   `globalThis.__out = run({id:1}, ()=>{ let s=0; for(let i=0;i<20000;i++) s+=i; return 'ok:' + s }) + ':' + String(ctx); 0`,
	},
	{
		name: "sort with comparator",
		setup: `function mk(){ const a=[]; let x=12345; for(let i=0;i<20000;i++){ x=(x*1103515245+12345)&0x7fffffff; a.push(x) } return a }
globalThis.shared = mk();`,
		run: `globalThis.__out = 'ok:' + mk().sort((a,b)=>a-b).slice(0,5).join(); shared.sort((a,b)=>a-b); 0`,
	},
	{
		name:  "JSON stringify and parse",
		setup: `globalThis.big = {a: Array.from({length:3000},(_, i)=>({i, s:'x'+i, n:{d:[i,i+1]}}))}`,
		run:   `globalThis.__out = 'ok:' + JSON.parse(JSON.stringify(big), (k,v)=>v).a.length + ':' + JSON.stringify(big).length; 0`,
	},
	{
		name:  "regexp global lastIndex and replace",
		state: "lastIndex stays where the stop left it",
		setup: `globalThis.re=/a(b+)c/g; globalThis.txt='xxabbcyy'.repeat(4000)`,
		run:   `globalThis.__out = (()=>{ let n=0, m; while((m=re.exec(txt))) n+=m[1].length; return 'ok:'+n+':'+txt.replace(/b+/g, s=>s.length).length+':'+re.lastIndex })(); 0`,
	},
	{
		name:  "Map and Set iteration",
		setup: `globalThis.mp=new Map(); for(let i=0;i<5000;i++) mp.set('k'+i,i); globalThis.st=new Set(mp.values());`,
		run:   `globalThis.__out = (()=>{ let s=0; for (const [k,v] of mp) { s+=v; } for (const v of st) s+=v; const g=Map.groupBy(st, v=>v%7); return 'ok:'+s+':'+g.size })(); 0`,
	},
	{
		name:  "typed arrays",
		setup: `globalThis.ta = new Float64Array(30000)`,
		run:   `globalThis.__out = (()=>{ for(let i=0;i<ta.length;i++) ta[i]=(i*7919)%30011; const b=ta.slice().sort(); return 'ok:'+b[0]+':'+b[29999]+':'+new Uint8Array(ta.buffer).reduce((a,c)=>a+c,0) })(); 0`,
	},
	{
		name: "string building",
		run:  `globalThis.__out = (()=>{ let s=''; for(let i=0;i<20000;i++) s+=i.toString(36); const parts=[]; for(let i=0;i<5000;i++) parts.push('p'+i); return 'ok:'+s.length+':'+parts.join('-').length+':'+s.slice(100,120) })(); 0`,
	},
	{
		name: "proxy traps and getters",
		setup: `globalThis.tgt = {}; for (let i=0;i<500;i++) tgt['p'+i]=i;
globalThis.px = new Proxy(tgt, { ownKeys(t){ return Reflect.ownKeys(t) }, get(t,k){ return t[k] }, getOwnPropertyDescriptor(t,k){ return Reflect.getOwnPropertyDescriptor(t,k) } });
globalThis.withGetters = Object.defineProperties({}, Object.fromEntries(Array.from({length:500},(_, i)=>['g'+i,{get(){return i}, enumerable:true}])));`,
		run: `globalThis.__out = 'ok:' + Object.keys(px).length + ':' + JSON.stringify(Object.assign({}, px)).length + ':' + JSON.stringify({...withGetters}).length; 0`,
	},
	{
		name: "class construction with fields",
		setup: `class A { #p = 1; x = (()=>{ let s=0; for(let i=0;i<200;i++) s+=i; return s })(); static has(o){ return #p in o } }
class B extends A { y = this.x * 2; constructor(){ super(); this.z = 3 } }
globalThis.objs = [];`,
		run: `globalThis.__out = (()=>{ const r=[]; for(let i=0;i<300;i++) r.push(new B()); objs.push(r.length); return 'ok:'+r.length+':'+r[299].y+':'+A.has(r[0]) })(); 0`,
	},
	{
		name:  "global properties half written",
		setup: `globalThis.__out = ""`,
		run:   `(()=>{ for(let i=0;i<20000;i++) globalThis["k"+i]=i })(); globalThis.__out='ok:'+Object.keys(globalThis).length; 0`,
	},
	{
		name: "eval and new Function compile",
		run:  `globalThis.__out = (()=>{ let src=''; for(let i=0;i<1500;i++) src+='var v'+i+'='+i+';'; const f=new Function(src+'return v1499'); return 'ok:'+f()+':'+eval('1+'+'1+'.repeat(500)+'1') })(); 0`,
	},
	{
		name: "deep recursion then max depth",
		run:  `globalThis.__out = (()=>{ function d(n){ return n? d(n-1)+1 : 0 } let x = d(3000); let k=0; function e(){ k++; e() } try { e() } catch(_) {} return 'ok:'+x+':'+k })(); 0`,
	},
	{
		name:      "WeakRef and FinalizationRegistry",
		ownMemory: true,
		setup:     `globalThis.fr = new FinalizationRegistry(h=>{ globalThis.cleaned=(globalThis.cleaned|0)+1 }); globalThis.wr=[];`,
		run:       `globalThis.__out = (()=>{ for(let i=0;i<2000;i++){ const o={i}; fr.register(o, i); if(i%100==0) wr.push(new WeakRef(o)) } return "ok" })(); 0`,
	},
	{
		name: "Intl and Temporal",
		run: `globalThis.__out = (()=>{ const nf=new Intl.NumberFormat('de-DE',{style:'currency',currency:'EUR'}); let s=''; for(let i=0;i<300;i++) s+=nf.format(i*1.5);
const d=Temporal.PlainDate.from('2024-01-31'); let x=d; for(let i=0;i<200;i++) x=x.add({months:1});
const seg=[...new Intl.Segmenter('en',{granularity:'word'}).segment('hello world '.repeat(300))].length;
return 'ok:'+s.length+':'+x.toString()+':'+seg })(); 0`,
	},
	{
		name:  "destructuring an iterator (return not called)",
		state: "the return of the iterator was not called",
		setup: `globalThis.closed=0; globalThis.opened=0; function* src(){ opened++; try { for(let i=0;;i++) yield i } finally { closed++ } }
function slow(){ let s=0; for(let i=0;i<20000;i++) s+=i; return s }`,
		run: `globalThis.__out = (()=>{ let t=0; for (const x of src()) { if (x>3) break; t+=slow() } return 'ok:'+t+':'+(opened-closed) })(); 0`,
	},
}
