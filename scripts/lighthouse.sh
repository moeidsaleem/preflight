#!/usr/bin/env bash
# Mobile Lighthouse against BASE_URL. Signed-out pages need no cookie; for signed-in pages set LH_COOKIE
# ("pf_session=..." copied from a browser) or run `node scripts/lighthouse-auth.mjs`.
set -euo pipefail
cd "$(dirname "$0")/.."
BASE_URL="${BASE_URL:-http://localhost:8088}"
OUT="docs/lighthouse"; mkdir -p "$OUT"
STAMP=$(date +%Y%m%d-%H%M)
PAGES=("signin:/" "docs:/docs/")
[ -n "${LH_COOKIE:-}" ] && PAGES+=("home:/" "approvals:/approvals" "dashboard:/dashboard")
for entry in "${PAGES[@]}"; do
  name="${entry%%:*}"; path="${entry#*:}"
  extra=(); [ -n "${LH_COOKIE:-}" ] && [ "$name" != signin ] && [ "$name" != docs ] && extra=(--extra-headers "{\"Cookie\":\"$LH_COOKIE\"}")
  npx --yes lighthouse@12 "$BASE_URL$path" --quiet --chrome-flags="--headless=new --no-sandbox" \
    --form-factor=mobile --screenEmulation.mobile --throttling-method=simulate \
    --only-categories=performance,accessibility,best-practices,seo \
    --output=json --output=html --output-path="$OUT/$name-$STAMP" "${extra[@]}" >/dev/null
  node -e '
const r=require("./'"$OUT/$name-$STAMP"'.report.json");const c=r.categories;
const a=r.audits;
console.log(`'"$name"' '"$path"' perf=${Math.round(c.performance.score*100)} a11y=${Math.round(c.accessibility.score*100)} best=${Math.round(c["best-practices"].score*100)} seo=${Math.round(c.seo.score*100)} LCP=${a["largest-contentful-paint"].displayValue} TBT=${a["total-blocking-time"].displayValue} CLS=${a["cumulative-layout-shift"].displayValue}`)'
done
