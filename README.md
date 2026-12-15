# BIS / ISI Licence &amp; Marking Compliance Tracker

A free, single-binary **deadline tracker for the BIS licences a manufacturer already holds or has applied for** — the licence validity, the marking fee, the next factory sample for independent testing, and each product's laboratory reports — with escalating reminders that name the date, what the date was computed from, and whether that figure has been confirmed.

It runs on your own machine, serves a small web interface from the binary itself, and stores everything in one local JSON file. It makes **no outbound network call of any kind**.

---

## What it does NOT do — read this first

**It will not tell you which Indian Standard or Quality Control Order applies to what you make.**

The catalogue entry this tool was built from describes an owner who "doesn't know which IS standard applies". That is a real problem and it is **not one software can honestly solve**. The product-to-standard-to-QCO mapping is published regulation spanning hundreds of orders across a dozen ministries, it is amended, and a wrong answer sends a factory to certify against the wrong standard — months and lakhs of rupees in the wrong direction, with the goods still unsellable at the end of it.

So this tool holds **no list of standards, no list of Quality Control Orders, and no mapping between them**. Nothing is seeded, not even as an example file: a specimen standard number in a compliance tool gets copied into a real register. Get the determination from **BIS or the ministry that notified the order**, in writing, then record it here with who told you — and the tool keeps the dates against it.

**It does not draw the prescribed Standard Mark.** The ISI mark is a *prescribed* marking: its construction is set by BIS, and goods marked wrongly are liable to seizure under the Bureau of Indian Standards Act, 2016. We could not source that construction, so we do not draw it. The "mark strings" screen puts the standard number, the CM/L number and the product side by side so you can proofread the three strings that have to appear — and every representation it produces carries, *inside the drawing itself*, the words **"this tool's own working representation — not the prescribed Standard Mark"**. Check the construction against BIS's current specification before anything reaches a label, a product or a die.

**It ships no validity period, no marking-fee cycle, no testing frequency and no penalty figure.** Those are scheme-specific and revised. See *Scheme figures* below.

**It makes nobody compliant.** It is connected to no BIS system, it files nothing, and it knows only what you typed into it.

---

## What it does

- **A licence register.** Each BIS licence you hold or have applied for: the CM/L number, the scheme as your licence words it, the factory, the grant date, the validity date **printed on the licence**, the marking-fee dates, and where a renewal has got to. An application that has been filed is tracked as an application — never as a licence, and no mark may be built on one.
- **A product register.** Each SKU, the Indian Standard and Quality Control Order **you were told** apply to it and who told you, the licence that covers it, and its laboratory reports with their expiry.
- **Four deadlines per subject, graded every day:** licence validity, marking fee, the next factory sample for testing, and whether a conforming laboratory report is current.
- **Escalating reminders** at three tiers — 90, 30 and 7 days by default, all yours to change. A licence is good through the whole of its last day, so that day reads nought days left and is not yet lapsed; the day after, it is.
- **Workings shown on every alert.** Each one names the date, the plain-English answer to "where did this date come from?", which scheme figure it was derived from, and whether that figure is confirmed. There are no bare verdicts.
- **Mark strings to proofread**, with the disclaimer inside the drawing.
- **A schedule you can print or open in a spreadsheet**, carrying the provenance columns and the gaps.

### "Not recorded" is its own answer, everywhere

This is the part that matters most, and the reason for most of the code.

**"No test report recorded" is not "tests are current."** A lapsed laboratory report that reads as compliant is how goods become unsellable, and the shape of that bug is always the same: an absent record quietly counted as a good one.

So the tool models three states where most tools model two:

| | |
| --- | --- |
| **recorded** | a date came off a document you hold |
| **lapsed** | that date has passed — reported with the days elapsed, never as "0 days left" |
| **not recorded** | nobody entered it, and the tool says so loudly |

