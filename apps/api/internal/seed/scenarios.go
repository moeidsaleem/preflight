package seed

import (
	"github.com/moeidsaleem/preflight/apps/api/internal/app"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/money"
)

func (h *History) proj(code string) Mod {
	return func(in *app.RequestInput) { id := h.Proj[code]; in.ProjectID = &id }
}
func vendor(v string) Mod { return func(in *app.RequestInput) { in.Vendor = v } }
func sensitive() Mod      { return func(in *app.RequestInput) { in.Sensitive = true } }
func desc(s string) Mod   { return func(in *app.RequestInput) { in.Description = s } }
func months(n int, perMonth bool) Mod {
	return func(in *app.RequestInput) { in.TermMonths, in.AmountIsPerMonth = n, perMonth }
}
func recurring(renewal string) Mod {
	return func(in *app.RequestInput) { in.Recurring = true; in.RenewalDate = &renewal }
}
func afterTheFact(why string) Mod {
	return func(in *app.RequestInput) { in.AfterTheFact = true; in.AfterTheFactReason = &why }
}
func noQuote(why string) Mod { return func(in *app.RequestInput) { in.NoQuoteReason = &why } }

// Plan lays out the whole history. Day offsets are days before now; every case is one request.
func (h *History) Plan() {
	usd := func(v float64) money.Money { return h.local(v, "USD") }
	renewal := h.Now.AddDate(0, 0, 22).Format("2006-01-02")
	renewalFar := h.Now.AddDate(0, 5, 0).Format("2006-01-02")

	// ---- finished: paid and closed ----
	h.Case("dev.kapoor", 41).Draft("IT_SW", usd(2400), "Error tracking subscription for Atlas", h.proj("ATLAS"), vendor("Sentry"), months(12, false)).Quote("Sentry", usd(2400)).After(1).Submit().
		After(3).Approve("daniel.reyes").After(1).Approve("nadia.frost").After(40).Invoice("tom.becker", "SEN-88123").After(30).Pay("sofia.marin", "SEN-88123", nil).After(24).Close("tom.becker")
	h.Case("mei.tanaka", 39).Draft("IT_HW", usd(4180), "Replacement core switch for the Dubai office", vendor("Cisco Gulf"), desc("Catalyst 9300 48-port, three-year support")).Quote("Cisco Gulf", usd(4180)).After(1).Submit().
		After(2).Approve("daniel.reyes").After(1).Approve("nadia.frost").After(60).Invoice("sofia.marin", "CG-2026-4471").After(20).Pay("tom.becker", "CG-2026-4471", nil).After(24).Close("tom.becker")
	g := h.local(6200, "TZS")
	paid := h.local(6141.20, "TZS")
	h.Case("grace.kimaro", 36).Draft("LOGI", g, "Container demurrage and port handling, Dar es Salaam", vendor("Bollore Logistics")).Quote("Bollore", g).After(1).Submit().
		After(4).Approve("priya.nair").After(2).Approve("nadia.frost").After(70).Invoice("tom.becker", "BL-DAR-90817").After(48).Pay("sofia.marin", "BL-DAR-90817", &paid)
	h.Case("thandi.nkosi", 33).Draft("TRAIN", h.local(1850, "ZAR"), "Mine safety refresher course, Johannesburg", vendor("SafeMine Academy")).Quote("SafeMine", h.local(1850, "ZAR")).After(2).Submit().
		After(5).Approve("priya.nair").After(40).Invoice("tom.becker", "SMA-5532").After(30).Pay("layla.hussain", "SMA-5532", nil)
	h.Case("hassan.idris", 30).Draft("TRAVEL", h.local(2100, "AED"), "Flights and hotel, trading mission to Nairobi", h.proj("NBO-MISSION"), vendor("Emirates Corporate")).Quote("Emirates", h.local(2100, "AED")).After(1).Submit().
		After(3).Approve("joseph.mwangi").After(2).Approve("nadia.frost").After(100).Invoice("tom.becker", "EK-CORP-7712").After(24).Pay("sofia.marin", "EK-CORP-7712", nil).After(48).Close("tom.becker")

	// ---- paid, invoiced, approved and waiting for the invoice ----
	h.Case("dev.kapoor", 27).Draft("IT_SW", usd(1000), "Atlas finance system: three-year licence", h.proj("ATLAS"), vendor("Northfield Systems"), months(36, true), desc("USD 1,000 a month, billed annually; three-year term")).
		Quote("Northfield", usd(36000)).After(1).Submit().After(4).Approve("daniel.reyes").After(6).Approve("nadia.frost").After(120).Invoice("tom.becker", "NFS-2026-1190").After(36).Pay("sofia.marin", "NFS-2026-1190", nil)
	h.Case("sam.okafor", 22).Draft("IT_HW", usd(3800), "Twelve ruggedised laptops for site engineers", vendor("Dell Middle East")).Quote("Dell", usd(3800)).After(1).Submit().
		After(2).Approve("daniel.reyes").After(1).Approve("nadia.frost").After(50).Invoice("tom.becker", "DELL-ME-33019")
	h.Case("amara.okafor", 20).Draft("TRAVEL", usd(2600), "Site visit to Kolwezi, plant commissioning review", h.proj("KWZ-VISIT-Q1"), vendor("Kenya Airways")).Quote("Kenya Airways", usd(2600)).After(1).Submit().
		After(5).Approve("priya.nair").After(2).Approve("nadia.frost").After(30).Invoice("sofia.marin", "KQ-882014")
	h.Case("chantal.mukendi", 16).Draft("SITE_EQ", h.local(4300, "CDF"), "Flotation cell spares for the Kolwezi plant", vendor("Metso Outotec")).Quote("Metso", h.local(4300, "CDF")).After(2).Submit().
		After(6).Approve("amara.okafor").After(10)
	h.Case("lucas.mbeki", 15).Draft("SITE_EQ", h.local(9800, "CDF"), "Thickener rake drive replacement, Lubumbashi", vendor("FLSmidth")).Quote("FLSmidth", h.local(9800, "CDF")).After(1).Submit().
		After(3).Approve("emmanuel.kabila").After(20).Approve("nadia.frost")
	h.Case("daniel.reyes", 14).Draft("IT_SW", usd(750), "Kolwezi plant connectivity: satellite backhaul, 24 months", h.proj("KOLWEZI-NET"), vendor("Starlink Business"), months(24, true), desc("USD 750 a month")).
		Quote("Starlink Business", usd(18000)).After(1).Submit().After(8).Approve("nadia.frost")
	h.Case("noor.siddiqui", 12).Draft("PRO", usd(1900), "Immigration filings for two transferred engineers", vendor("Gulf Visa Services")).Quote("Gulf Visa", usd(1900)).After(1).Submit().After(5).Approve("fatima.alzaabi")
	h.Case("wanjiru.kamau", 10).Draft("MKT", h.local(3100, "KES"), "Stand at the Nairobi commodities forum", vendor("Expo Africa")).Quote("Expo Africa", h.local(3100, "KES")).After(1).Submit().After(4).Approve("joseph.mwangi")

	// ---- approved and waiting for their invoices: these match the sample invoices in internal/ai/testdata ----
	h.Case("lucas.mbeki", 6).Draft("PRO", h.units(22680, "AED"), "Assay verification of Q4 concentrate shipments", vendor("Meridian Assay FZE"), desc("PO-LUB-0147. Independent assay of the December concentrate lots before shipment.")).
		Quote("Meridian Assay", h.units(22680, "AED")).After(1).Submit().After(3).Approve("emmanuel.kabila").After(2).Approve("nadia.frost")
	h.Case("grace.kimaro", 5).Draft("LOGI", h.units(9450000, "TZS"), "Port handling and storage, Dar es Salaam", vendor("Dar Port Logistics Co. Ltd"), desc("Container handling and storage for the December copper cathode shipment")).
		Quote("Dar Port Logistics", h.units(9450000, "TZS")).After(1).Submit().After(4).Approve("priya.nair")
	h.Case("thandi.nkosi", 4).Draft("SITE_EQ", usd(4860), "Safety equipment restock, Johannesburg workshop", vendor("Highveld Safety Supplies (Pty) Ltd")).Quote("Highveld Safety", usd(4860)).After(1).Submit().After(3).Approve("priya.nair")

	// ---- Priya reports to the COO: one approval covers both steps ----
	h.Case("priya.nair", 9).Draft("PRO", usd(12000), "Independent review of the Lubumbashi tailings design", h.proj("LUB-TAILINGS"), vendor("Fieldstone Geotechnical")).Quote("Fieldstone", usd(12000)).After(1).Submit().
		After(2).Approve("nadia.frost").After(40).Invoice("tom.becker", "FG-0412")

	// ---- the trip with four travellers ----
	for i, t := range []struct {
		who   string
		usd   float64
		title string
	}{
		{"joseph.mwangi", 3400, "Mining Indaba: flights, hotel and registration, Joseph Mwangi"},
		{"hassan.idris", 2900, "Mining Indaba: flights, hotel and registration, Hassan Idris"},
		{"zainab.ali", 2750, "Mining Indaba: flights, hotel and registration, Zainab Ali"},
		{"wanjiru.kamau", 2300, "Mining Indaba: flights, hotel and registration, Wanjiru Kamau"},
	} {
		c := h.Case(t.who, 8-float64(i)*0.3).Draft("TRAVEL", h.local(t.usd, "USD"), t.title, h.proj("INDABA-27"), vendor("Cape Town Travel Co")).Quote("Cape Town Travel", h.local(t.usd, "USD")).After(1).Submit()
		switch t.who {
		case "joseph.mwangi":
			c.After(3).Approve("nadia.frost")
		case "hassan.idris", "zainab.ali", "wanjiru.kamau":
			c.After(3).Approve("joseph.mwangi").After(2).Approve("nadia.frost")
		}
	}

	// ---- a large trip, well over the travel threshold (2,000 USD), the COO is asked ----
	h.Case("amara.okafor", 1.5).Draft("TRAVEL", usd(11800), "Board delegation visit to Kolwezi: charter and lodging for eight", h.proj("KWZ-VISIT-Q1"), vendor("Fly540 Charter")).Quote("Fly540", usd(11800)).After(1).Submit().
		After(2).Approve("priya.nair")

	// ---- split purchase: two 3,000 laptops in a week ----
	h.Case("hassan.idris", 18).Draft("IT_HW", usd(3000), "Trader workstation, Dubai desk 4", vendor("Lenovo Gulf")).Quote("Lenovo", usd(3000)).After(1).Submit().After(2).Approve("joseph.mwangi").After(1).Approve("nadia.frost")
	h.Case("hassan.idris", 13).Draft("IT_HW", usd(2900), "Trader workstation, Dubai desk 5", vendor("Lenovo Gulf")).Quote("Lenovo", usd(2900)).After(1).Submit().After(8).Approve("joseph.mwangi").After(3).Approve("nadia.frost")

	// ---- after the fact: the generator failed and was repaired the same night ----
	h.Case("baraka.mushi", 6).Draft("FAC", h.local(1450, "TZS"), "Emergency generator repair, Dar es Salaam depot", vendor("PowerTech Tanzania"), noQuote("Emergency call-out, no time for a quote"),
		afterTheFact("The generator failed on a night shift and trucks could not be dispatched. The repair was ordered by phone.")).After(1).Submit().After(5).Approve("grace.kimaro")

	// ---- restricted before the sensitive flag was parked: they stay restricted ----
	h.Case("noor.siddiqui", 1.0).Draft("PRO", usd(8500), "Separation agreement legal advice, senior engineer", sensitive(), vendor("Almasi Employment Law"), noQuote("Fee estimate given by phone")).After(1).Submit().After(3).Approve("fatima.alzaabi").After(4)
	h.Case("fatima.alzaabi", 4).Draft("PRO", usd(2200), "Executive search retainer: sensitive role", sensitive(), vendor("Harbour Partners")).Quote("Harbour", usd(2200)).After(1).Submit().After(2).Approve("nadia.frost")

	// ---- recurring subscriptions ----
	h.Case("sofia.marin", 24).Draft("IT_SW", usd(2640), "Expense reconciliation tool, annual", h.proj("ATLAS"), vendor("ReconcilePro"), recurring(renewal), months(12, false)).Quote("ReconcilePro", usd(2640)).After(1).Submit().After(3).Approve("tom.becker").After(2).Approve("nadia.frost").After(60).Invoice("layla.hussain", "RP-2026-552")
	h.Case("mei.tanaka", 14).Draft("IT_SW", usd(180), "Remote support licence, monthly", h.proj("ATLAS"), vendor("AnyDesk"), recurring(renewalFar), months(12, true)).Quote("AnyDesk", usd(2160)).After(1).Submit().After(2).Approve("daniel.reyes").After(1).Approve("nadia.frost")

	// ---- after approval: a decrease is recorded, a higher figure is a new linked request ----
	h.Case("dev.kapoor", 11).Draft("IT_SW", usd(4000), "Monitoring stack for Atlas, annual", h.proj("ATLAS"), vendor("Grafana Labs")).Quote("Grafana Labs", usd(4000)).After(1).Submit().After(2).Approve("daniel.reyes").After(1).Approve("nadia.frost").
		After(24).FollowUp(usd(4200), "Vendor added the extended retention add-on: the higher figure is a new request").After(6)
	h.Case("sam.okafor", 6).Draft("IT_HW", usd(2000), "Network cabling for the Kolwezi office", vendor("Datacom Africa")).Quote("Datacom", usd(2000)).After(1).Submit().After(2).Approve("daniel.reyes").After(1).Approve("nadia.frost").
		After(20).Revise(usd(1850), "One cable run less than quoted").After(5)
	h.Case("lucas.mbeki", 2.0).Draft("PRO", usd(4000), "Assay laboratory audit", vendor("Intertek"), noQuote("Fixed tariff, no quote issued")).After(1).Submit().After(2).Approve("emmanuel.kabila").
		After(30).FollowUp(usd(6400), "Scope widened to include the second laboratory").After(4)
	h.Case("chantal.mukendi", 8).Draft("TRAIN", usd(2500), "Hydrometallurgy short course", vendor("Wits Plus")).Quote("Wits Plus", usd(2500)).After(1).Submit().After(2).Approve("amara.okafor").
		After(30).Revise(usd(2200), "Course moved online, lower fee").After(3)

	// ---- changes requested and rejected ----
	h.Case("leila.haddad", 3).Draft("IT_HW", h.local(5400, "CDF"), "Server for the Lubumbashi lab", vendor("HP Enterprise"), noQuote("Quote to follow from the supplier")).After(1).Submit().
		After(2).SendBack("emmanuel.kabila", "Please attach the supplier quote before this goes to IT")
	h.Case("grace.kimaro", 3.5).Draft("MKT", h.local(900, "TZS"), "Branded hi-vis vests for the dispatch team", vendor("Safety First DAR")).Quote("Safety First", h.local(900, "TZS")).After(1).Submit().
		After(2).SendBack("priya.nair", "Which cost centre should this sit under?")
	h.Case("zainab.ali", 19).Draft("MKT", usd(3500), "Sponsored dinner at the commodities summit", vendor("Summit Events")).Quote("Summit Events", usd(3500)).After(1).Submit().
		After(2).Reject("joseph.mwangi", "Not this quarter: the events budget is already committed.")
	h.Case("patrick.ilunga", 17).Draft("TRAIN", usd(1400), "Leadership coaching for two coordinators", vendor("Apex Coaching")).Quote("Apex", usd(1400)).After(1).Submit().
		After(2).Reject("fatima.alzaabi", "Use the in-house programme first; revisit after the January cohort.")
	h.Case("sam.okafor", 12).Draft("IT_SW", usd(950), "Premium licence for the ticketing system", h.proj("ATLAS"), vendor("Zendesk")).Quote("Zendesk", usd(950)).After(1).Submit().
		After(1).Approve("daniel.reyes").After(1).Approve("nadia.frost").After(1)
	h.Case("hassan.idris", 21).Draft("TRAVEL", usd(15500), "Investor roadshow, three cities", h.proj("NBO-MISSION"), vendor("Executive Travel Gulf")).Quote("Executive Travel", usd(15500)).After(1).Submit().
		After(4).Approve("joseph.mwangi").After(6).Reject("nadia.frost", "Too large for one trip. Split into two trips and bring the investor list.")

	// ---- withdrawn, cancelled, drafts ----
	h.Case("chantal.mukendi", 9.5).Draft("OTHER", h.local(600, "CDF"), "Office plants and furniture, Kolwezi", vendor("Kolwezi Furnishers")).After(1).Submit().After(10).Withdraw("Handled from petty cash instead")
	h.Case("baraka.mushi", 8.5).Draft("FAC", h.local(2000, "TZS"), "Container office repaint", vendor("Colour Works")).After(1).Withdraw("Not needed after all")
	h.Case("lucas.mbeki", 18).Draft("SITE_EQ", h.local(3000, "CDF"), "Spare pump set", vendor("Grundfos Africa")).Quote("Grundfos", h.local(3000, "CDF")).After(1).Submit().After(2).Approve("emmanuel.kabila").After(3).Cancel("lucas.mbeki", "Supplier discontinued the model; ordering a replacement under a new request")
	h.Case("layla.hussain", 23).Draft("TRAIN", usd(1200), "IFRS update seminar", vendor("ACCA Gulf")).Quote("ACCA Gulf", usd(1200)).After(1).Submit().After(2).Approve("tom.becker").After(4).Cancel("layla.hussain", "Seminar postponed to March")
	h.Case("sofia.marin", 0.4).Draft("TRAIN", usd(800), "Excel modelling workshop", vendor("FinPro Training"))
	h.Case("zainab.ali", 0.3).Draft("TRAVEL", h.local(1900, "AED"), "Dubai to Nairobi trading mission, flights", h.proj("NBO-MISSION"), vendor("Emirates Corporate"))
	h.Case("lucas.mbeki", 0.2).Draft("SITE_EQ", h.local(2400, "CDF"), "Safety signage and PPE restock", vendor("SafeSite Africa"))

	// ---- waiting for someone right now (all inside the last day, so none are overdue) ----
	h.Case("leila.haddad", 0.9).Draft("IT_HW", h.local(7000, "CDF"), "Ruggedised laptops for the Lubumbashi lab", vendor("Dell Middle East"), desc("Four units for sample tracking at the lab")).Quote("Dell Middle East", h.local(7000, "CDF")).After(0.1).Submit()
	h.Case("dev.kapoor", 0.8).Draft("IT_SW", usd(9600), "Observability platform for Atlas, annual", h.proj("ATLAS"), vendor("Datadog"), months(12, false)).Quote("Datadog", usd(9600)).After(0.1).Submit().After(0.2).Approve("daniel.reyes")
	h.Case("thandi.nkosi", 0.7).Draft("SITE_EQ", h.local(5600, "ZAR"), "Gas detectors for the Johannesburg workshop", vendor("Draeger SA")).Quote("Draeger", h.local(5600, "ZAR")).After(0.1).Submit().After(0.2).Approve("priya.nair")
	h.Case("hassan.idris", 0.6).Draft("TRAVEL", usd(14200), "Commodity conference, Singapore: team of three", h.proj("NBO-MISSION"), vendor("Executive Travel Gulf")).Quote("Executive Travel", usd(14200)).After(0.1).Submit().After(0.2).Approve("joseph.mwangi")
	h.Case("emmanuel.kabila", 0.5).Draft("PRO", usd(7800), "Environmental permit renewal support", vendor("Greenline Consulting")).Quote("Greenline", usd(7800)).After(0.1).Submit()
	h.Case("lucas.mbeki", 0.45).Draft("TRAIN", h.local(1100, "CDF"), "First aid certification for six operators", vendor("Red Cross DRC")).Quote("Red Cross", h.local(1100, "CDF")).After(0.1).Submit().After(0.05).Open("emmanuel.kabila")
	h.Case("noor.siddiqui", 0.35).Draft("TRAIN", usd(1650), "HR analytics course", vendor("People Analytics Institute")).Quote("PAI", usd(1650)).After(0.1).Submit()
	h.Case("tom.becker", 0.3).Draft("PRO", usd(6400), "External audit preparation support", vendor("Crowe Gulf")).Quote("Crowe", usd(6400)).After(0.1).Submit()
	h.Case("mia.fontaine", 0.25).Draft("PRO", usd(3300), "Sanctions screening tool, annual", vendor("Dow Jones Risk")).Quote("Dow Jones", usd(3300)).After(0.1).Submit()
	h.Case("sam.okafor", 0.2).Draft("IT_HW", usd(1200), "Replacement headsets for the service desk", vendor("Jabra")).Quote("Jabra", usd(1200)).After(0.05).Submit()

	// ---- Nadia is away: Omar covers, and a decision is recorded on her behalf ----
	h.delegate("nadia.frost", "omar.haddad", 2, 3)
	h.Case("amara.okafor", 1.2).Draft("SITE_EQ", usd(21000), "Crusher liners and wear parts, Kolwezi", vendor("Metso Outotec")).Quote("Metso Outotec", usd(21000)).After(0.1).Submit().After(1).Approve("priya.nair").After(1).Approve("omar.haddad")
	h.Case("joseph.mwangi", 0.55).Draft("PRO", usd(9000), "Kenya mining licence advisory", vendor("Anjarwalla Advocates")).Quote("Anjarwalla", usd(9000)).After(0.1).Submit()
}
