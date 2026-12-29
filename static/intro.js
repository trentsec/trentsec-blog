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
    // The untyped part is hidden but still takes its space, so nothing moves.
    var typed = document.createElement("span");
    var caret = document.createElement("span");
    var rest = document.createElement("span");
    caret.className = "caret";
    rest.className = "rest";
    rest.textContent = text;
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
      typed.textContent = chars.slice(0, n).join("");
      rest.textContent = chars.slice(n).join("");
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
