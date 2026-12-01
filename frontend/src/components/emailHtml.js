import DOMPurify from "dompurify";

// What the reader does to a mail's HTML before showing it, out of the
// component so it can be tested on its own: the body is attacker-controlled,
// and what this file lets through is what reaches the browser.

// cidKey keys a cid: reference the way the server keys it (inlineImages):
// unescaped, without angle brackets, in lower case.
export const cidKey = (ref) => {
  let id = ref;
  try {
    id = decodeURIComponent(ref);
  } catch {
    id = ref;
  }
  return id.trim().replace(/^</, "").replace(/>$/, "").trim().toLowerCase();
};

// The only addresses a picture may come from without the person's say-so:
// a part of the mail itself (cid:, replaced by the downloaded copy) and bytes
// carried in the HTML (data:). Everything else goes out over the network, and
// over the network a picture is a read receipt: the sender's server learns the
// mail was opened, when, and from which address.
//
// It is judged on the address as the browser resolves it, never on the text:
// "http:t.example/p.gif", "\\t.example/p.gif" or a tab inside the scheme all
// load from t.example while matching no pattern written for "http://". A text
// that does not resolve at all is treated as remote too: closed by default.
const STAYS_LOCAL = new Set(["cid:", "data:"]);

export const isRemoteUrl = (raw) => {
  const value = String(raw ?? "").trim();
  if (value === "") return false;
  try {
    return !STAYS_LOCAL.has(new URL(value, window.location.href).protocol);
  } catch {
    return true;
  }
};

// The attributes through which HTML fetches a picture or a media file on its
// own, on any element that survived the sanitiser.
const FETCHING_ATTRIBUTES = ["src", "poster", "background", "data"];

// Whether an inline style would fetch from the network: a url() that is not
// local, an image-set() or an @import. CSS escapes (\75rl, a backslash before
// any letter) can spell any of them past a pattern, and a mail has no need
// for them, so a style holding a backslash counts as fetching. Such a style
// is dropped whole when remote pictures are hidden: losing a background
// colour is the price of not sending a read receipt.
const CSS_URL = /url\s*\(\s*(['"]?)(.*?)\1\s*\)/gi;
const styleFetches = (style) => {
  if (style.includes("\\")) return true;
  if (/image-set\s*\(|@import/i.test(style)) return true;
  return Array.from(style.matchAll(CSS_URL)).some((m) => isRemoteUrl(m[2]));
};

// Sanitising is not optional here: the body is attacker-controlled HTML. On top
// of DOMPurify's default stripping, every surviving link is forced to open in a
// new tab with rel="noopener" so a marketing email can never navigate the app
// away from itself or reach back through window.opener. drawn maps a cid to
// the object URL of the picture downloaded for it, put in place after the
// sanitising, so nothing the sender wrote decides what URL an image gets.
// A Map, not an object: a cid: named "constructor" or "__proto__" must find
// nothing rather than the object's prototype. served holds the cids the
// server serves (inlineImages): an image naming another one (past the 30 the
// server draws, an SVG, a part the mail does not have) would only ever be a
// broken picture, so it is taken out, and counted in hidden for the line
// that says so.
//
// Unless allowRemote, everything that would fetch from the network is taken
// out before the browser ever sees it, and counted in remote for the banner
// that offers to show it.
export function renderHtml(
  html,
  drawn = new Map(),
  served = new Set(),
  allowRemote = false,
) {
  const clean = DOMPurify.sanitize(html, {
    USE_PROFILES: { html: true },
    FORBID_TAGS: [
      "style",
      "form",
      "input",
      "button",
      "iframe",
      "object",
      "embed",
    ],
    FORBID_ATTR: ["srcset", "formaction", "ping"],
  });
  const doc = new DOMParser().parseFromString(
    `<div>${clean}</div>`,
    "text/html",
  );
  doc.querySelectorAll("a[href]").forEach((a) => {
    a.setAttribute("target", "_blank");
    a.setAttribute("rel", "noopener noreferrer nofollow");
  });

  let hidden = 0;
  let remote = 0;
  if (!allowRemote) {
    doc.querySelectorAll("*").forEach((el) => {
      FETCHING_ATTRIBUTES.forEach((name) => {
        if (el.hasAttribute(name) && isRemoteUrl(el.getAttribute(name))) {
          el.removeAttribute(name);
          remote += 1;
        }
      });
      const style = el.getAttribute("style");
      if (style && styleFetches(style)) {
        el.removeAttribute("style");
        remote += 1;
      }
    });
  }
  doc.querySelectorAll("img").forEach((img) => {
    img.setAttribute("loading", "lazy");
    img.setAttribute("referrerpolicy", "no-referrer");
    const src = (img.getAttribute("src") || "").trim();
    if (!allowRemote && !src) {
      // Its remote src was taken out above: nothing left to draw.
      img.remove();
      return;
    }
    if (/^cid:/i.test(src)) {
      const key = cidKey(src.slice(4));
      const url = drawn.get(key);
      if (url) {
        img.setAttribute("src", url);
      } else if (!served.has(key)) {
        img.remove();
        hidden += 1;
      }
    }
  });
  return { html: doc.body.firstChild?.innerHTML || "", hidden, remote };
}
