// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.
// Object.defineProperty on a data property of the global object follows
// ValidateAndApplyPropertyDescriptor as on any object: a property that is
// neither configurable nor writable takes no other value, a configurable one
// that is not writable can be made writable again, and an accessor made a data
// property is not writable unless the descriptor says so. Code that reads or
// writes the name sees what the property holds, and so does a write on an
// object that has the global object as its prototype. The file is what Node
// 24 prints.
var out = []
function show(name, f) {
  var r
  try { r = f() } catch (e) { r = 'throws ' + e.name }
  out.push(name + ': ' + (typeof r === 'string' ? r : JSON.stringify(r)))
}
function desc(n) {
  var d = Object.getOwnPropertyDescriptor(globalThis, n)
  return d ? JSON.stringify(d) : 'none'
}
function readRo() { return ro }

// made by defineProperty, neither configurable nor writable
Object.defineProperty(globalThis, 'ro', { value: 1 })
show('ro other value', () => { Object.defineProperty(globalThis, 'ro', { value: 2 }); return ro })
show('ro Reflect other value', () => Reflect.defineProperty(globalThis, 'ro', { value: 3 }))
show('ro same value', () => { Object.defineProperty(globalThis, 'ro', { value: 1, writable: false, enumerable: false, configurable: false }); return ro })
show('ro writable true', () => Reflect.defineProperty(globalThis, 'ro', { writable: true }))
show('ro descriptor', () => desc('ro'))
show('ro read by a function', () => readRo())
show('ro strict write', () => { 'use strict'; ro = 4; return ro })
show('ro sloppy write', () => { ro = 5; return ro })
Object.defineProperty(globalThis, 'zero', { value: 0 })
show('+0 then -0', () => Reflect.defineProperty(globalThis, 'zero', { value: -0 }))
Object.defineProperty(globalThis, 'nan', { value: NaN })
show('NaN then NaN', () => Reflect.defineProperty(globalThis, 'nan', { value: NaN }))

// the built-in values of the global object
show('NaN', () => [Reflect.defineProperty(globalThis, 'NaN', { value: 1 }), String(NaN)])
show('undefined', () => [Reflect.defineProperty(globalThis, 'undefined', { value: 1 }), typeof undefined])
show('Infinity', () => [Reflect.defineProperty(globalThis, 'Infinity', { value: 0 }), Infinity])

// a var and a function declaration, made read-only
show('var made read-only', () => { Object.defineProperty(globalThis, 'v', { value: 5, writable: false }); return desc('v') })
show('var other value', () => { Object.defineProperty(globalThis, 'v', { value: 6 }); return v })
show('var same value', () => Reflect.defineProperty(globalThis, 'v', { value: 5 }))
show('function made read-only', () => { Object.defineProperty(globalThis, 'f', { writable: false }); return typeof f })
show('function other value', () => { Object.defineProperty(globalThis, 'f', { value: 7 }); return typeof f })

// configurable and not writable
Object.defineProperty(globalThis, 'cfg', { value: 1, configurable: true })
show('cfg other value', () => { Object.defineProperty(globalThis, 'cfg', { value: 2 }); return [cfg, desc('cfg')] })
show('cfg strict write', () => { 'use strict'; cfg = 3; return cfg })
show('cfg writable true', () => { Object.defineProperty(globalThis, 'cfg', { writable: true }); return desc('cfg') })
show('cfg strict write after', () => { 'use strict'; cfg = 4; return [cfg, globalThis.cfg] })
show('cfg property write after', () => { globalThis.cfg = 5; return cfg })
show('cfg writable false again', () => { Object.defineProperty(globalThis, 'cfg', { writable: false }); return desc('cfg') })
show('cfg strict write again', () => { 'use strict'; cfg = 6; return cfg })

// an accessor made a data property
Object.defineProperty(globalThis, 'acc', { get() { return 1 }, configurable: true })
show('accessor to data', () => { Object.defineProperty(globalThis, 'acc', { value: 2 }); return [acc, desc('acc')] })
show('accessor to data strict write', () => { 'use strict'; acc = 3; return acc })
Object.defineProperty(globalThis, 'accw', { get() { return 1 }, configurable: true })
show('accessor to writable data', () => { Object.defineProperty(globalThis, 'accw', { value: 2, writable: true }); accw = 3; return [accw, desc('accw')] })
// the global object on the prototype chain: a write of the name on an
// object below it adds an own property only while the global one is writable
function writeBelow(v) { var b = Object.create(globalThis); b.pw = v; return Object.prototype.hasOwnProperty.call(b, 'pw') }
Object.defineProperty(globalThis, 'pw', { value: 0, configurable: true })
show('below read-only', () => [writeBelow(1), writeBelow(2), writeBelow(3)])
show('below made writable', () => { Object.defineProperty(globalThis, 'pw', { writable: true }); return [writeBelow(1), writeBelow(2), writeBelow(3)] })
show('below read-only again', () => { Object.defineProperty(globalThis, 'pw', { writable: false }); return [writeBelow(1), writeBelow(2), writeBelow(3)] })

var o = {}
Object.defineProperty(o, 'acc', { get() { return 1 }, configurable: true })
show('plain object accessor to data', () => { Object.defineProperty(o, 'acc', { value: 2 }); return JSON.stringify(Object.getOwnPropertyDescriptor(o, 'acc')) })

var v = 1
function f() {}
out.join('\n')
