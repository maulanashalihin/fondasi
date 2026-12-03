// HTMX without a <form> (delete button) still sends the CSRF token via header.
document.addEventListener("htmx:configRequest", function (e) {
  var t = document.querySelector('meta[name="csrf-token"]');
  if (t && t.content) e.detail.headers["X-CSRF-Token"] = t.content;
});

// Theme toggle (progressive enhancement: initial theme already set sync by
// theme.js, so a missing/deferred app.js never breaks first paint).
(function () {
  function bind() {
    var b = document.getElementById("theme-toggle");
    if (!b || b.dataset.bound) return;
    b.dataset.bound = "1";
    b.addEventListener("click", function () {
      if (window.__fondasiTheme) window.__fondasiTheme.toggle();
    });
  }
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", bind);
  } else {
    bind();
  }
})();
