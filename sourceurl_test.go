// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// sourceURLStack runs src, a script whose last value is a function that
// throws or the stack of a caught error, and returns that stack.
func sourceURLStack(t *testing.T, m *VM, src string) string {
	t.Helper()
	v, err := m.Eval(bg, src, EvalGlobal)
	if err != nil {
		t.Fatalf("%s: %v", src, err)
	}
	s, ok := v.(string)
	if !ok {
		t.Fatalf("%s: got %v, want a stack", src, v)
	}
	return s
}

// TestSourceURLFunction: the code of Function and of the constructors of
// async functions and generators takes its file name from a sourceURL
// comment in the body, as Vite's ModuleRunner gives each module, and its
// lines count from the first line of the source the constructor makes, as in
// V8: the body starts on line 3, after "(function anonymous(PARAMS" and
// "\n) {", and Vite takes those lines off by itself.
func TestSourceURLFunction(t *testing.T) {
	m := newEvalFileVM(t)
	const catch = `try { %s } catch (e) { e.stack }`
	for _, c := range []struct{ name, code, want string }{
		{"Function", `Function("a", "throw new Error('x')\n//# sourceURL=fn.js")()`,
			"at anonymous (fn.js:3:"},
		{"Function with a function inside", `Function("function g() {\n throw new Error('x')\n}\ng()\n//# sourceURL=/src/g.js")()`,
			"at g (/src/g.js:4:"},
		{"GeneratorFunction", `Object.getPrototypeOf(function* () {}).constructor("throw new Error('x')\n//# sourceURL=gen.js")().next()`,
			"at anonymous (gen.js:3:"},
		{"the old form", `Function("throw new Error('x')\n//@ sourceURL=old.js")()`,
			"at anonymous (old.js:3:"},
		{"a comment in the parameters", `Function("a //# sourceURL=params.js\n", "throw new Error('x')")()`,
			"at anonymous (params.js:4:"},
	} {
		stack := sourceURLStack(t, m, fmt.Sprintf(catch, c.code))
		if !strings.Contains(stack, c.want) || strings.Contains(stack, "<input>") {
			t.Errorf("%s: stack %q, want %q", c.name, stack, c.want)
		}
	}

	// Vite's ModuleRunner: an AsyncFunction of its parameters, with
	// "use strict" on a line of its own before the code of the module.
	const vite = `
var AsyncFunction = Object.getPrototypeOf(async function () {}).constructor;
var stack;
var code = "function f() {}\nthrow new Error('module')\n//# sourceMappingURL=data:application/json;base64,e30=\n//# sourceURL=/src/app.tsx";
new AsyncFunction("__vite_ssr_exports__", "__vite_ssr_import_meta__", "__vite_ssr_import__",
  '"use strict";\n' + code)({}, {}, null).catch(e => { stack = e.stack });
`
	if _, err := m.Eval(bg, vite, EvalGlobal); err != nil {
		t.Fatal(err)
	}
	if _, err := m.ExecutePendingJobs(bg); err != nil {
		t.Fatal(err)
	}
	stack, err := m.Eval(bg, `stack`, EvalGlobal)
	if s, ok := stack.(string); err != nil || !ok || !strings.Contains(s, "at anonymous (/src/app.tsx:5:") {
		t.Fatalf("the module of Vite: stack %q, %v", stack, err)
	}
}

