// Renders the page's Mermaid diagrams and opens each in a full-screen viewer
// with zoom and pan. Loaded only on pages that contain a diagram.
(function () {
  "use strict";
  var dark = matchMedia("(prefers-color-scheme: dark)").matches;
  mermaid.initialize({ startOnLoad: false, securityLevel: "strict", theme: dark ? "dark" : "default" });
  mermaid.run({ querySelector: "pre.mermaid" }).then(enhance, enhance);

  function enhance() {
    document.querySelectorAll("pre.mermaid").forEach(function (pre) {
      var svg = pre.querySelector("svg");
      if (!svg || pre.dataset.viewer) return;
      pre.dataset.viewer = "1";
      pre.classList.add("diagram");
      pre.title = "Open diagram";
      var btn = document.createElement("button");
      btn.type = "button";
      btn.className = "diagram-open";
      btn.setAttribute("aria-label", "Open diagram");
      btn.textContent = "⤢";
      pre.appendChild(btn);
      pre.addEventListener("click", function () { open(svg, pre); });
    });
  }

  // Size of the diagram in its own units, from its viewBox.
  function size(svg) {
    var vb = svg.viewBox && svg.viewBox.baseVal;
    if (vb && vb.width && vb.height) return { w: vb.width, h: vb.height };
    var r = svg.getBoundingClientRect();
    return { w: r.width || 800, h: r.height || 600 };
  }

  function open(svg, origin) {
    var s = size(svg);
    var copy = svg.cloneNode(true);
    // Keep the style attribute: Mermaid keeps the diagram's theme there as CSS variables.
    copy.style.maxWidth = "none";
    copy.setAttribute("width", s.w);
    copy.setAttribute("height", s.h);

    var view = document.createElement("div");
    view.className = "diagram-view";
    view.setAttribute("role", "dialog");
    view.setAttribute("aria-modal", "true");
    view.setAttribute("aria-label", "Diagram");
    view.innerHTML =
      '<div class="diagram-bar">' +
      '<button type="button" data-a="out" aria-label="Zoom out">−</button>' +
      '<span class="diagram-zoom"></span>' +
      '<button type="button" data-a="in" aria-label="Zoom in">+</button>' +
      '<button type="button" data-a="fit">Fit</button>' +
      '<button type="button" data-a="one">100%</button>' +
      '<button type="button" data-a="tab">Open in new tab</button>' +
      '<button type="button" data-a="close" aria-label="Close">✕</button>' +
      "</div><div class=\"diagram-stage\"><div class=\"diagram-canvas\"></div></div>";
    var stage = view.querySelector(".diagram-stage");
    var canvas = view.querySelector(".diagram-canvas");
    var label = view.querySelector(".diagram-zoom");
    canvas.appendChild(copy);
    document.body.appendChild(view);
    document.body.classList.add("diagram-open-body");

    var k = 1, x = 0, y = 0;
    function apply() {
      canvas.style.transform = "translate(" + x + "px," + y + "px) scale(" + k + ")";
      label.textContent = Math.round(k * 100) + "%";
    }
    // Zoom to scale nk, keeping the stage point (px, py) still.
    function zoomTo(nk, px, py) {
      nk = Math.min(20, Math.max(0.05, nk));
      x = px - (px - x) * nk / k;
      y = py - (py - y) * nk / k;
      k = nk;
      apply();
    }
    function center() {
      var r = stage.getBoundingClientRect();
      return [r.width / 2, r.height / 2];
    }
    function fit() {
      var r = stage.getBoundingClientRect();
      k = Math.min(r.width / s.w, r.height / s.h) * 0.95;
      x = (r.width - s.w * k) / 2;
      y = (r.height - s.h * k) / 2;
      apply();
    }
    function actual() {
      var r = stage.getBoundingClientRect();
      k = 1;
      x = Math.max(16, (r.width - s.w) / 2);
      y = Math.max(16, (r.height - s.h) / 2);
      apply();
    }
    function newTab() {
      var src = new XMLSerializer().serializeToString(copy);
      if (src.indexOf("xmlns=") < 0) src = src.replace("<svg", '<svg xmlns="http://www.w3.org/2000/svg"');
      var url = URL.createObjectURL(new Blob([src], { type: "image/svg+xml" }));
      window.open(url, "_blank");
      setTimeout(function () { URL.revokeObjectURL(url); }, 60000);
    }
    function close() {
      document.removeEventListener("keydown", onKey);
      view.remove();
      document.body.classList.remove("diagram-open-body");
      if (origin) origin.querySelector(".diagram-open").focus();
    }
    function onKey(e) {
      if (e.key === "Escape") close();
      else if (e.key === "+" || e.key === "=") { var c = center(); zoomTo(k * 1.25, c[0], c[1]); }
      else if (e.key === "-") { var c2 = center(); zoomTo(k / 1.25, c2[0], c2[1]); }
      else if (e.key === "0") fit();
    }

    view.querySelector(".diagram-bar").addEventListener("click", function (e) {
      var a = e.target.closest("button") && e.target.closest("button").dataset.a;
      var c = center();
      if (a === "in") zoomTo(k * 1.25, c[0], c[1]);
      else if (a === "out") zoomTo(k / 1.25, c[0], c[1]);
      else if (a === "fit") fit();
      else if (a === "one") actual();
      else if (a === "tab") newTab();
      else if (a === "close") close();
    });
    stage.addEventListener("wheel", function (e) {
      e.preventDefault();
      var r = stage.getBoundingClientRect();
      zoomTo(k * Math.exp(-e.deltaY * 0.0015), e.clientX - r.left, e.clientY - r.top);
    }, { passive: false });
    stage.addEventListener("dblclick", fit);

    // Drag with one pointer to pan; pinch with two to zoom.
    var pts = new Map(), last = null;
    stage.addEventListener("pointerdown", function (e) {
      stage.setPointerCapture(e.pointerId);
      pts.set(e.pointerId, [e.clientX, e.clientY]);
      last = null;
    });
    stage.addEventListener("pointermove", function (e) {
      if (!pts.has(e.pointerId)) return;
      var prev = pts.get(e.pointerId);
      pts.set(e.pointerId, [e.clientX, e.clientY]);
      if (pts.size === 1) {
        x += e.clientX - prev[0];
        y += e.clientY - prev[1];
        apply();
      } else if (pts.size === 2) {
        var p = Array.from(pts.values());
        var d = Math.hypot(p[0][0] - p[1][0], p[0][1] - p[1][1]);
        var r = stage.getBoundingClientRect();
        if (last) zoomTo(k * d / last, (p[0][0] + p[1][0]) / 2 - r.left, (p[0][1] + p[1][1]) / 2 - r.top);
        last = d;
      }
    });
    function up(e) { pts.delete(e.pointerId); last = null; }
    stage.addEventListener("pointerup", up);
    stage.addEventListener("pointercancel", up);

    document.addEventListener("keydown", onKey);
    view.querySelector('[data-a="close"]').focus();
    fit();
  }
})();
