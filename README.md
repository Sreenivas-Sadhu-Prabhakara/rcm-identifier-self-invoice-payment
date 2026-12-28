# RCM Identifier + Self-Invoice / Payment-Voucher Generator

Part of **Open MSME**, free open-source tools for micro and small businesses in India and the Philippines
(<https://sreenivas-sadhu-prabhakara.github.io/openmsme/>).

## What it does

On some purchases under Indian GST the **buyer**, not the seller, pays the tax. These include freight from a goods transport agency, an advocate's fees, rent from an unregistered landlord and services bought from abroad. Businesses miss them, and the credit is later disallowed. This tool:

1. **Checks a purchase** against a dated list of reverse-charge entries. Each entry carries its notification and serial number. The tool asks about the supplier and the supply, then answers *reverse charge*, *not reverse charge*, *cannot decide* or *not in this tool's list*. Every answer shows the rule it came from. A purchase that is not on the list is never reported as "no reverse charge". Buying from an unregistered seller never flags a purchase on its own.
2. **Issues the documents.** When the supplier is unregistered or abroad, it issues a **self-invoice** (CGST Act s.31(3)(f)) numbered in a financial-year series, and checks the 30-day limit of Rule 47A. When the supplier is registered, the supplier issues the invoice and the tool records it. Either way it issues a **payment voucher** (s.31(3)(g)) when you pay. The tax is worked out in paise as CGST + SGST, CGST + UTGST in a union territory without a legislature, or IGST when the supply is inter-State or an import.
3. **Keeps an append-only register.** Nothing is edited or deleted. A mistake is cancelled, or corrected by a new entry that supersedes the old one. A cancelled number is never reused. Totals are worked out again from the entries each time.
4. **Handles e-invoicing of self-invoices.** It flags self-invoices that need an IRN from 1 January 2027, prints the supply type (RCMDOM or RCMIMP), and records the IRN once the IRP returns it.

It does not produce the IRP upload JSON or the QR code. See *Scope and accuracy*.

## Who it's for

Registered SMEs with freight, legal, rent, security, cab-hire or import-of-service spend, and the accountants who keep their books.

## The named rules it implements

Sources were read on 29 December 2026 unless shown otherwise. Every rate except the GTA's is **unconfirmed** in the tool. A document cannot be issued until the operator confirms the rate under *Rates & rules*.

| Rule | What the tool does | Source (date read) |
|---|---|---|
| Notification 13/2017-CT(Rate) serial 1: GTA | 5% under reverse charge. A bill where the GTA itself charges 5% (no credit) or 18% (full credit) is forward charge. A bill dated from 22 Sep 2025 that shows 12% is flagged. Freight with no consignment note is not a GTA service and is not reverse charge under this entry. | <https://gstcouncil.gov.in/sites/default/files/2025-09/faq.pdf>, <https://taxroutine.com/repository/gst-notifications/rcm-services/>, <https://www.aaptaxlaw.com/gst-online/gst-on-goods-transport-agency-gta-5-or-18-percent-rcm.html> (22 Dec 2026 law check) |
| 13/2017-CT(Rate) serial 2: advocates | Advocate or firm of advocates to a business entity. Default 18% is **unconfirmed**. The small-entity exemption (12/2017-CT(Rate)) is noted but not tested. | taxroutine (29 Dec 2026) |
| 13/2017-CT(Rate) serial 6: directors | Director to a company or body corporate. Salary under employment is outside it (Schedule III para 1). 18% is **unconfirmed**. | taxroutine (29 Dec 2026) |
| 13/2017-CT(Rate) serial 5AB: commercial rent | Unregistered landlord to a registered tenant, from 10 Oct 2024. Composition tenants are excluded (07/2025-CT(Rate)). Supplies before 1 Feb 2025 are treated as *unclear* because the exact start date was not read. 18% is **unconfirmed**. | taxroutine, Dhruva 57th Council alert |
| 13/2017-CT(Rate) serial 14: security personnel | Non-body-corporate agency to a registered person (not composition). 18% is **unconfirmed**. | taxroutine (29 Dec 2026) |
| 13/2017-CT(Rate) serial 15: rent-a-cab | Non-body-corporate supplier to a body corporate, with fuel included. Not reverse charge if the bill shows 9% central tax (18%) from 1 Nov 2026 (08/2026-CT(Rate)). The same bill from 22 Sep 2025 to 31 Oct 2026 is *unclear*. 5% is **unconfirmed** (this tool's reading of 11/2017-CT(Rate) sr. 10(i)). | Dhruva alert; <https://accounts.iith.ac.in/pdf/GST/15-2025-CTR-eng1758171762.pdf> |
| 10/2017-IT(Rate) serial 1, IGST Act s.5(3): import of services | Supplier outside India, place of supply in India. **No default rate**: the operator types it. | <https://www.dhruvaadvisors.com/wp-content/uploads/2026/11/57th-GST-Council-Meeting.pdf> |
| IGST Act s.13(8)(b) removed 30 Mar 2026 | A foreign intermediary's service is an import from 30 Mar 2026. Before that date it is not reverse charge. s.13(3)(a) is kept, with a watch note. | <https://www.grantthornton.in/en/insights/articles/gst-on-intermediary-services/> |
| 4/2017-CT(Rate) as amended by 04/2026-CT(Rate): used cooking oil 1518, plastic scrap 3915, tyre scrap 4004, e-waste 8549 | From 1 Nov 2026, unregistered seller to registered buyer. **No default rate.** The serial numbers (2A, 3B, 3C, 9) were not matched to each heading. | Dhruva alert; <https://taxgst.in/gst-scrap-rcm-tds-november-2026/> |
| CGST Act s.31(3)(f), Rule 47A | Self-invoice only when the supplier is unregistered (or abroad). It must be issued within 30 days of receipt; the tool shows the due date and counts the days late. | <https://taxinformation.cbic.gov.in/content/html/tax_repository/gst/rules/cgst_rules/active/chapter6/rule47a_v1.00.html> (29 Dec 2026) |
| Rule 46 particulars | Every particular on the self-invoice is labelled with its clause (a)–(s). The serial number is at most 16 characters and unique for the financial year. | <https://taxinformation.cbic.gov.in/content/html/tax_repository/gst/rules/cgst_rules/active/chapter6/rule46_v1.00.html> (29 Dec 2026) |
| CGST Act s.31(3)(g), Rule 52 | Payment voucher with clauses (a)–(j). The tax is on the amount paid, at the purchase's rate. A payment above the unpaid value is refused. | <https://taxinformation.cbic.gov.in/content/html/tax_repository/gst/rules/cgst_rules/active/chapter6/rule52_v1.00.html> (29 Dec 2026) |
| Notification 04/2026-CT, e-invoice schema 1.2 | When "e-invoicing applies" is set (aggregate turnover above Rs 5 crore), self-invoices dated from 1 Jan 2027 need an IRN; 15–31 Dec 2026 is voluntary. The tool prints the supply type RCMDOM or RCMIMP. | Dhruva alert; <https://taxgst.in/e-invoicing-rcm-self-invoices-january-2027/> |
| CGST Act s.2(82), s.49 | Notes that reverse-charge tax is paid in cash, not from input tax credit. | the Act |

The layout of both documents is **this tool's own working layout** of the particulars listed in Rules 46 and 52. No layout is prescribed. It lives in one file, `internal/rcm/document.go`, and is printed with that notice on every document. All rates, dates and entries live in one file, `internal/rcm/rules.go`.

## Install and run

Go 1.25 or later, standard library only:

```sh
go build -o rcm-identifier-self-invoice-payment .
./rcm-identifier-self-invoice-payment                       # http://127.0.0.1:8080/
./rcm-identifier-self-invoice-payment -addr 127.0.0.1:8137 -data ~/rcm.json
go test ./...
```

First set your business under *Business & data*. Then confirm or type each rate under *Rates & rules*. After that, check purchases under *Check & issue*.

## Your data

Everything is in one JSON file (the `-data` path, shown in the interface). It is written atomically with owner-only permissions (0600). Your own user account and an administrator of the machine can read it; nobody else can. It holds supplier names, GSTINs, addresses and amounts. Identifiers never appear in exported file names (`rcm-register.csv`). The tool binds to loopback and makes **no outbound network request**: there is no telemetry, no GST-portal link and no IRP link. A damaged, empty or inconsistent data file is refused at start-up, never opened as an empty register.

## Scope and accuracy: what it does NOT do

- **The list is partial.** It does not model arbitral tribunals, sponsorship, government services, residential rent (5AA), promoters (5B, 5C, s.9(4)), insurance, recovery and direct-selling agents, copyright, RBI committee members or securities lending. It also leaves out metal scrap and every goods entry except the four added on 1 Nov 2026. These are listed in the interface, and any of them returns "not in this tool's list".
- **Rates**: only the GTA's 5% was checked against a source. All others are defaults you must confirm, or blanks you must fill.
- **Time of supply** (CGST s.12(3) and 13(3)) is **not computed**. The tool does not say which month's GSTR-3B a liability belongs to. Use the receipt and payment dates it records to work that out.
- **No IRP upload file (schema 1.2 JSON) and no QR code.** The tool flags which self-invoices need an IRN and records the IRN you obtain. It also does not cancel an e-invoice on the IRP.
- **Place of supply** is your state by default. You set it yourself for exceptions (for example, rent of property in another state). For imports the tool asks whether the place of supply is in India but does not work through IGST s.13(3)–(13).
- Exemptions, the e-commerce-operator GTA rule, and GST TDS on scrap are noted, not computed.
- It does not make anyone compliant. It prepares documents for a person who checks them.
