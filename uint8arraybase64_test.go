// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

import "testing"

// The eval timeout stops the base64 and hex functions of a Uint8Array within
// a few polls: toBase64 and toHex write their string a MiB at a time with a
// read of the interrupt flag before each step, and fromBase64, fromHex,
// setFromBase64 and setFromHex read it every MiB of the string they decode,
// in the groups of four characters, the groups that white space breaks up,
// and the white space itself, before and after the padding, and a long string
// given as an option is converted with the reads. A stop frees the
// string or the bytes being made. Before, each went over 64 MiB in one go,
// for hundreds of polls past the request.
func TestUint8ArrayBase64Stops(t *testing.T) {
	const setup = `var n = 1 << 26, u = new Uint8Array(n).fill(7), d = new Uint8Array(n).fill(5); `
	// u is only read, and d is what setFromBase64 and setFromHex write: a 7
	// or the 5 it was at each place
	const after = `[u.length === n, u[0], u[n - 1], d.length === n, d[0] === 7 || d[0] === 5, d[n - 1] === 7 || d[n - 1] === 5].join()`
	const want = "true,7,7,true,true,true"
	for _, c := range []struct{ name, setup, call, result string }{
		{"toBase64", `0`, `u.toBase64()`, `r.length === 4 * Math.ceil(n / 3) && r.startsWith('BwcH') && r.endsWith('BwcHBw==')`},
		{"toHex", `0`, `u.toHex()`, `r.length === 2 * n && r.startsWith('0707') && r.endsWith('0707')`},
		{"fromBase64", `var s = u.toBase64(); 0`, `Uint8Array.fromBase64(s)`, `r.length === n && r[0] === 7 && r[n - 1] === 7`},
		{"fromHex", `var s = u.toHex(); 0`, `Uint8Array.fromHex(s)`, `r.length === n && r[0] === 7 && r[n - 1] === 7`},
		{"setFromBase64", `var s = u.toBase64(); 0`, `d.setFromBase64(s)`, `r.read === s.length && r.written === n && d[0] === 7 && d[n >> 1] === 7 && d[n - 1] === 7`},
		{"setFromHex", `var s = u.toHex(); 0`, `d.setFromHex(s)`, `r.read === s.length && r.written === n && d[0] === 7 && d[n >> 1] === 7 && d[n - 1] === 7`},
		{"fromBase64 of groups", `var s = 'BwcH\n'.repeat(n >> 3); 0`, `Uint8Array.fromBase64(s)`, `r.length === 3 * (n >> 3) && r[0] === 7 && r[r.length - 1] === 7`},
		{"fromBase64 of spaces", `var s = ' '.repeat(n); 0`, `Uint8Array.fromBase64(s)`, `r.length === 0`},
		{"a long alphabet", `var e = '\u00e9'.repeat(n); 0`, `(function () { try { u.subarray(0, 3).toBase64({ alphabet: e }) } catch (x) { return x instanceof TypeError } })()`, `r === true`},
		{"a long lastChunkHandling", `var e = '\u00e9'.repeat(n); 0`, `(function () { try { Uint8Array.fromBase64('AAAA', { lastChunkHandling: e }) } catch (x) { return x instanceof TypeError } })()`, `r === true`},
		{"fromBase64 of padding", `var s = 'Bw=' + ' '.repeat(n >> 1) + '=' + ' '.repeat(n >> 1); 0`, `Uint8Array.fromBase64(s)`, `r.length === 1 && r[0] === 7`},
	} {
		t.Run(c.name, func(t *testing.T) { bufferCallStops(t, setup+c.setup, c.call, c.result, after, want) })
	}
}

