/* Applies the saved theme and language before first paint, and reveals the static sign-in first paint. External file so the CSP can stay script-src 'self'. */
(function () {
  try {
    var t = localStorage.getItem('pf-theme');
    if (t === 'dark' || t === 'light') document.documentElement.dataset.theme = t;
    var l = localStorage.getItem('pf-lang');
    if (l === 'ar') { document.documentElement.lang = 'ar'; document.documentElement.dir = 'rtl'; }
    if (location.pathname === '/sign-in' && l !== 'ar') document.addEventListener('DOMContentLoaded', function () { var b = document.getElementById('boot'); if (b) b.hidden = false; });
  } catch (e) {}
})();
