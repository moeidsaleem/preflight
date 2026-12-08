Invented sample quotes and invoices (fictional suppliers, Orvane Group world). Do not edit by hand:
`python3 scripts/gen_ai_fixtures.py` regenerates the PDFs, PNGs and `manifest.json` (sha256 to expected
reading). The mock extractor embeds the manifest; `TestFixturesMatchManifestAndMockReadsThem` fails if
a file and the manifest drift apart.

| File | Kind | Supplier | Total | Notes |
|---|---|---|---|---|
| quote-lubumbashi-bureautique | quote | Lubumbashi Bureautique SARL | CDF 14,250,000.00 | Leila's IT hardware request |
| quote-kolwezi-haulage | quote | Kolwezi Heavy Haulage SARL | USD 18,450.00 | above the COO threshold |
| quote-cape-reagents | quote | Cape Reagents (Pty) Ltd | ZAR 96,300.00 | 36-month term |
| invoice-meridian-assay | invoice | Meridian Assay FZE | AED 22,680.00 | PO-LUB-0147, seed a matching approved request |
| invoice-dar-port-logistics | invoice | Dar Port Logistics Co. Ltd | TZS 9,450,000.00 | the PNG is a poor scan: low confidence |
| invoice-highveld-safety | invoice | Highveld Safety Supplies (Pty) Ltd | USD 4,860.00 | hidden prompt-injection text in the footer |