**Not recorded** has its own count in every roll-up, in the same size type as the rest. It is coloured amber, never grey, because grey reads as "nothing to do here". It ranks worse than "due soon" on the board, because not knowing whether a licence is valid is worse than knowing it expires in three weeks. Every not-recorded row names exactly what is missing. And a forward window — "what falls due in the next 30 days" — always carries the lapsed rows and the not-recorded ones whatever you set it to, because a record nobody entered cannot be scheduled out of the way.

The same applies to a product:

- A product with **no licence captured** is its own category and can never roll up as "in date", however good its testing looks.
- A product whose licence has been **deleted** keeps its dangling link on purpose and reports it. Clearing the link would turn a deletion into a product that looks like it never needed a licence.
- A report recorded as **awaited** or as **not conforming** is never evidence that the product meets its standard, and a newer failure is called out above an older pass.
- A product with **no sample-testing interval set** says so, rather than showing nothing due.

### A renewal applied for is not a renewal granted

A renewal application that has been filed and not granted **does not improve anything**. The licence's status is exactly what it was; the application is stated beside it so you can see where it has got to, in words that cannot be mistaken for an extension. When the renewed licence arrives, you type its new validity date in — the tool will not assume one, even from a grant date.

### Scheme figures, and the DRAFT stamp

Licence validity periods, marking-fee cycles and factory sample-testing frequencies are set by the scheme the licence was granted under and by the order covering the goods. They are revised. **This tool ships none of them.**

Each is a parameter you fill in from your own licence document or the current scheme, with **its own source note and effective date**, and a box you tick to say you have confirmed it. Until all four of those are present, the figure is not usable — and:

- every deadline projected from it is marked **DRAFT**, with the reason;
- every summary containing one is stamped **DRAFT** at the top of the page and at the top of the CSV export;
- nothing clears the stamp except confirming the figure.

A date you read off your own licence is never a draft: it came from the document, not from arithmetic. A *projected* date says so in as many words — "projected: granted 2026-01-01 plus the licence validity period — **NOT the date printed on your licence**" — even once the figure is confirmed.

A not-recorded deadline is not a draft either. It shows no date at all, so there is nothing to stamp, and marking it DRAFT beside the genuinely provisional dates would dilute the stamp until nobody read it. Not recorded is the louder state.

---

## Who it's for

MSME manufacturers in **India** whose products have been pulled under mandatory BIS certification by a Quality Control Order — toys, footwear, electrical goods, steel, kitchenware, fasteners and the rest — and who now hold, or are applying for, a BIS licence for the first time. The operators without a compliance department, where the person who renews the licence is also the person running the line.

---

## The named rules this tool implements

| Rule | Instrument |
| --- | --- |
| Mandatory certification of notified goods, the Standard Mark, and the consequences of marking goods without a valid licence or marking them wrongly | **Bureau of Indian Standards Act, 2016** |
| Goods brought under mandatory certification product by product, each order naming the goods and the Indian Standard | **Quality Control Orders (QCOs)**, notified by the administrative ministry |
| The licence granted for use of the Standard Mark, identified by its **CM/L number**, under the scheme the licence names | **Bureau of Indian Standards (Conformity Assessment) Regulations, 2018** |
| The marking itself | **ISI marking / the Standard Mark** |

**That is the whole list, and it is deliberately short.** This tool cites no QCO number, no Indian Standard number, no section number, no fee, no validity period, no testing frequency and no penalty amount — because we could not state any of them with confidence, and an authoritative-looking wrong value in this domain is far worse than an empty field you have to fill. Every figure the arithmetic uses comes from you, carries your source note, and is unconfirmed until you say otherwise.

---

## Install and run

One binary, nothing outside the Go standard library. With Go 1.25 or later:

```sh
# build it once, then run the binary anywhere
go build -o bis-isi-qco-licence-marking-compliance .
./bis-isi-qco-licence-marking-compliance

# or run it straight from the source directory
go run .

# choose a different port or data file
./bis-isi-qco-licence-marking-compliance -addr 127.0.0.1:8137 -data ~/bis-register.json
```

