/* RCM identifier: the local interface.
 *
 * Every rule lives in the Go package behind /api. This file asks and draws; it
 * decides nothing, so there is no second copy of the reverse-charge list or the
 * tax arithmetic to drift out of step with the tested one. Money arrives as
 * integer paise and is only formatted here.
 *
 * Everything is built with createElement and textContent: supplier names and
 * descriptions go into the page as text, never as markup. */
(function () {
  "use strict";

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }
  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
  function byId(id) { return document.getElementById(id); }
  function val(id) { return byId(id).value.trim(); }
  function setVal(id, v) { byId(id).value = v == null ? "" : v; }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
    if (message && level === "bad") box.scrollIntoView({ block: "nearest" });
  }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      });
    });
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  /* Indian grouping of whole rupees; paise are integers, so no float arithmetic. */
  function rupees(paise) {
    var neg = paise < 0; if (neg) paise = -paise;
    var r = String(Math.floor(paise / 100)), p = String(paise % 100);
    if (p.length < 2) p = "0" + p;
    if (r.length > 3) {
      var head = r.slice(0, -3), tail = r.slice(-3), parts = [];
      while (head.length > 2) { parts.unshift(head.slice(-2)); head = head.slice(0, -2); }
      parts.unshift(head);
      r = parts.join(",") + "," + tail;
    }
    return (neg ? "-" : "") + "Rs " + r + "." + p;
  }
  function plainRupees(paise) { var p = String(paise % 100); return Math.floor(paise / 100) + "." + (p.length < 2 ? "0" + p : p); }
  function pct(bp) { return bp ? (bp / 100) + "%" : "none"; }
  function day(d) { return d ? d.split("-").reverse().join("-") : ""; }

  function option(select, value, label) {
    var o = el("option", null, label); o.value = value; select.appendChild(o); return o;
  }

  var state = null, register = null, correcting = null;

  /* ---------- tabs ---------- */
  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));
  function show(name) {
    tabs.forEach(function (b) {
      var on = b.getAttribute("data-tab") === name;
      b.setAttribute("aria-pressed", on ? "true" : "false");
      byId("panel-" + b.getAttribute("data-tab")).hidden = !on;
    });
    flash("");
    if (name === "register") loadRegister();
  }
  tabs.forEach(function (b) { b.addEventListener("click", function () { show(b.getAttribute("data-tab")); }); });

  /* ---------- state ---------- */
  function loadState() {
    return api("GET", "api/state").then(function (s) {
      state = s;
      byId("data-file").textContent = s.dataFile;
      byId("data-file-full").textContent = s.dataFile;
      byId("list-read").textContent = day(s.listReadOn);
      fillSelects();
      drawRules();
      drawProfile();
      setupNote();
    });
  }

  function setupNote() {
    var p = state.profile, missing = [];
    if (!p.name) missing.push("legal name");
    if (!p.gstin) missing.push("GSTIN");
    if (!p.address) missing.push("address");
    if (!p.entity) missing.push("business type");
    var note = byId("setup-note");
    note.hidden = !missing.length;
    note.textContent = missing.length ? "Before anything can be issued, set your " + missing.join(", ") + " under Business & data." : "";
  }

  function fillSelects() {
    var rule = byId("c-rule"), keep = rule.value;
    clear(rule);
    option(rule, "", "Choose what was bought");
    state.rules.forEach(function (r) { option(rule, r.id, r.title + " · " + r.notification + " sr. " + r.serial); });
    option(rule, "other", "Something else: not on this tool's list");
    rule.value = keep;
    ["s-state", "i-pos"].forEach(function (id) {
      var s = byId(id), k = s.value;
      clear(s);
      option(s, "", id === "i-pos" ? "Your own state" : "Choose the state");
      state.states.forEach(function (st) { option(s, st.code, st.name + " (" + st.code + ")"); });
      s.value = k;
    });
    var ent = byId("b-entity");
    clear(ent);
    option(ent, "", "Choose");
    state.entities.forEach(function (e) { option(ent, e.value, e.label); });
  }

  function ruleById(id) {
    for (var i = 0; state && i < state.rules.length; i++) if (state.rules[i].id === id) return state.rules[i];
    return null;
  }

  /* ---------- check ---------- */
  function drawQuestions() {
    var box = byId("c-questions"); clear(box);
    var rule = ruleById(val("c-rule"));
    if (!rule) return;
    rule.questions.forEach(function (q) {
      var f = el("div", "field");
      var lab = el("label", null, q.text); lab.htmlFor = "q-" + q.id;
      if (q.hint) { lab.appendChild(document.createTextNode(" ")); lab.appendChild(el("span", "hint", q.hint)); }
      var s = el("select"); s.id = "q-" + q.id; s.setAttribute("data-q", q.id);
      option(s, "", "Choose");
      q.options.forEach(function (o) { option(s, o.value, o.label); });
      s.addEventListener("change", check);
      f.appendChild(lab); f.appendChild(s); box.appendChild(f);
    });
  }

  function facts() {
    var answers = {};
    Array.prototype.forEach.call(document.querySelectorAll("[data-q]"), function (s) { if (s.value) answers[s.getAttribute("data-q")] = s.value; });
    return { ruleId: val("c-rule") === "other" ? "" : val("c-rule"), supplyDate: val("c-date"), supplierStatus: val("c-supplier"), answers: answers };
  }

  var lastVerdict = null;
  function check() {
    clear(byId("preview"));
    if (!val("c-rule")) { clear(byId("verdict")); byId("issue-form").hidden = true; return; }
    api("POST", "api/check", facts()).then(drawVerdict).catch(fail);
  }

  function drawVerdict(v) {
    lastVerdict = v;
    var box = byId("verdict"); clear(box);
    var card = el("div", "verdict " + v.outcome);
    var kick = { "rcm": "Reverse charge", "not-rcm": "Not reverse charge", "unclear": "Cannot decide", "incomplete": "Not decided yet", "not-in-list": "Not in this tool's list" }[v.outcome];
    card.appendChild(el("p", "kicker", kick));
    card.appendChild(el("h3", null, v.headline));
    var ul = el("ul");
    v.reasons.forEach(function (r) { ul.appendChild(el("li", null, r)); });
    v.missing.forEach(function (m) { ul.appendChild(el("li", null, "Still to answer: " + m)); });
    if (ul.firstChild) card.appendChild(ul);
    if (v.rule) {
      card.appendChild(el("p", "rule", "Rule: Notification " + v.rule.notification + ", serial " + v.rule.serial + " (" + v.rule.section + "), in this tool from " + day(v.rule.from) + ". Supplier: " + v.rule.supplierText + ". Recipient: " + v.rule.recipientText + "."));
      (v.rule.notes || []).forEach(function (n) { card.appendChild(el("p", "rule", n)); });
      if (!v.rule.rateSourced) card.appendChild(el("p", "rule", "Rate: " + v.rule.rateBasis));
    }
    box.appendChild(card);
    var form = byId("issue-form");
    form.hidden = v.outcome !== "rcm";
    if (v.outcome === "rcm") arrangeIssueForm(v);
  }

  function arrangeIssueForm(v) {
    var status = val("c-supplier");
    byId("s-gstin-field").hidden = status !== "registered";
    byId("s-invoice-fields").hidden = status !== "registered";
    byId("s-state-field").hidden = status !== "unregistered";
    byId("s-country-field").hidden = status !== "foreign";
    byId("i-pos-field").hidden = status === "foreign";
    byId("i-reason-field").hidden = !correcting;
    byId("issue-what").textContent = v.document === "self-invoice"
      ? "You issue a self-invoice (" + v.supplyType + " for e-invoicing) and, when you pay, a payment voucher."
      : "The registered supplier issues the invoice. Record it here; you issue a payment voucher when you pay.";
    var rule = ruleById(val("c-rule"));
    if (rule && rule.codeHint && !val("i-code")) setVal("i-code", rule.codeHint);
  }

  function purchaseInput() {
    var status = val("c-supplier");
    return {
      facts: facts(),
      supplier: {
        name: val("s-name"), address: val("s-address"),
        gstin: status === "registered" ? val("s-gstin") : "",
        state: status === "unregistered" ? val("s-state") : "",
        country: status === "foreign" ? val("s-country") : ""
      },
      description: val("i-desc"), code: val("i-code"), quantity: val("i-qty"), unit: val("i-unit"),
      value: val("i-value"), placeOfSupply: status === "foreign" ? "" : val("i-pos"),
      supplierInvoiceNo: status === "registered" ? val("s-invno") : "",
      supplierInvoiceDate: status === "registered" ? val("s-invdate") : "",
      supersedes: correcting ? correcting.id : "", reason: correcting ? val("i-reason") : ""
    };
  }

  function previewDraft() {
    api("POST", "api/preview", purchaseInput()).then(function (r) {
      var box = byId("preview"); clear(box);
      if (r.error) { box.appendChild(listBox("blockers", "This cannot be issued as typed", [r.error])); return; }
      if (r.blockers.length) box.appendChild(listBox("blockers", "Draft only: before it can be issued", r.blockers));
      if (r.warnings.length) box.appendChild(listBox("warnings", "Read before issuing", r.warnings));
      var wrap = el("div", "record"); wrap.appendChild(drawDocument(r.document)); box.appendChild(wrap);
    }).catch(fail);
  }

  function listBox(cls, title, items) {
    var d = el("div", cls); d.appendChild(el("strong", null, title));
    var ul = el("ul"); items.forEach(function (i) { ul.appendChild(el("li", null, i)); }); d.appendChild(ul);
    return d;
  }

  function issue() {
    api("POST", "api/purchase", purchaseInput()).then(function (e) {
      var p = e.purchase;
      flash((p.docNo ? "Issued self-invoice " + p.docNo : "Recorded the supplier's invoice " + p.supplierInvoiceNo) + " as entry " + e.id + ". Tax under reverse charge: " + rupees(p.tax.igst + p.tax.cgst + p.tax.sgst + p.tax.utgst) + ".", "ok");
      resetCheck();
      openDocument(e.id);
    }).catch(fail);
  }

  function resetCheck() {
    ["c-rule", "c-date", "c-supplier", "s-name", "s-gstin", "s-state", "s-country", "s-address", "s-invno", "s-invdate", "i-desc", "i-code", "i-qty", "i-unit", "i-value", "i-pos", "i-reason"].forEach(function (id) { setVal(id, ""); });
    correcting = null;
    byId("correcting").hidden = true;
    clear(byId("c-questions")); clear(byId("verdict")); clear(byId("preview"));
    byId("issue-form").hidden = true;
  }

  /* A value typed for one rule or supplier must not outlive it. */
  byId("c-rule").addEventListener("change", function () { setVal("i-code", ""); drawQuestions(); check(); });
  byId("c-date").addEventListener("change", check);
  byId("c-supplier").addEventListener("change", function () { ["s-gstin", "s-state", "s-country", "s-invno", "s-invdate"].forEach(function (id) { setVal(id, ""); }); check(); });
  Array.prototype.forEach.call(document.querySelectorAll("#issue-form input, #issue-form select"), function (n) { n.addEventListener("input", function () { clear(byId("preview")); }); });
  byId("i-preview").addEventListener("click", previewDraft);
  byId("i-issue").addEventListener("click", issue);

  /* ---------- documents ---------- */
  function drawDocument(d) {
    var box = el("article", "doc");
    d.stamps.forEach(function (s) { box.appendChild(el("span", "stamp", s)); });
    box.appendChild(el("h2", null, d.title));
    box.appendChild(el("p", "docno", "No. " + d.number));
    var dl = el("dl");
    d.fields.forEach(function (f) {
      dl.appendChild(el("dt", "cl", f.clause || "·"));
      dl.appendChild(el("dt", "lb", f.label));
      dl.appendChild(el("dd", null, f.value));
    });
    box.appendChild(dl);
    var t = el("table"), head = el("tr");
    ["", "Rate", "Amount"].forEach(function (h, i) { var th = el("th", i ? "num" : null, h); th.scope = "col"; head.appendChild(th); });
    var thead = el("thead"); thead.appendChild(head); t.appendChild(thead);
    var tb = el("tbody");
    function row(a, b, c, cls) { var tr = el("tr", cls); tr.appendChild(el("td", null, a)); tr.appendChild(el("td", "num", b)); tr.appendChild(el("td", "num", c)); tb.appendChild(tr); }
    row(d.kind === "payment-voucher" ? "Amount paid" : "Taxable value", "", d.value);
    d.taxRows.forEach(function (r) { row(r.head, r.rate, r.amount); });
    row("Tax payable by the recipient", "", d.total, "total");
    t.appendChild(tb); box.appendChild(t);
    var ul = el("ul", "dnotes");
    d.notes.forEach(function (n) { ul.appendChild(el("li", null, n)); });
    box.appendChild(ul);
    return box;
  }

  function openDocument(id) {
    api("GET", "api/document?id=" + encodeURIComponent(id)).then(function (d) {
      var body = byId("doc-body"); clear(body); body.appendChild(drawDocument(d));
      byId("doc-view").hidden = false;
      byId("doc-view").scrollIntoView({ block: "start" });
    }).catch(fail);
  }
  byId("doc-close").addEventListener("click", function () { byId("doc-view").hidden = true; });
  byId("doc-print").addEventListener("click", function () {
    document.body.classList.add("printing");
    window.print();
    document.body.classList.remove("printing");
  });

  /* ---------- register ---------- */
  function loadRegister() {
    return api("GET", "api/register").then(function (v) { register = v; drawRegister(); }).catch(fail);
  }

  function count(n, label, bad) {
    var c = el("div", "c" + (bad ? " bad" : "")); c.appendChild(el("div", "n", n)); c.appendChild(el("div", "l", label)); return c;
  }

  function drawRegister() {
    var t = register.totals, totals = byId("totals"); clear(totals);
    totals.appendChild(count(t.live, "live purchases"));
    totals.appendChild(count(rupees(t.taxPaise), "tax under reverse charge"));
    totals.appendChild(count(rupees(t.igst), "IGST"));
    totals.appendChild(count(rupees(t.cgst), "CGST"));
    totals.appendChild(count(rupees(t.sgst + t.utgst), "SGST + UTGST"));
    totals.appendChild(count(t.irnMissing, "self-invoices missing an IRN", t.irnMissing > 0));
    totals.appendChild(count(t.issuedLate, "issued after 30 days", t.issuedLate > 0));
    totals.appendChild(count(t.unpaidEntries, "not fully paid"));
    var w = byId("reg-warnings"); clear(w);
    if (register.warnings.length) w.appendChild(listBox("warnings", "Read these", register.warnings));
    var list = byId("reg-list"); clear(list);
    byId("reg-empty").hidden = register.purchases.length > 0;
    register.purchases.slice().reverse().forEach(function (row) { list.appendChild(drawRow(row)); });
  }

  function chip(text, cls) { return el("span", "chip " + (cls || ""), text); }
  function btn(text, onClick, primary) {
    var b = el("button", "btn " + (primary ? "primary" : "ghost"), text); b.type = "button"; b.addEventListener("click", onClick); return b;
  }
  function inputField(label, type, id) {
    var f = el("div", "field"), l = el("label", null, label), i = el("input"); i.type = type; i.id = id; l.htmlFor = id;
    var wrap = el("div", "inp"); wrap.appendChild(i); f.appendChild(l); f.appendChild(wrap); return f;
  }

  function drawRow(row) {
    var e = row.entry, p = e.purchase, live = row.status === "live";
    var card = el("div", "record" + (live ? "" : " dead"));
    var head = el("div", "head");
    head.appendChild(el("h3", null, (p.docNo ? "Self-invoice " + p.docNo : "Supplier invoice " + p.supplierInvoiceNo) + " · " + p.supplier.name));
    var chips = el("span");
    chips.appendChild(chip(row.status === "superseded" ? "superseded by " + row.supersededBy : row.status, live ? "live" : "bad"));
    if (row.irnState === "missing") chips.appendChild(chip("IRN missing", "bad"));
    if (row.irnState === "attached") chips.appendChild(chip("IRN recorded", "live"));
    if (p.lateDays > 0) chips.appendChild(chip(p.lateDays + " days late", "warn"));
    head.appendChild(chips);
    card.appendChild(head);

    var dl = el("dl");
    function item(k, v) { dl.appendChild(el("dt", null, k)); dl.appendChild(el("dd", null, v)); }
    var hasLiveVoucher = row.vouchers.some(function (v) { return v.status === "live"; });
    var rate = pct(p.rateBP), tax = p.tax.igst + p.tax.cgst + p.tax.sgst + p.tax.utgst;
    item("Entry", e.id + ", recorded " + e.recordedAt.replace("T", " ").slice(0, 16));
    item("Rule", p.notification + " serial " + p.serial + ": " + p.ruleTitle);
    item("Received on", day(p.receiptDate) + (p.dueBy ? " · self-invoice due by " + day(p.dueBy) : ""));
    item("Value", rupees(p.valuePaise));
    item("Tax", rupees(tax) + " at " + rate + (p.tax.inter ? " IGST" : p.tax.ut ? " CGST + UTGST" : " CGST + SGST"));
    item("Paid", rupees(row.paidPaise) + " · unpaid " + rupees(row.outstandingPaise));
    if (p.supersedes) item("Corrects", p.supersedes + ": " + p.reason);
    if (row.cancelReason) item("Cancelled", row.cancelReason);
    card.appendChild(dl);

    var inline = el("div", "inline"); inline.hidden = true;
    var actions = el("div", "btnrow");
    actions.appendChild(btn("View / print", function () { openDocument(e.id); }));
    if (live && row.outstandingPaise > 0) actions.appendChild(btn("Pay: payment voucher", function () { voucherForm(inline, row); }, true));
    if (live && (row.irnState === "missing" || row.irnState === "optional")) actions.appendChild(btn("Record the IRN", function () { irnForm(inline, row); }));
    if (live && !hasLiveVoucher) {
      actions.appendChild(btn("Correct", function () { startCorrection(row); }));
      actions.appendChild(btn("Cancel", function () { cancelForm(inline, e.id, "this purchase"); }));
    }
    card.appendChild(actions);
    card.appendChild(inline);

    if (row.vouchers.length) {
      var ul = el("ul", "vouchers");
      row.vouchers.forEach(function (v) {
        var li = el("li"), x = v.voucher;
        li.appendChild(el("span", null, "Payment voucher " + x.docNo + ": " + rupees(x.amountPaise) + " paid " + day(x.paymentDate) + ", tax " + rupees(x.tax.igst + x.tax.cgst + x.tax.sgst + x.tax.utgst) + (v.status === "cancelled" ? " · CANCELLED: " + v.cancelReason : "")));
        var b = el("span", "btnrow");
        b.appendChild(btn("View", function () { openDocument(v.id); }));
        if (v.status === "live") b.appendChild(btn("Cancel", function () { cancelForm(inline, v.id, "voucher " + x.docNo); }));
        li.appendChild(b); ul.appendChild(li);
      });
      card.appendChild(ul);
    }
    return card;
  }

  function inlineForm(box, title, fields, submitLabel, submit) {
    clear(box); box.hidden = false;
    box.appendChild(el("p", "kicker", title));
    fields.forEach(function (f) { box.appendChild(f); });
    var row = el("div", "btnrow");
    row.appendChild(btn(submitLabel, submit, true));
    row.appendChild(btn("Close", function () { box.hidden = true; clear(box); }));
    box.appendChild(row);
  }

  function voucherForm(box, row) {
    var id = row.entry.id;
    inlineForm(box, "Payment voucher: issued when you pay the supplier (s.31(3)(g))",
      [inputField("Date of payment", "date", "pv-date-" + id), inputField("Amount paid, rupees (unpaid: " + rupees(row.outstandingPaise) + ")", "text", "pv-amt-" + id)],
      "Issue the voucher", function () {
        api("POST", "api/voucher", { purchaseId: id, paymentDate: val("pv-date-" + id), amount: val("pv-amt-" + id) }).then(function (e) {
          flash("Issued payment voucher " + e.voucher.docNo + ".", "ok");
          loadRegister(); openDocument(e.id);
        }).catch(fail);
      });
    setVal("pv-amt-" + id, plainRupees(row.outstandingPaise));
  }

  function irnForm(box, row) {
    var id = row.entry.id;
    inlineForm(box, "IRN returned by the Invoice Registration Portal for " + row.entry.purchase.docNo,
      [inputField("IRN (64 characters)", "text", "irn-" + id), inputField("Acknowledgement number", "text", "ack-" + id), inputField("Acknowledgement date", "date", "ackd-" + id)],
      "Record the IRN", function () {
        api("POST", "api/irn", { purchaseId: id, irn: val("irn-" + id), ackNo: val("ack-" + id), ackDate: val("ackd-" + id) }).then(function () {
          flash("IRN recorded.", "ok"); loadRegister();
        }).catch(fail);
      });
  }

  function cancelForm(box, id, what) {
    inlineForm(box, "Cancel " + what + ": it stays on the register, marked cancelled, and its number is not reused",
      [inputField("Why", "text", "why-" + id)], "Cancel it", function () {
        api("POST", "api/cancel", { targetId: id, reason: val("why-" + id) }).then(function () {
          flash("Cancelled " + what + ".", "ok"); loadRegister();
        }).catch(fail);
      });
  }

  function startCorrection(row) {
    var p = row.entry.purchase;
    resetCheck();
    correcting = { id: row.entry.id };
    var note = byId("correcting");
    note.hidden = false;
    note.textContent = "Correcting entry " + row.entry.id + (p.docNo ? " (" + p.docNo + ")" : "") + ". Answer the questions again: the corrected entry gets a new number and the old one is marked superseded.";
    setVal("c-rule", ruleById(p.ruleId) ? p.ruleId : "");
    setVal("c-date", p.receiptDate);
    setVal("c-supplier", p.supplierStatus);
    drawQuestions();
    setVal("s-name", p.supplier.name); setVal("s-address", p.supplier.address); setVal("s-gstin", p.supplier.gstin);
    setVal("s-state", p.supplierStatus === "unregistered" ? p.supplier.state : ""); setVal("s-country", p.supplier.country);
    setVal("s-invno", p.supplierInvoiceNo); setVal("s-invdate", p.supplierInvoiceDate);
    setVal("i-desc", p.description); setVal("i-code", p.code); setVal("i-qty", p.quantity); setVal("i-unit", p.unit);
    setVal("i-value", plainRupees(p.valuePaise)); setVal("i-pos", p.supplierStatus === "foreign" ? "" : p.placeOfSupply);
    show("check");
    check();
  }

  /* ---------- rules ---------- */
  function drawRules() {
    var list = byId("rules-list"); clear(list);
    state.rules.forEach(function (r) {
      var card = el("div", "record");
      var head = el("div", "head");
      head.appendChild(el("h3", null, r.title));
      head.appendChild(r.confirmedOn ? chip("rate " + pct(r.rateBP) + " confirmed " + day(r.confirmedOn), "live")
        : chip(r.rateBP ? "default " + pct(r.rateBP) + ": not confirmed" : "no rate: type one", "bad"));
      card.appendChild(head);
      var dl = el("dl");
      function item(k, v) { dl.appendChild(el("dt", null, k)); dl.appendChild(el("dd", null, v)); }
      item("Notification", r.notification + ", serial " + r.serial + " (" + r.section + ")");
      item("In this tool from", day(r.from));
      item("Supplier", r.supplierText);
      item("Recipient", r.recipientText);
      item("Rate basis", r.rateBasis);
      card.appendChild(dl);
      if (r.notes && r.notes.length) { var ul = el("ul", "plain"); r.notes.forEach(function (n) { ul.appendChild(el("li", null, n)); }); card.appendChild(ul); }
      r.sources.forEach(function (s) { card.appendChild(el("p", "src", "Source: " + s)); });
      var rr = el("div", "rate-row");
      var f = inputField("Rate, per cent", "text", "rate-" + r.id);
      rr.appendChild(f);
      rr.appendChild(btn("Confirm this rate", function () {
        api("PUT", "api/rate", { ruleId: r.id, rate: val("rate-" + r.id) }).then(function (s) {
          state = s; drawRules(); flash("Rate for " + r.title + " confirmed. It applies to documents issued from now on.", "ok");
        }).catch(fail);
      }, true));
      card.appendChild(rr);
      list.appendChild(card);
      setVal("rate-" + r.id, r.rateBP ? String(r.rateBP / 100) : "");
    });
    var nm = byId("not-modelled"); clear(nm);
    state.notModelled.forEach(function (n) { nm.appendChild(el("li", null, n)); });
  }

  /* ---------- profile ---------- */
  function drawProfile() {
    var p = state.profile;
    setVal("b-name", p.name); setVal("b-gstin", p.gstin); setVal("b-address", p.address); setVal("b-entity", p.entity);
    setVal("b-si", p.siPrefix); setVal("b-pv", p.pvPrefix);
    byId("b-comp").checked = !!p.composition; byId("b-einv").checked = !!p.eInvoice;
  }
  byId("profile-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    api("PUT", "api/profile", {
      name: val("b-name"), gstin: val("b-gstin"), address: val("b-address"), entity: val("b-entity"),
      composition: byId("b-comp").checked, eInvoice: byId("b-einv").checked, siPrefix: val("b-si"), pvPrefix: val("b-pv")
    }).then(function (s) {
      state = s; drawProfile(); setupNote(); flash("Saved. Documents already issued keep the details they were issued with.", "ok");
    }).catch(fail);
  });

  loadState().catch(fail);
})();