// TestSourceURLEval: direct and indirect eval take the name of the comment,
// wherever in the source it is and whatever code is around it, and the last
// comment that gives a name counts. A comment that gives no name, or has more
// after it, takes the name back, as in V8.
func TestSourceURLEval(t *testing.T) {
	m := newEvalFileVM(t)
	const catch = `try { %s } catch (e) { e.stack }`
	for _, c := range []struct{ src, want string }{
		{"throw new Error('x')\n//# sourceURL=ev.js", "(ev.js:1:"},
		{"//# sourceURL=top.js\nthrow new Error('x')", "(top.js:2:"},
		{"throw new Error('x') //# sourceURL=same.js", "(same.js:1:"},
		{"/* x */ //# sourceURL=after-block.js\nthrow new Error('x')", "(after-block.js:2:"},
		{"function g() { throw new Error('x') }\n//# sourceURL=outer.js\ng()", "at g (outer.js:1:"},
		{"//# sourceURL=first.js\nthrow new Error('x')\n//# sourceURL=second.js", "(second.js:2:"},
		{"//@ sourceURL=a.js\n//# sourceURL=b.js\nthrow new Error('x')", "(b.js:3:"},
		{"throw new Error('x')\n//#\tsourceURL=\ttab.js\t", "(tab.js:1:"},
		{"throw new Error('x')\n//# sourceURL=   spaces.js   ", "(spaces.js:1:"},
		{"throw new Error('x')\r\n//# sourceURL=crlf.js\r\n", "(crlf.js:1:"},
		{"throw new Error('x')\n//# sourceURL=\u00a0nbsp.js\u3000", "(nbsp.js:1:"},
		{"throw new Error('x')\n//# sourceURL=\"q.js\"", "(\"q.js\":1:"},
		{"throw new Error('x')\n//# sourceURL=dir/日本.js", "(dir/日本.js:1:"},
		{"//# sourceURL=ls.js\u2028throw new Error('x')", "(ls.js:"},
		{"//# sourceURL=a.js\n//# sourceURL\nthrow new Error('x')", "(a.js:3:"},
		{"//# sourceURL=a.js\n//# sourceURL =b.js\nthrow new Error('x')", "(a.js:3:"},
		{"//# sourceURL=a.js\n//# sourceMappingURL=a.js.map\nthrow new Error('x')", "(a.js:3:"},
		{"<!-- x\n//# sourceURL=html.js\nthrow new Error('x')", "(html.js:3:"},
		// no name
		{"throw new Error('x')\n//#sourceURL=nospace.js", "(<input>:1:"},
		{"throw new Error('x')\n//#  sourceURL=twospaces.js", "(<input>:1:"},
		{"throw new Error('x')\n// # sourceURL=h.js", "(<input>:1:"},
		{"throw new Error('x')\n/*# sourceURL=block.js */", "(<input>:1:"},
		{"throw new Error('x')\n//# sourceURL=", "(<input>:1:"},
		{"throw new Error('x')\n//# sourceURL=a.js b", "(<input>:1:"},
		{"throw new Error('x')\n//# sourceURL=a.js //", "(<input>:1:"},
		{"var s = '\\n//# sourceURL=str.js'; throw new Error('x')", "(<input>:1:"},
		{"var s = `\n//# sourceURL=tpl.js\n`; throw new Error('x')", "(<input>:3:"},
		{"var r = /\\/\\/# sourceURL=re.js/; throw new Error('x')", "(<input>:1:"},
		{"throw new Error('x')\n-->//# sourceURL=html-close.js", "(<input>:1:"},
		// a later comment with no name takes the name back
		{"//# sourceURL=a.js\nthrow new Error('x')\n//# sourceURL=", "(<input>:2:"},
		{"//# sourceURL=a.js\nthrow new Error('x')\n//# sourceURL=x y", "(<input>:2:"},
	} {
		for _, call := range []string{"eval(%q)", "(0, eval)(%q)"} {
			code := fmt.Sprintf(call, c.src)
			stack := sourceURLStack(t, m, fmt.Sprintf(catch, code))
			if !strings.Contains(stack, c.want) {
				t.Errorf("%s: stack %q, want %q", code, stack, c.want)
			}
		}
	}
}

// TestSourceURLSyntaxError: a syntax error after the comment is in the file
// of the comment, in the stack of the error and in the FileName of the
// *Error. One before it names the file the comment would have taken back.
func TestSourceURLSyntaxError(t *testing.T) {
	m := newEvalFileVM(t)
	_, err := m.Eval(bg, "//# sourceURL=syn.js\nvar = ;", EvalGlobal)
	var e *Error
	if !errors.As(err, &e) || e.Name != "SyntaxError" || e.FileName != "syn.js" || e.LineNumber != 2 || !strings.Contains(e.Stack, "syn.js:2:") {
		t.Fatalf("got %#v", err)
	}
	for _, c := range []struct{ code, want string }{
		{`eval("//# sourceURL=syn-eval.js\nvar a = ;")`, "syn-eval.js:2:"},
		{`Function("//# sourceURL=syn-fn.js\nvar a = ;")`, "syn-fn.js:4:"},
		{`Function("var a = ;\n//# sourceURL=late.js")`, "<input>:3:"},
		// a comment the parser read ahead and went back from names no error
		// before it: the name before it does
		{`eval("const [0, //# sourceURL=ahead.js\n x] = []")`, "<input>:1:"},
		{`eval("//# sourceURL=before.js\nconst [0, //# sourceURL=ahead.js\n x] = []")`, "before.js:2:"},
	} {
		stack := sourceURLStack(t, m, `try { `+c.code+` } catch (e) { e.stack }`)
		if !strings.Contains(stack, c.want) {
			t.Errorf("%s: stack %q, want %q", c.code, stack, c.want)
		}
	}
}

