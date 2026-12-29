// Title intro: on the first page opened in a tab, the header title types out and
// the cursor then blinks. Loaded synchronously in <head> so that the full title
// never shows before typing starts. Without it the title is simply there.
(function () {
  "use strict";
  var root = document.documentElement;
  try {
    if (sessionStorage.getItem("intro")) return;
    sessionStorage.setItem("intro", "seen");
  } catch (e) {
    return; // No storage: skip, rather than replay on every page.
  }
  if (matchMedia("(prefers-reduced-motion: reduce)").matches) return;
  root.dataset.intro = "wait"; // CSS hides the name until it can be typed.

  document.addEventListener("DOMContentLoaded", function () {
    var name = document.querySelector(".site-title .name");
    if (!name) return;
    var text = name.textContent;
    var chars = Array.from(text);
    // Typed text, then the cursor over the next character, then the rest, which
    // is hidden but still takes its space. The cursor is in the normal text flow:
    // Safari did not repaint a positioned one as the text before it grew.
    var typed = document.createElement("span");
    var caret = document.createElement("span");
    var rest = document.createElement("span");
    caret.className = "caret";
    rest.className = "rest";
    var shown;
    function show(n) {
      if (n === shown) return;
      shown = n;
      typed.textContent = chars.slice(0, n).join("");
      caret.textContent = chars[n];
      rest.textContent = chars.slice(n + 1).join("");
    }
    show(0);
    name.textContent = "";
    name.append(typed, caret, rest);
    root.dataset.intro = "type";

    var start;
    // Frames pause in a background tab, so typing waits until it is seen, and
    // progress follows the clock, so it cannot stick half way.
    var frame = requestAnimationFrame(function step(now) {
      if (start === undefined) start = now;
      var n = Math.floor((now - start) / 1000 * chars.length); // 1s in all
      if (n >= chars.length) return finish("blink");
      show(n);
      frame = requestAnimationFrame(step);
    });

    function finish(state) {
      cancelAnimationFrame(frame);
      name.textContent = text;
      root.dataset.intro = state;
    }
    // A page kept for Back must not resume typing or blinking.
    addEventListener("pagehide", function () { finish("done"); });
  });
})();
