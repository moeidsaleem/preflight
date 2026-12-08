/* Saved theme and language, applied before first paint. External file so the CSP stays script-src 'self'. */
(function () {
  try {
    var t = localStorage.getItem('pf-theme');
    if (t === 'dark' || t === 'light') document.documentElement.dataset.theme = t;
    var l = localStorage.getItem('pf-lang');
    if (l === 'ar') { document.documentElement.lang = 'ar'; document.documentElement.dir = 'rtl'; }
  } catch (e) {}
})();
