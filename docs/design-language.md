# Auremin design language

Researched 2026-12-08 from https://auremin.com (Webflow site, CSS `auremin.webflow.shared.1483fcc59.css`), plus /about-us and /careers.
Purpose: make our take-home internal tool feel like it belongs in Auremin's world without reusing their logo, wordmark or imagery.

Legend: **[CSS]** = read directly from their stylesheet/HTML. **[SS]** = inferred from screenshots.

## Who they are

- Integrated commodities, processing and industrial development platform. HQ: JLT, Dubai. Activity across Africa and the Middle East, focus on DRC and the Central/East African corridor (Lubumbashi, Kinshasa, Johannesburg, Tanzania, Kenya; also Singapore, NL, UK).
- Four lines: Commodity Trading, Mineral Processing (toll treatment, tailings reprocessing, hydrometallurgy), Industrial Infrastructure (energy, storage, logistics), Project Development.
- Commodities: copper, cobalt, tin, gold, diesel, HFO, LNG, bitumen, cement, sulphuric acid, power.
- Counterparties: governments, state-owned enterprises, mining companies, industrial operators, financial institutions. B2B and institutional, no consumer product.
- Values on site: Integrity ("Trust built through action"), Performance ("Excellence measured by results"), Reliability ("Consistency you can depend on"). Strong ethics/compliance messaging (UK Bribery Act, FCPA, "Compliance is owned at the top").
- Open roles include Product Designer (UI/UX) and AI Engineer, both Dubai. So they are building in-house software now.

## Tokens

### Colour [CSS: `:root` custom properties]

| Token (theirs) | Hex | Role observed |
|---|---|---|
| `--beige` | `#f4f0ea` | Default page background (computed `body` bg on home is this beige) |
| `--white` | `#ffffff` | Cards, form sections, alternate sections |
| `--gray` | `#2c2d32` | Primary text, dark chips, number badges, "Scroll down" pill |
| `--brown` | `#4a4643` | Display headings (H1 `.heading-1`), dark sections, gradients |
| `--brown-warm` | `#524b44` | Small numerals, tab indicator borders |
| `--brown-light` | `#b1a9a0` | Muted dividers on dark, footer wordmark tint |
| `--blue` | `#2d5167` | The one accent. Buttons use it at 70% alpha (`#2d5167b3`) |
| `--blue-light` | `#b2c6d5` | Hero gradient midpoint |
| (hard-coded) | `#d3cfcb` | Hairline divider colour, used ~30 times: the workhorse border |
| (hard-coded) | `#929292`, `#989898` | Muted labels, intro text |
| (hard-coded) | `#3a3a3a`, `#262626` | Nav/menu text, small info text |
| (hard-coded) | `#f0efe9` | Policy page background |
| (hard-coded) | `#000000` | Careers hero background |

Character: warm greige paper + warm charcoal/brown ink + a single desaturated steel/petrol blue. No bright colours, no gradients on UI chrome (gradients only on full-bleed hero/map sections: `--blue → --blue-light → --blue`, `--beige → --brown`). Light theme by default; dark brown/black used for a few full-bleed sections, not as a mode.

### Typography [CSS]

- **Switzer** (Indian Type Foundry / Fontshare, self-hosted .otf, weights 100–900 loaded). Used for everything: headings, body, nav, buttons, forms.
- **DM Mono** (self-hosted .ttf, 300/400/500). Used sparingly for data, e.g. `.salary` at 12px.
- No Google Fonts or Typekit link; both are self-hosted on Webflow's CDN.

| Role | Size / line-height / weight | Tracking |
|---|---|---|
| Display (`.big-title`) | 100px / 1.0 / 400 (80, 60, 50 on smaller breakpoints) | — |
| H1 (`.heading-1`) | 64px / 120% / 500, colour `--brown` (45px mobile) | -0.64px |
| H2 (`.heading-2`) | 72px / 72px / 500, colour `--gray` (60, 45px down) | **-2px** |
| Sub-head | 40px / 1.0 / 500 (30px mobile) | — |
| H4 / tab title | 32px / ~1.0 / 400 (22–26px mobile) | — |
| Lead / intro | 20px / 1.2 / 300, grey `#989898` | — |
| Body | 16px / ~1.2–1.4 / 400; long-form policy text 16px / 1.7 / 300 | — |
| Small / nav / labels | 14px and 12px / 1.2 | — |
| Eyebrow `.tag` | ~14px, UPPERCASE, preceded by an 11.5px filled dot bullet | — |
| Numerals in badges | 12px inside a 3px-radius square chip | — |

Feel: large, tight, medium-weight grotesk headlines with negative tracking; very small, quiet supporting text. Big contrast between display and body sizes. Few weights in use (300/400/500).

### Shape, borders, depth [CSS]

- Radius: **3px** is the standard (buttons, forms, chips, team cards). 6px for job cards, 8px for policy cards. Nothing pill-shaped except the 50% circle bullets.
- Borders: 1px hairlines in `#d3cfcb` everywhere: section bottoms, form inputs (bottom border only), list rows, ESG cards, the vertical 50/50 split rule. Layout is drawn with lines, not boxes.
- Shadows: essentially none on components. The only notable one is an inset blue vignette on the hero section.
- Header: absolute, `rgba(0,0,0,0.1)` tint with 1px white bottom border over the hero; transparent with `#d3cfcb` bottom border on light pages.

### Spacing and layout [CSS + SS]

