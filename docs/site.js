// Motion only: the page is complete without this file, and nothing here runs
// when the visitor asks for reduced motion.
(function () {
  if (!("IntersectionObserver" in window) || matchMedia("(prefers-reduced-motion: reduce)").matches) return;

  // Hero: start with everything mixed up, then raise the fence once it is in view.
  var off = document.getElementById("f-off"), on = document.getElementById("f-on");
  var demo = document.querySelector(".demo"), touched = false;
  if (off && on && demo) {
    off.checked = true;
    demo.addEventListener("input", function () { touched = true; });
    var look = new IntersectionObserver(function (e) {
      if (!e[0].isIntersecting) return;
      look.disconnect();
      setTimeout(function () { if (!touched) on.checked = true; }, 1500);
    }, { threshold: .4 });
    look.observe(demo);
  }

  // Everything below appears as it is reached, one after the other within a group.
  var seen = new IntersectionObserver(function (list) {
    list.forEach(function (e) {
      if (!e.isIntersecting) return;
      e.target.classList.add("in");
      seen.unobserve(e.target);
    });
  }, { rootMargin: "0px 0px -8% 0px" });
  document.querySelectorAll("section:not(.hero) :is(.eyebrow, h2, .sub, .blend > li, .steps > li, .shot, .tbl, .win, .ticks > li, .plat, .limits, .know > li, details, .cta)").forEach(function (el) {
    var i = Array.prototype.indexOf.call(el.parentNode.children, el);
    el.style.setProperty("--d", Math.min(i, 5) * 80 + "ms");
    el.classList.add("rv");
    seen.observe(el);
  });
})();
