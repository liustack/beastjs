# Tests of web-platform-tests

`wpt/*.any.js` and `wpt/resources/encodings.js` are copied unchanged from
`encoding/` of github.com/web-platform-tests/wpt at commit
`c0f9d798dc8022ad2cf58eca999e7cc48c199dc8` (2026-12-22): the files that test
TextEncoder, and TextDecoder with UTF-8. They run on `../url/harness.js`, which
is ours. The license of web-platform-tests is in
[WPT-LICENSE.md](WPT-LICENSE.md).

`known-failures.txt` is ours: the tests a VM does not pass, each with its
reason.