// TestSourceURLEvalFile: the comment names the frames of a script that
// EvalFile names, as V8 takes the sourceURL of a script before the name its
// host gave (Script::GetNameOrSourceURL). A module keeps its module name:
// only its frames change.
func TestSourceURLEvalFile(t *testing.T) {
	m := newEvalFileVM(t)
	stack := evalFileStack(t, m, "host.js", "throw new Error('x')\n//# sourceURL=comment.js")
	if !strings.Contains(stack, "(comment.js:1:") || strings.Contains(stack, "host.js") {
		t.Fatalf("stack %q", stack)
	}
	_, err := m.EvalFile(bg, "host.js", "var = ;\n//# sourceURL=late.js", EvalGlobal)
	var e *Error
	if !errors.As(err, &e) || e.FileName != "host.js" {
		t.Fatalf("a syntax error before the comment: %v", err)
	}
	_, err = m.EvalFile(bg, "host.js", "const [0, //# sourceURL=ahead.js\n x] = []", EvalGlobal)
	if !errors.As(err, &e) || e.FileName != "host.js" {
		t.Fatalf("a syntax error before a comment read ahead: %v", err)
	}

	v, err := m.EvalFile(bg, "mod.js", "export function f() { throw new Error('x') }\n//# sourceURL=frames.js", EvalModule)
	if err != nil {
		t.Fatal(err)
	}
	v.Free()
	v, err = m.EvalFile(bg, "main.js", `import { f } from "mod.js"; try { f() } catch (e) { globalThis.stack = e.stack }`, EvalModule)
	if err != nil {
		t.Fatal(err)
	}
	v.Free()
	if _, err := m.ExecutePendingJobs(bg); err != nil {
		t.Fatal(err)
	}
	r, err := m.Eval(bg, `stack`, EvalGlobal)
	if s, ok := r.(string); err != nil || !ok || !strings.Contains(s, "at f (frames.js:1:") || !strings.Contains(s, "(main.js:1:") {
		t.Fatalf("module stack %q, %v", r, err)
	}
}

// TestSourceURLModuleName: the comment changes the name a stack shows, not
// the name of the module or script, as in V8, where import.meta and the
// referrer of import() go by the name the host gave: import.meta is that of
// the module, and import() resolves against the name of EvalFile, of a
// module and of a script. Another module has the name of the comment, so
// that a lookup by it finds the wrong one.
func TestSourceURLModuleName(t *testing.T) {
	m := newEvalFileVM(t)
	for _, c := range []struct{ name, src string }{
		{"app/dep.js", `export const x = "app"`},
		{"display/dep.js", `export const x = "display"`},
		{"display/view.js", `globalThis.otherMeta = import.meta`},
		{"app/main.js", "globalThis.meta = import.meta\n" +
			"globalThis.stack = new Error().stack\n" +
			`import("./dep.js").then(n => { globalThis.fromModule = n.x })` + "\n//# sourceURL=display/view.js"},
	} {
		v, err := m.EvalFile(bg, c.name, c.src, EvalModule)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		v.Free()
	}
	v, err := m.EvalFile(bg, "app/script.js", `import("./dep.js").then(n => { globalThis.fromScript = n.x })`+
		"\n//# sourceURL=display/script.js", EvalGlobal)
	if err != nil {
		t.Fatal(err)
	}
	v.Free()
	if _, err := m.ExecutePendingJobs(bg); err != nil {
		t.Fatal(err)
	}
	r, err := m.Eval(bg, `JSON.stringify([typeof meta, meta === otherMeta, fromModule, fromScript, stack])`, EvalGlobal)
	if want := `["object",false,"app","app","    at <anonymous> (display/view.js:2:29)\n"]`; err != nil || r != want {
		t.Fatalf("got %v, %v, want %s", r, err, want)
	}
}

