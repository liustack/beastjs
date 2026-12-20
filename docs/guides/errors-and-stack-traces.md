---
summary: 'How to read a JavaScript exception in Go with beastjs: the Error type and its fields, stack traces, file names for scripts and modules, syntax errors, errors thrown from Go, and errors a script caught'
description: 'Read JavaScript errors in Go with beastjs: get the name, message and stack of an exception, name scripts for readable traces, and throw errors from Go.'
audience: app
order: 4
read_when:
  - A script throws and the Go program needs the error name, message or stack
  - A stack trace says <eval> and not the name of the file
  - Reporting a JavaScript syntax error with its line and column
  - Throwing a specific kind of error, such as RangeError, from a Go function
---

# Read JavaScript errors and stack traces in Go

When a script throws and nothing catches it, the call returns an `error`. Its type is `*beastjs.Error`, and `errors.As` finds it. It carries what JavaScript knows about the exception.

## Read the exception

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/liustack/beastjs"
)

func main() {
	vm, err := beastjs.NewVM(nil)
	if err != nil {
		log.Fatal(err)
	}
	defer vm.Close()
	ctx := context.Background()

	// EvalFileValue names the script, so its stack says where the error is.
	script := `function load() {
  throw new RangeError('too big')
}
function run() { load() }
run()`
	_, err = vm.EvalFileValue(ctx, "app/main.js", script)

	var e *beastjs.Error
	if errors.As(err, &e) {
		fmt.Printf("name: %s\nmessage: %s\nstack:\n%s\n", e.Name, e.Message, e.Stack)
	}

	// A syntax error has no stack, but it has a place.
	_, err = vm.EvalFileValue(ctx, "broken.js", "let a = ;\n")
	if errors.As(err, &e) {
		fmt.Printf("%s: %s (%s line %d, column %d)\n", e.Name, e.Message, e.FileName, e.LineNumber, e.ColumnNumber)
	}

	// A script can throw any value. Name and Message are empty for a number.
	_, err = vm.Eval(ctx, `throw 42`)
	if errors.As(err, &e) {
		fmt.Printf("name=%q message=%q text=%q\n", e.Name, e.Message, err.Error())
	}

	// Eval has no file name: the stack says <eval>.
	_, err = vm.Eval(ctx, "\n\nundefinedFunction()")
	if errors.As(err, &e) {
		fmt.Printf("%s: %s\n%s", e.Name, e.Message, e.Stack)
	}
}
```
```text
name: RangeError
message: too big
stack:
    at load (app/main.js:2:23)
    at run (app/main.js:4:22)
    at <eval> (app/main.js:5:4)

SyntaxError: unexpected token in expression: ';' (broken.js line 1, column 9)
name="" message="" text="42"
ReferenceError: 'undefinedFunction' is not defined
    at <eval> (<eval>:3:1)
```

`*beastjs.Error` has these fields:

| Field | What it holds |
| --- | --- |
| `Name` | The `name` of the exception, such as `TypeError`. Empty when the script threw a value that is not an object, such as `throw 42` |
| `Message` | The `message` of the exception, empty for the same reason |
| `Stack` | The `stack` property: one line for each call, `at function (file:line:column)` |
| `FileName`, `LineNumber`, `ColumnNumber` | Where a **syntax error** is. Set for a syntax error only: the error of a script that ran has its place in `Stack` |

`err.Error()` is `Name: Message` followed by the stack, as the engine writes it. For `throw 42` it is `42`, and for any other thrown value that is not an error it is the string of that value.

A JavaScript error that your Go code made on its own, as `&beastjs.Error{Name: "RangeError", Message: "..."}`, prints as `RangeError: ...` with no stack.

## Name your scripts

`Eval` has no file name, so its frames say `<eval>`. Use `EvalFileValue(ctx, name, js)` to give a script a name (nothing is read from disk), and `EvalModule(ctx, name, js)` names a module with its first argument. The name then shows in every frame and in a syntax error. It is cleaned to one line of valid UTF-8 and at most 1,024 bytes. Free the `Value` that `EvalFileValue` returns.

A comment `//# sourceURL=NAME` at the end of a piece of code names that code in the frames. It works for a script, and for code a script builds from a string with `eval` or `new Function`, and it wins over the name you gave in what is shown:

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/liustack/beastjs"
)

func main() {
	vm, err := beastjs.NewVM(nil)
	if err != nil {
		log.Fatal(err)
	}
	defer vm.Close()
	ctx := context.Background()

	// A custom error class keeps its own name.
	_, err = vm.Eval(ctx, `class AppError extends Error {
  constructor(message) { super(message); this.name = 'AppError' }
}
throw new AppError('bad input')`)
	var e *beastjs.Error
	if errors.As(err, &e) {
		fmt.Println(e.Name, "-", e.Message)
	}

	// A comment names code that was generated or compiled from a string.
	_, err = vm.Eval(ctx, "throw new Error('x')\n//# sourceURL=generated/page.js")
	if errors.As(err, &e) {
		fmt.Print(e.Stack)
	}

	// An error the script caught can be read from Go as a Value.
	caught, err := vm.EvalValue(ctx, `(() => { try { null.x } catch (e) { return e } })()`)
	if err != nil {
		log.Fatal(err)
	}
	defer caught.Free()
	ce := beastjs.ErrorFromValue(caught)
	fmt.Println(ce.Name, "-", ce.Message)

	// An error from a Go function becomes a JavaScript error.
	vm.SetGlobal("fail", func() error { return errors.New("db is down") })
	_, err = vm.Eval(ctx, `fail()`)
	fmt.Println(err)

	// Return an *Error to choose the JavaScript class.
	vm.SetGlobal("tooBig", func() error {
		return &beastjs.Error{Name: "RangeError", Message: "value is too big"}
	})
	ok, _ := vm.Eval(ctx, `try { tooBig() } catch (e) { e instanceof RangeError }`)
	fmt.Println(ok)
}
```
```text
AppError - bad input
    at <eval> (generated/page.js:1:16)
TypeError - cannot read property 'x' of null
TypeError: db is down
true
```

Line numbers stay those of the source the engine compiled. The body of a `new Function(...)` starts on line 3, as in V8.

## Throw errors from Go

- A Go function that returns an `error` throws a `TypeError` with the text of the error, as in `TypeError: db is down` above.
- To pick the kind, return a `*beastjs.Error` with `Name` set to `Error`, `TypeError`, `RangeError`, `SyntaxError`, `ReferenceError` or `InternalError`. The script then sees an instance of that class. Any other name is thrown as an `Error`.
- Messages of the typed errors are cut at 255 bytes.

## Read an error a script caught

A script that catches an exception does not return an `error`. If the script hands the exception to Go, as a return value or as the argument of a Go function, read it with `beastjs.ErrorFromValue(v)`. It borrows `v` and fills the same fields. It runs JavaScript, such as a getter of `message`, so it is bounded by the timeout.

## Tell an exception from a stop

A timeout, a canceled context and running out of memory also come back as a `*beastjs.Error`, but no script made them. Test them first with `errors.Is`: see [Timeouts and memory limits](timeouts-and-memory-limits.md#tell-what-ended-the-call). A promise that is rejected and never handled is not an error of any call: see [Promises and async/await](promises-and-async.md#find-rejections-nobody-handled).
