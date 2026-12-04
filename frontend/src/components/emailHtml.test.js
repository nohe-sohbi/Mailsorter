import { renderHtml, isRemoteUrl } from "./emailHtml";

// What leaves the reader is what the browser fetches. These tests read the
// HTML renderHtml hands to the screen, the way the screen receives it.

const shown = (html, allowRemote = false) =>
  renderHtml(html, new Map(), new Set(), allowRemote);

describe("remote pictures are taken out unless allowed", () => {
  const remoteForms = {
    "plain https": '<img src="https://t.example/p.gif">',
    "plain http": '<img src="http://t.example/p.gif">',
    "protocol-relative": '<img src="//t.example/p.gif">',
    // The four forms that walked past a pattern on the text, found by review:
    // the browser resolves each of them to a request to t.example.
    "scheme without slashes": '<img src="http:t.example/p.gif">',
    backslashes: '<img src="\\\\t.example/p.gif">',
    "newline inside the scheme": '<img src="h&#10;ttps://t.example/p.gif">',
    "tab inside the scheme": '<img src="ht&#9;tp://t.example/p.gif">',
    "relative path": '<img src="p.gif">',
  };
  Object.entries(remoteForms).forEach(([name, html]) => {
    test(`${name}: removed and counted`, () => {
      const out = shown(html);
      expect(out.html).not.toMatch(/t\.example|p\.gif/);
      expect(out.remote).toBeGreaterThan(0);
    });
  });

  test("a background attribute pointing outside is removed", () => {
    const out = shown('<table background="https://t.example/bg.png"><tr><td>x</td></tr></table>');
    expect(out.html).not.toContain("t.example");
    expect(out.remote).toBe(1);
  });

  test("a style fetching a remote url() is dropped", () => {
    const out = shown('<div style="background-image: url(https://t.example/bg.png); color: red">x</div>');
    expect(out.html).not.toContain("t.example");
    expect(out.remote).toBe(1);
  });

  test("a style spelling url() with CSS escapes is dropped", () => {
    const out = shown('<div style="background: \\75rl(https://t.example/bg.png)">x</div>');
    expect(out.html).not.toContain("t.example");
    expect(out.remote).toBe(1);
  });

  // Five styles a browser fetches from while a pattern on the text sees no
  // remote url(): an url( never closed, quotes that do not pair, an encoded
  // quote, border-image, and a data: url swallowing the real one.
  const sneakyStyles = {
    "url( never closed": "background-image:url(https://t.example/s2.png",
    "quoted, never closed": "background-image:url('https://t.example/s3.png'",
    "encoded quotes": "background:url(&quot;https://t.example/x5.png&quot;",
    "border-image": "border:5px solid; border-image:url(https://t.example/x4.png",
    "data: url swallowing the next": "--a:url('data:,a' x); background-image:url(https://t.example/s4.png); --b:')",
    "the src() function": "background-image:image(src('https://t.example/s5.png'))",
  };
  Object.entries(sneakyStyles).forEach(([name, style]) => {
    test(`style with ${name}: dropped`, () => {
      const out = shown(`<div style="${style}">x</div>`);
      expect(out.html).not.toContain("t.example");
      expect(out.remote).toBe(1);
    });
  });

  test("a video poster pointing outside is removed", () => {
    const out = shown('<video poster="https://t.example/poster.jpg"></video>');
    expect(out.html).not.toContain("t.example");
  });
});

describe("what stays", () => {
  test("data: pictures stay, they fetch nothing", () => {
    const out = shown('<img src="data:image/gif;base64,R0lGODlhAQABAAAAACw=">');
    expect(out.html).toContain("data:image/gif");
    expect(out.remote).toBe(0);
  });

  test("a cid: picture the server serves is put in place", () => {
    const out = renderHtml(
      '<img src="cid:logo@acme">',
      new Map([["logo@acme", "blob:local-copy"]]),
      new Set(["logo@acme"]),
    );
    expect(out.html).toContain("blob:local-copy");
    expect(out.remote).toBe(0);
  });

  test("a plain style stays", () => {
    const out = shown('<p style="color: red; font-weight: bold">x</p>');
    expect(out.html).toContain("color: red");
    expect(out.remote).toBe(0);
  });

  test("with allowRemote, remote pictures are kept, without referrer", () => {
    const out = shown('<img src="https://t.example/p.gif">', true);
    expect(out.html).toContain("https://t.example/p.gif");
    expect(out.html).toContain('referrerpolicy="no-referrer"');
    expect(out.remote).toBe(0);
  });

  test("links still open in a new tab without an opener", () => {
    const out = shown('<a href="https://boutique.example/soldes">Soldes</a>');
    expect(out.html).toContain('target="_blank"');
    expect(out.html).toContain("noopener");
  });
});

describe("isRemoteUrl", () => {
  test.each([
    ["https://t.example/p.gif", true],
    ["//t.example/p.gif", true],
    ["http:t.example", true],
    ["cid:logo@acme", false],
    ["data:image/png;base64,AAAA", false],
    ["", false],
  ])("isRemoteUrl(%p) = %p", (url, want) => {
    expect(isRemoteUrl(url)).toBe(want);
  });
});