- Full-bleed sections, ~20px outer gutter at 1440px (content touches near the edges; not a narrow centred container). [SS]
- Strong **two-column 50/50 split** with a hairline vertical divider (What We Do, Contact, Footer). Left: label/visual; right: content rows. [SS]
- Rows separated by hairlines, generous vertical padding (~135px row height in the accordion). Card padding 28px, chips 12px 18px. [CSS]
- Many sections are `min-height: 100vh`; sticky full-screen sections. [CSS]
- Breakpoints: Webflow defaults 991 / 767 / 479px. [CSS]
- Density: low on marketing pages. Our app will need more density; keep the hairline-row structure and tighten the padding.

### Components seen [SS, sizes from CSS]

- **Button**: steel-blue 70% fill, white Switzer text 14px, 3px radius, 12px 18px padding, trailing thin arrow icon ("Send message →", "View All News →"). Secondary: charcoal `#2c2d32` chip ("Scroll down ⌄").
- **Numbered accordion**: square numeral chip (filled charcoal when active, outlined grey when inactive), 32px title, inactive items faded to light grey, thin "+" at the far right.
- **Inputs**: no box. Placeholder label, single bottom hairline, 16px text.
- **Info table**: "A: / E: / S:" key column + value column, hairline between rows.
- **Eyebrow labels**: "● TRADING APPROACH" (dot + caps) or "+ Information" (thin plus + sentence case).
- **Footer**: huge light-greige wordmark on the left, three small link columns (Menu / Products / Company) on the right.

### Imagery and iconography [SS]

- Hero: Three.js (WebGPU) particle field of small white squares over a blue-to-pale gradient with a glowing light source, plus small square "+" markers. Abstract, technical, not stock.
- Commodities rendered as isolated 3D/photographic specimens (ore lumps, oil drop, valve) on plain beige. Elegant, museum-like.
- Line-drawn world map with Africa highlighted by photo fragments.
- News: documentary photography (handshakes, roads, buildings) with a dark bottom overlay and white title.
- Icons: thin 1px-stroke line icons (plus, arrow, chevron). Minimal and monoline.

### Motion [CSS + HTML]

- Libraries loaded: **GSAP 3** (ScrollTrigger, SplitText, CustomEase) and **Lenis** smooth scroll. [HTML]
- Page preloader: beige screen with a small charcoal "0%" counter chip. [SS]
- Split-text reveals: hero subhead fades in word by word from light grey to charcoal. [SS]
- Scroll-linked accordion/tab activation, sticky sections, faded inactive states. [SS]
- CSS transitions are short and plain: `opacity .2s` (one with `cubic-bezier(.455,.03,.515,.955)`, easeInOutQuad), `all .2–.3s`. [CSS]

### Tone of voice [copy]

- Short, declarative, confident, paired lines: "Moving Commodities, Building Markets", "We trade what markets need. We build what they are missing."
- Concrete operational nouns: originate, structure, finance, toll treatment, tailings, supply corridors, last-mile delivery.
- Formal, institutional, compliance-aware. No emoji, no exclamation marks, no startup slang.
- Careers: "direct, commercial, and consequential", "We hire selectively, and every hire matters."
- Labels in Title Case for nav and section titles; UPPERCASE only for small eyebrows.

## Our app: do and don't

### Do
1. Use a warm off-white canvas (around `#f4f0ea`) with white surfaces for panels/tables, warm charcoal text (around `#2c2d32`), and one muted steel-blue accent for primary actions and focus. Set our own token names and nudge the values a few points so the palette is ours.
2. Structure screens with 1px warm-grey hairlines (around `#d3cfcb`): table rows, split panes, section dividers. Prefer lines over shadowed cards.
3. Use a neutral Swiss grotesk (Switzer is free on Fontshare; Inter, Geist or General Sans are close alternatives) with medium-weight, slightly negatively tracked page titles. Use a mono (DM Mono or Geist Mono) for amounts, IDs, dates and other tabular figures.
4. Keep radius at 2–4px, chips and badges square-ish, monoline icons, and small numbered square badges for steps or statuses.
5. Write UI copy that is short, formal and operational ("Submit for approval", "Awaiting finance review"). No exclamation marks or emoji. Keep motion to quick opacity/transform transitions of 150–250ms.

### Don't
1. Don't reuse their wordmark, the particle-globe hero, the commodity specimen renders, the map or any of their photography.
2. Don't bring in marketing-site theatrics: preloader, Lenis smooth scroll, 100vh sticky sections, word-by-word text reveals. An internal finance/ops tool must feel fast and stay out of the way.
3. Don't use saturated SaaS colours (bright blue, purple gradients), large radii, pill buttons or heavy drop shadows. All of these clash with their restrained, material-heavy palette.
4. Don't copy their 72–100px display sizes. In an app, page titles around 28–36px with the same tight tracking carry the feel without wasting space.
5. Don't rely on light-grey-on-beige for important text. Their faded `#989898` and inactive states are fine for decoration but too low-contrast for data. Keep body text AA-compliant.

## Screenshots saved

Folder: `the project design folder`

- `home-1440-hero.png`: 1440×900 viewport, hero
- `home-1440-full.jpg`: 1440 full page (8532px tall)
- `home-1440-what-we-do.png`: numbered accordion, hairline split layout, specimen imagery
- `home-1440-contact-footer.png`: info table, underline-only form, button, footer
- `home-390-hero.png`: 390×844 mobile hero
- `home-390-full.jpg`: 390 full page

The cookie banner was removed from the DOM before the captures. No forms were touched.