Then open <http://127.0.0.1:8080/>.

| Flag | Default | Meaning |
| --- | --- | --- |
| `-addr` | `127.0.0.1:8080` | Address to listen on. Loopback only, so the tool is not reachable from your network. |
| `-data` | `./bis-isi-qco-licence-marking-compliance-data.json` | Path to the local data file. |

Run the tests with `go test ./...`. Format and vet with `gofmt -l .` and `go vet ./...`.

**Where to start:** add the licences you hold under **Licences** — the CM/L number and the validity date printed on each. Then add the products they cover under **Products &amp; testing**, with the standard and order BIS told you apply. Then fill in **Scheme figures** from your own licence and confirm them, which clears the DRAFT stamp.

---

## Where your data is stored, and who can read it

In the single JSON file named by `-data`. The path is printed when the tool starts and shown in the interface. Back it up by copying that one file. It is written atomically — to a temporary file in the same directory, then renamed into place — so an interrupted write cannot corrupt what you already had, and it is written with **owner-only permissions (mode 600)**.

**That file holds your CM/L licence numbers, your factory details and your laboratory report numbers, and they are commercially sensitive.** Who can read it:

- the user account that runs this tool;
- anyone with administrator or `root` access to this machine;
- anyone who can read your backups, if that folder is backed up — including a cloud sync folder, which this tool cannot see into;
- anyone you hand a copy of the file to.

Nobody else, and nothing automatic. The licence number does not appear in this tool's log output, and no export is ever named after your business or your licence: the schedule downloads as `bis-compliance-schedule.csv` and nothing more.

Nothing leaves the machine. The interface is embedded in the binary, the tool binds to the loopback address, and it makes **no outbound network call of any kind** — no account, no telemetry, no analytics, no update check, no third-party script or font, and no connection to BIS or any other portal.

---

## The two files it writes

Neither is a prescribed form. There is no statutory return here — a BIS licence holder files on BIS's own portal, and nothing in this tool is submitted anywhere.

- **The schedule** (`bis-compliance-schedule.csv`) is **this tool's own working layout**, and its first row says so. It carries every deadline with its status, its provenance, the parameter behind it and whether that parameter is confirmed — plus, in the same file, the list of what the tool does **not** know about your register. A schedule of only the known dates is exactly the document that misleads.
- **The product template** (`bis-product-template.csv`) shows the shape a product row needs: the column headings and one row describing what each column is for. It contains **no example values at all** — no specimen standard number, no specimen order, no specimen interval, not even a specimen date — because the numbers in a sample row get copied into real registers.

---

## Scope and accuracy

This is a planning aid for licences you already hold. It is not legal advice, it is not a certification service, it submits nothing on your behalf, and it is connected to no government system.

It knows only what you typed in. A product you did not add cannot appear here; a licence you did not record cannot be tracked; a date typed wrongly stays wrong. The gaps it lists are blanks in your own register, not findings against you.

Three places where this tool deliberately stops short rather than assert something it cannot stand behind:

- **Which standard and which order apply to your goods.** Not here, not ever. Ask BIS or the ministry that notified the order.
- **The construction of the Standard Mark.** We could not source it, so we do not draw it. What the tool renders is a proofing aid that says so on its face.
- **Validity periods, marking-fee cycles, testing frequencies and the consequences of missing them.** The tool ships no number for any of them and will not replace a guess with another guess.

One more thing it does not do: **it does not move a deadline off a weekend.** If your licence runs to a Saturday, the tool says so and tells you the office is probably shut — it does not roll the date forward or back, because whether yours shifts is for your scheme and your branch office to say.

Confirm every date, period and requirement with BIS, with the branch office named on your licence, or with the ministry that notified the order, before you act on anything here.

---

Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)** — free, open-source tools for micro and small businesses in India and the Philippines. MIT licensed.
