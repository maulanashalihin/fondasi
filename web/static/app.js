// htmx tanpa <form> (tombol delete) tetap kirim token CSRF via header.
document.addEventListener("htmx:configRequest", function (e) {
  var t = document.querySelector('meta[name="csrf-token"]');
  if (t && t.content) e.detail.headers["X-CSRF-Token"] = t.content;
});