// TestSourceURLBytecode: bytecode keeps the name of the comment, for its
// stacks, and the name of the compile.
func TestSourceURLBytecode(t *testing.T) {
	m := newEvalFileVM(t)
	b, err := m.Compile(bg, "function f() { throw new Error('x') }\nf()\n//# sourceURL=bc.js", EvalGlobal)
	if err != nil {
		t.Fatal(err)
	}
	_, err = m.EvalBytecode(bg, b)
	var e *Error
	if !errors.As(err, &e) || !strings.Contains(e.Stack, "at f (bc.js:1:") || !strings.Contains(e.Stack, "(bc.js:2:") {
		t.Fatalf("got %v", err)
	}
	b, err = m.Compile(bg, "throw new Error('x')", EvalGlobal)
	if err != nil {
		t.Fatal(err)
	}
	_, err = m.EvalBytecode(bg, b)
	if !errors.As(err, &e) || !strings.Contains(e.Stack, "("+evalName+":1:") {
		t.Fatalf("no comment: got %v", err)
	}
}

// TestSourceURLName: the name of the comment is cleaned as EvalFile cleans
// its name (cleanEvalName): one line of valid UTF-8 of at most maxEvalName
// bytes, with no control character, so a script cannot write lines of its
// own or a huge name into a stack. The source of eval is the UTF-8 of a
// string, with each lone surrogate as three bytes no character starts.
func TestSourceURLName(t *testing.T) {
	m := newEvalFileVM(t)
	for _, name := range []string{
		"a\x00b", "a\x1bb", "a\x7fb", "a\u0085b", "\xffa\xc3", "a\xed\xa0\x80b",
		"\xe0\x80\x80", "\xf4\x90\x80\x80", "\xf0\x9f\x98", "日本\xe6",
		strings.Repeat("é", 600),
		strings.Repeat("a", maxEvalName-1) + "é",
		strings.Repeat("a", maxEvalName-2) + "日",
		strings.Repeat("a", maxEvalName-3) + "😀",
		strings.Repeat("a", maxEvalName-4) + "\x00é",
		strings.Repeat("a", maxEvalName),
		strings.Repeat("n", 1<<20),
	} {
		want := cleanEvalName(name)
		v, err := m.EvalFile(bg, "", "Error().stack\n//# sourceURL="+name, EvalGlobal)
		if err != nil {
			t.Fatal(err)
		}
		r, err := v.Any()
		v.Free()
		s, ok := r.(string)
		if err != nil || !ok || s != "    at <eval> ("+want+":1:6)\n" {
			t.Errorf("name %.40q: stack %.80q, want the name %.40q", name, r, want)
		}
	}
	// a lone surrogate in the string given to eval, and a name cut in it
	for _, c := range []struct{ src, want string }{
		{`eval("Error().stack\n//# sourceURL=a\ud800b")`, "a\uFFFD\uFFFD\uFFFDb"},
		{`eval("Error().stack\n//# sourceURL=" + "a".repeat(1022) + "\udfff")`, strings.Repeat("a", 1022)},
	} {
		r, err := m.Eval(bg, c.src, EvalGlobal)
		if s, ok := r.(string); err != nil || !ok || !strings.HasPrefix(s, "    at <eval> ("+c.want+":1:6)\n") {
			t.Errorf("%.60s: stack %.80q, %v, want the name %.40q", c.src, r, err, c.want)
		}
	}
}

// TestSourceURLNone: code with no sourceURL comment keeps the names it had,
// <eval> for a script and <input> for eval and Function.
func TestSourceURLNone(t *testing.T) {
	m := newEvalFileVM(t)
	for _, c := range []struct{ code, want string }{
		{`Error().stack`, "    at <eval> (<eval>:1:6)\n"},
		{`eval("Error().stack")`, "    at <eval> (<input>:1:6)\n    at <eval> (<eval>:1:5)\n"},
		{`Function("return Error().stack")()`, "    at anonymous (<input>:3:13)\n    at <eval> (<eval>:1:33)\n"},
		{`Function("return Error().stack // sourceURL=no.js")()`, "    at anonymous (<input>:3:13)\n    at <eval> (<eval>:1:52)\n"},
	} {
		r, err := m.Eval(bg, c.code, EvalGlobal)
		if s, ok := r.(string); err != nil || !ok || s != c.want {
			t.Errorf("%s: stack %q, %v, want %q", c.code, r, err, c.want)
		}
	}
}