// The base64 and hex functions of a Uint8Array give the same results on a
// long input as on a short one. They read the interrupt flag every 65,536
// characters, so each is run on inputs whose length, white space, padding,
// last group, error and full target fall at each place around a step, and
// compared with the same function on pieces shorter than a step, which
// never read the flag.
func TestUint8ArrayBase64Long(t *testing.T) {
	m, err := NewVM(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	m.setMemoryLimit(NoLimit)
	if err := m.setEvalTimeout(0); err != nil {
		t.Fatal(err)
	}
	v, err := m.Eval(bg, `(function () {
  var bad = [];
  function eq(a, b) {
    if (a.length !== b.length) return false;
    for (var i = 0; i < a.length; i++) if (a[i] !== b[i]) return false;
    return true;
  }
  function run(f) { try { return f() } catch (e) { return e instanceof SyntaxError ? 'SyntaxError' : 'other: ' + e } }

  // the whole against pieces of 3,000 bytes, a multiple of 3
  var sizes = [0, 1, 2, 3, 32767, 32768, 32769, 49151, 49152, 49153, 65535, 65536, 65537,
               98303, 98304, 98305, 147455, 147456, 147457, 200000];
  for (var n of sizes) {
    var u = new Uint8Array(n);
    for (var i = 0; i < n; i++) u[i] = (i * 131 + (i >> 8) * 7 + 3) & 255;
    var ref64 = '', refhex = '';
    for (var o = 0; o < n; o += 3000) {
      var piece = u.subarray(o, Math.min(n, o + 3000));
      ref64 += piece.toBase64();
      refhex += piece.toHex();
    }
    var s = u.toBase64(), h = u.toHex();
    if (s !== ref64) bad.push('toBase64 ' + n);
    if (h !== refhex) bad.push('toHex ' + n);
    var url = ref64.replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
    if (u.toBase64({ alphabet: 'base64url', omitPadding: true }) !== url) bad.push('toBase64 base64url ' + n);
    if (!eq(Uint8Array.fromBase64(s), u)) bad.push('fromBase64 ' + n);
    if (!eq(Uint8Array.fromBase64(url, { alphabet: 'base64url' }), u)) bad.push('fromBase64 base64url ' + n);
    if (!eq(Uint8Array.fromHex(h), u)) bad.push('fromHex ' + n);
    if (!eq(Uint8Array.fromHex(h.toUpperCase()), u)) bad.push('fromHex upper ' + n);
    var d = new Uint8Array(n + 5).fill(1), r = d.setFromBase64(s);
    if (r.read !== s.length || r.written !== n || !eq(d.subarray(0, n), u) || d[n] !== 1) bad.push('setFromBase64 ' + n);
    d = new Uint8Array(n + 5).fill(1), r = d.setFromHex(h);
    if (r.read !== h.length || r.written !== n || !eq(d.subarray(0, n), u) || d[n] !== 1) bad.push('setFromHex ' + n);
    // a target that is full before the end of the string
    for (var cut of [1, 2, 3, 4]) {
      if (n < cut) continue;
      d = new Uint8Array(n - cut), r = d.setFromHex(h);
      if (r.read !== 2 * (n - cut) || r.written !== n - cut || !eq(d, u.subarray(0, n - cut))) bad.push('setFromHex of ' + n + ' into ' + (n - cut));
      d = new Uint8Array(n - cut), r = d.setFromBase64(s);
      var whole = n - cut - (n - cut) % 3;
      if (n % 3 && n - cut > n - n % 3) whole = n - n % 3; // the last group does not fit
      if (r.written !== whole || r.read !== whole / 3 * 4 || !eq(d.subarray(0, whole), u.subarray(0, whole))) bad.push('setFromBase64 of ' + n + ' into ' + (n - cut) + ': ' + r.read + ' ' + r.written);
    }
  }

  // an error at each place around a step of the hex decode
  for (var len of [65534, 65536, 65538, 131072, 131074]) {
    var ok = '5a'.repeat(len / 2);
    if (run(function () { return Uint8Array.fromHex(ok).length }) !== len / 2) bad.push('fromHex of ' + len);
    if (run(function () { return Uint8Array.fromHex(ok + '5') }) !== 'SyntaxError') bad.push('fromHex of an odd ' + len);
    // an odd length is an error before any byte is written
    var d4 = new Uint8Array(len).fill(1);
    if (run(function () { return d4.setFromHex(ok + '5') }) !== 'SyntaxError' || d4[0] !== 1 || d4[len - 1] !== 1) bad.push('setFromHex of an odd ' + len);
    // and another error after the bytes before it are
    d4 = new Uint8Array(len).fill(1);
    if (run(function () { return d4.setFromHex(ok.slice(0, len - 2) + 'zz') }) !== 'SyntaxError' || d4[0] !== 0x5a || d4[len / 2 - 2] !== 0x5a || d4[len / 2 - 1] !== 1) bad.push('setFromHex of an error at the end of ' + len);
    for (var at of [len - 65538, len - 65537, len - 65536, len - 65535, len - 2, len - 1]) {
      if (at < 0) continue;
      var e = ok.slice(0, at) + 'g' + ok.slice(at + 1);
      if (run(function () { return Uint8Array.fromHex(e) }) !== 'SyntaxError') bad.push('fromHex with g at ' + at + ' of ' + len);
      if (run(function () { return new Uint8Array(len).setFromHex(e) }) !== 'SyntaxError') bad.push('setFromHex with g at ' + at + ' of ' + len);
    }
  }

  // an end x after white space and whole groups that put it at each place
  // around a step: the bytes, the count read and the error are those of x
  // alone after the zeros of the groups
  var ends = ['', 'QUJD', 'QU JD', ' Q U\nJ D ', 'QUJDRA==', 'QUJDRA', 'QUJDR', 'QUJDRA=', 'QUJDRA= =', 'QUJDRA==  ',
              'QUJDRA = = ', 'QUJDRE==', 'QUJDRUY=', 'QUJDRUY', 'QUJDRUZ=', 'QUJD!AAA', 'QUJDRA==QUJD', 'QUJD=', '=', 'QUJDR A = =',
              'QUJD RUZH SElK', 'QUJDRUZHSElKTE1OT1BR', 'QUJDRUZHSElKTE1OT1BRUg==', '\t\n\f\r QUJD'];
  var kinds = [undefined, { lastChunkHandling: 'loose' }, { lastChunkHandling: 'strict' }, { lastChunkHandling: 'stop-before-partial' }];
  function set(s, cap, o, skip) {
    return run(function () {
      var d = new Uint8Array(cap).fill(1), r = d.setFromBase64(s, o);
      return [r.read, r.written, d.subarray(0, skip).toHex(), d.subarray(skip).join()];
    });
  }
  var alone = new Map();
  for (var x of ends) for (var ki = 0; ki < kinds.length; ki++) {
    var a = [run(function () { return Uint8Array.fromBase64(x, kinds[ki]).join() })];
    for (var c = 0; c <= 18; c++) a.push(set(x, c, kinds[ki], 0));
    alone.set(x + '|' + ki, a);
  }
  for (var base of [16384, 32768]) for (var dk = -5; dk <= 1; dk++) for (var w = 0; w < 4; w++) {
    var k = base + dk, p = ' '.repeat(w) + 'AAAA'.repeat(k), zeros = '00'.repeat(3 * k);
    // the targets: all of them where the end of the groups is at the step
    var caps = base === 16384 && dk >= -2 && dk <= 0 ? [0, 1, 2, 3, 4, 5, 6, 18] : base === 16384 ? [2, 18] : [];
    for (var x of ends) for (var ki = 0; ki < kinds.length; ki++) {
      var a = alone.get(x + '|' + ki), where = ' of ' + JSON.stringify(x) + ' after ' + w + ' spaces and ' + k + ' groups, kind ' + ki;
      var got = run(function () {
        var r = Uint8Array.fromBase64(p + x, kinds[ki]);
        return r.subarray(0, 3 * k).toHex() === zeros ? r.subarray(3 * k).join() : 'not the zeros';
      });
      if (got !== a[0]) bad.push('fromBase64' + where + ': ' + got);
      for (var c of caps) {
        var want = a[1 + c], g = set(p + x, 3 * k + c, kinds[ki], 3 * k);
        if (want === 'SyntaxError' ? g !== want : g === 'SyntaxError' || g[0] !== w + 4 * k + want[0] || g[1] !== 3 * k + want[1] || g[2] !== zeros || g[3] !== want[3])
          bad.push('setFromBase64 into ' + (3 * k + c) + where + ': ' + (g === 'SyntaxError' ? g : g[0] + ' ' + g[1] + ' ' + g[3]));
      }
    }
    if (bad.length > 20) break;
  }

  // white space of more than a step, before the padding, inside it and after it
  var sp = ' '.repeat(70000);
  for (var c of [[sp, ''], [sp + sp + sp, ''], ['QUJD' + sp, '65,66,67'], [sp + 'QUJD', '65,66,67'], ['QUJD' + sp + 'RA==' + sp, '65,66,67,68'],
                 ['QUJDRA' + sp + sp + '==', '65,66,67,68'], ['QUJDRA=' + sp + sp + '=' + sp + sp, '65,66,67,68'], ['QUJDRUY' + sp + '=' + sp, '65,66,67,69,70'],
                 ['QUJDRA=' + sp + 'A', 'SyntaxError'], ['QUJDRA==' + sp + 'A', 'SyntaxError'], ['Q' + sp + 'U' + sp + 'J' + sp + 'D', '65,66,67'], ['QUJDR' + sp, 'SyntaxError']]) {
    for (var ki = 0; ki < 3; ki++) {
      var got = run(function () { return Uint8Array.fromBase64(c[0], kinds[ki]).join() });
      if (got !== c[1]) bad.push('fromBase64 of ' + c[0].replace(/ +/g, '_') + ', kind ' + ki + ': ' + got);
    }
  }
  var d = new Uint8Array(8), r = d.setFromBase64('QUJD' + sp + sp + 'RA', { lastChunkHandling: 'stop-before-partial' });
  if (r.read !== 4 || r.written !== 3) bad.push('stop-before-partial after white space: ' + r.read + ' ' + r.written);
  return bad.slice(0, 20).join('\n');
})()`)
	if err != nil {
		t.Fatal(err)
	}
	if v != "" {
		t.Fatalf("differences:\n%v", v)
	}
}
