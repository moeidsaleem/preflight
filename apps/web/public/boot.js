/* Static first paint, run at the end of body so it does not wait for the app bundle. External file so the CSP stays script-src self. */
(function () {
  try {
    var t = localStorage.getItem('pf-theme');
    if (t === 'dark' || t === 'light') document.documentElement.dataset.theme = t;
    var l = localStorage.getItem('pf-lang');
    if (l === 'ar') { document.documentElement.lang = 'ar'; document.documentElement.dir = 'rtl'; }
    var p = location.pathname;
    if (p === '/sign-in' && l !== 'ar') var sb0 = document.getElementById('boot'); if (sb0) sb0.hidden = false;
    if (l !== 'ar' && (p === '/' || p === '/inbox' || p === '/dashboard')) {
      (function () {
        var sb = document.getElementById('boot-sub');
        var b = document.getElementById('boot-app'); var h = document.getElementById('boot-h1'); var e = document.getElementById('boot-eyebrow');
        if (!b || !h || !e) return;
        if (p === '/') {
          var s = '';
          try { s = (JSON.parse(localStorage.getItem('pf-brief') || 'null') || {}).sentence || ''; } catch (x) {}
          if (!s) {
            var hr = Number(new Intl.DateTimeFormat('en-GB', { hour: 'numeric', hour12: false, timeZone: 'Asia/Dubai' }).format(new Date()));
            var nm = localStorage.getItem('pf-name');
            s = (hr < 12 ? 'Good morning' : hr < 18 ? 'Good afternoon' : 'Good evening') + (nm ? ', ' + nm : '') + '.'+' Your approvals, your open requests, what is overdue and what was approved this week are on their way to this screen.';
          }
          e.textContent = 'Morning brief'; h.textContent = s;
          h.className = 'mt-4 max-w-3xl text-[26px] leading-[1.15] tracking-[-0.03em] md:text-[34px]';
        } else {
          e.textContent = p === '/inbox' ? 'Waiting' : 'Spend overview'; h.textContent = p === '/inbox' ? 'Approvals' : 'Dashboard';
          h.className = 'mt-2 md:text-[30px]';
          if (sb) { sb.hidden = false; sb.textContent = p === '/inbox' ? 'Slide a card to approve it, hold the slider above the limit, or reject with a reason. On a computer, A approves, R rejects, J and K move.' : 'What we are spending, where, and what is waiting. Every figure links to the requests behind it, and every chart has a table.'; }
        }
        b.hidden = false;
        window.setTimeout(function () { var x = document.getElementById('boot-app'); if (x) x.remove(); }, 6000);
      })();
    }
  } catch (e) {}
})();
