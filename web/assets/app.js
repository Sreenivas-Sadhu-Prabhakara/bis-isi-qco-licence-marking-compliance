/* BIS / ISI Licence & Marking Compliance Tracker — the local interface.
 *
 * Every rule lives in the Go package behind /api. This file reads the answers and
 * draws them; it works nothing out for itself, so there is no second copy of the
 * reminder tiers, the DRAFT rule or the not-recorded handling to drift out of
 * step with the one that is tested.
 *
 * Everything is built with createElement and textContent rather than innerHTML:
 * a licence number, a standard number or a note is whatever the holder typed, and
 * it goes into the page as text and never as markup. The one piece of markup that
 * comes from the server — the mark schematic — is parsed with DOMParser and
 * imported as a node, so no HTML string is ever assigned anywhere. */
(function () {
  "use strict";

  /* ---------- small helpers ---------- */

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }

  function clear(node) {
    while (node.firstChild) node.removeChild(node.firstChild);
  }

  function byId(id) { return document.getElementById(id); }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }

  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  function query(params) {
    var parts = [];
    Object.keys(params).forEach(function (key) {
      var value = params[key];
      if (value === undefined || value === null || value === "") return;
      parts.push(encodeURIComponent(key) + "=" + encodeURIComponent(value));
    });
    return parts.length ? "?" + parts.join("&") : "";
  }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      var type = response.headers.get("Content-Type") || "";
      if (type.indexOf("application/json") < 0) {
        if (!response.ok) throw new Error("the tool returned " + response.status);
        return response.text();
      }
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      });
    });
  }

  /* An option always carries an explicit value. An <option> without one submits
   * its own label text, which has put a placeholder's wording into a register
   * before now. */
  function option(value, label) {
    var node = document.createElement("option");
    node.value = value === undefined || value === null ? "" : String(value);
    node.textContent = label;
    return node;
  }

  function dateValue(id) {
    var value = byId(id).value;
    return value || "";
  }

  function intValue(id) {
    var raw = byId(id).value;
    if (raw === "") return 0;
    var n = parseInt(raw, 10);
    return isNaN(n) ? 0 : n;
  }

  /* ---------- state the page keeps ---------- */

  var state = null;    // the last /api/state payload
  var summary = null;  // the last /api/summary payload

  function asOf() { return dateValue("asof"); }
  function within() { return byId("within").value || "90"; }

  function licenceById(id) {
    if (!state) return null;
    for (var i = 0; i < state.licences.length; i++) {
      if (state.licences[i].id === id) return state.licences[i];
    }
    return null;
  }

  function productById(id) {
    if (!state) return null;
    for (var i = 0; i < state.products.length; i++) {
      if (state.products[i].id === id) return state.products[i];
    }
    return null;
  }

  function licenceLabel(licence) {
    if (!licence) return "";
    if (licence.cmlNumber) return licence.cmlNumber;
    if (licence.scheme) return "licence (" + licence.scheme + ", no number recorded)";
    return "licence " + licence.id + " (no number recorded)";
  }

  function productLabel(product) {
    if (!product) return "";
    if (product.sku && product.name) return product.sku + " — " + product.name;
    return product.sku || product.name || ("product " + product.id);
  }

  /* ---------- tabs ---------- */

  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));

  function show(name) {
    tabs.forEach(function (button) {
      var on = button.getAttribute("data-tab") === name;
      button.setAttribute("aria-pressed", on ? "true" : "false");
      var panel = byId("panel-" + button.getAttribute("data-tab"));
      if (panel) panel.hidden = !on;
    });
    flash("");
    if (name === "mark") drawMark();
  }

  tabs.forEach(function (button) {
    button.addEventListener("click", function () { show(button.getAttribute("data-tab")); });
  });

  /* ---------- the board ---------- */

  function chip(level, label) {
    var colour = { lapsed: "red", urgent: "red", warn: "amber", notice: "amber", notRecorded: "amber", inDate: "green" }[level] || "amber";
    return el("span", "chip " + colour, label);
  }

  function drawCounts(counts) {
    var box = byId("counts");
    clear(box);
    [
      ["lapsed", "Lapsed", "red"],
      ["urgent", "Due now", "red"],
      ["warn", "Due soon", "amber"],
      ["notice", "Coming up", "amber"],
      ["notRecorded", "Not recorded", "amber"],
      ["inDate", "In date", "green"]
    ].forEach(function (row) {
      var cell = el("div", "c " + row[2]);
      cell.appendChild(el("div", "n", counts[row[0]] || 0));
      cell.appendChild(el("div", "l", row[1]));
      box.appendChild(cell);
    });
  }

  function drawDraftBar() {
    var bar = byId("draft-bar");
    var reasons = byId("draft-reasons");
    clear(reasons);
    if (!summary || !summary.draft) {
      bar.hidden = true;
      return;
    }
    bar.hidden = false;
    bar.textContent = "DRAFT — at least one date on this register was computed from a scheme figure you have not confirmed. Confirm the figures under “Scheme figures”. Nothing else clears this.";
    var list = el("ul", "reasons");
    (summary.draftReasons || []).forEach(function (reason) {
      list.appendChild(el("li", null, reason));
    });
    if (list.firstChild) reasons.appendChild(list);
  }

  function drawBoard(rows) {
    var body = byId("board-table").querySelector("tbody");
    clear(body);
    var empty = byId("board-empty");
    var registerEmpty = !state || (state.licences.length === 0 && state.products.length === 0);
    byId("board-table").parentNode.hidden = rows.length === 0;
    empty.hidden = rows.length > 0;
    if (rows.length === 0) {
      // Carefully not an "all clear": lapsed items and records nobody entered are
      // always listed whatever the window, so an empty list means those are none
      // — it says nothing about the gaps or the draft figures below.
      empty.textContent = registerEmpty
        ? "Nothing on the register yet. Add the licences you hold or have applied for under Licences, then the products they cover."
        : "Nothing is lapsed, nothing is unrecorded, and nothing falls due inside the next " + within() + " days. Widen the window to see what is further out, and read the gaps below.";
    }

    rows.forEach(function (d) {
      var tr = el("tr", d.level === "lapsed" ? "gone" : (d.level === "notRecorded" ? "unknown" : null));

      var status = el("td");
      status.appendChild(chip(d.level, levelLabel(d.level)));
      if (d.draft) status.appendChild(el("span", "chip draft", "DRAFT"));
      tr.appendChild(status);

      tr.appendChild(el("td", null, d.what));

      var subject = el("td", "mono", d.subject);
      subject.appendChild(el("span", "sub2", d.subjectKind));
      tr.appendChild(subject);

      var due = el("td", "mono", d.due || "—");
      if (d.weekend) due.appendChild(el("span", "sub2", d.weekend));
      tr.appendChild(due);

      tr.appendChild(el("td", "num", d.timing));

      var from = el("td");
      from.appendChild(el("span", null, d.level === "notRecorded" ? d.missing : d.from));
      (d.notes || []).forEach(function (note) { from.appendChild(el("span", "sub2", note)); });
      if (d.param) {
        from.appendChild(el("span", "sub2", "Figure: " + d.param + " — " + (d.confirmed ? "confirmed by you" : "NOT CONFIRMED")));
      }
      tr.appendChild(from);

      body.appendChild(tr);
    });
  }

  /* Display wording only. Every verdict, colour decision and sentence that
   * matters comes from the server; an unknown level here falls back to its own
   * name and an amber chip, which errs towards "needs attention". */
  function levelLabel(level) {
    return {
      lapsed: "lapsed", urgent: "due now", warn: "due soon",
      notice: "coming up", inDate: "in date", notRecorded: "not recorded"
    }[level] || level;
  }

  function drawGaps(gaps) {
    var box = byId("gaps");
    clear(box);
    if (!gaps || gaps.length === 0) {
      box.appendChild(el("p", "empty", "Nothing is missing from the register that this tool can see. That is not the same as being compliant — it only means every field this tool asks for has something in it."));
      return;
    }
    var list = el("div", "gaplist");
    gaps.forEach(function (g) {
      var card = el("div", "gap");
      card.appendChild(el("span", "who2", g.subject));
      card.appendChild(el("h4", null, g.what));
      card.appendChild(el("p", null, g.says));
      list.appendChild(card);
    });
    box.appendChild(list);
  }

  /* ---------- licences ---------- */

  function drawLicences() {
    var body = byId("licence-table").querySelector("tbody");
    clear(body);
    byId("licence-empty").hidden = state.licences.length > 0;
    byId("licence-table").parentNode.hidden = state.licences.length === 0;

    state.licences.forEach(function (l) {
      var tr = el("tr");
      var name = el("td", "mono", licenceLabel(l));
      if (l.scheme) name.appendChild(el("span", "sub2", l.scheme));
      if (l.factory) name.appendChild(el("span", "sub2", l.factory));
      tr.appendChild(name);

      tr.appendChild(el("td", null, l.stage === "appliedFor" ? "applied for, not yet granted" : "granted"));
      tr.appendChild(el("td", "mono", l.validUpTo || "not recorded"));
      tr.appendChild(el("td", "mono", l.markingFeeNextDueOn || (l.markingFeeLastPaidOn ? "projected from " + l.markingFeeLastPaidOn : "not recorded")));

      var renewal = el("td", "mono");
      if (l.renewalGrantedOn) {
        renewal.textContent = "granted " + l.renewalGrantedOn;
      } else if (l.renewalAppliedOn) {
        renewal.textContent = "applied " + l.renewalAppliedOn;
        renewal.appendChild(el("span", "sub2", "a pending application does not extend the licence"));
      } else {
        renewal.textContent = "—";
      }
      tr.appendChild(renewal);

      var acts = el("td", "acts");
      var edit = el("button", null, "Edit");
      edit.type = "button";
      edit.addEventListener("click", function () { fillLicenceForm(l); });
      acts.appendChild(edit);
      var remove = el("button", "danger", "Remove");
      remove.type = "button";
      remove.addEventListener("click", function () { removeLicence(l); });
      acts.appendChild(remove);
      tr.appendChild(acts);

      body.appendChild(tr);
    });
  }

  function fillLicenceForm(l) {
    byId("licence-form").setAttribute("data-id", l ? l.id : "");
    byId("licence-form-title").textContent = l ? "Edit " + licenceLabel(l) : "Add a licence";
    byId("lic-stage").value = l ? l.stage : "granted";
    byId("lic-cml").value = l ? l.cmlNumber : "";
    byId("lic-scheme").value = l ? l.scheme : "";
    byId("lic-factory").value = l ? l.factory : "";
    byId("lic-applied").value = l ? l.appliedOn : "";
    byId("lic-granted").value = l ? l.grantedOn : "";
    byId("lic-valid").value = l ? l.validUpTo : "";
    byId("lic-fee-next").value = l ? l.markingFeeNextDueOn : "";
    byId("lic-fee-last").value = l ? l.markingFeeLastPaidOn : "";
    byId("lic-ren-applied").value = l ? l.renewalAppliedOn : "";
    byId("lic-ren-granted").value = l ? l.renewalGrantedOn : "";
    byId("lic-notes").value = l ? l.notes : "";
    show("licences");
    byId("lic-cml").focus();
  }

  byId("lic-reset").addEventListener("click", function () { fillLicenceForm(null); });

  byId("licence-form").addEventListener("submit", function (event) {
    event.preventDefault();
    var payload = {
      id: byId("licence-form").getAttribute("data-id") || "",
      stage: byId("lic-stage").value,
      cmlNumber: byId("lic-cml").value,
      scheme: byId("lic-scheme").value,
      holder: "",
      factory: byId("lic-factory").value,
      appliedOn: dateValue("lic-applied"),
      grantedOn: dateValue("lic-granted"),
      validUpTo: dateValue("lic-valid"),
      renewalAppliedOn: dateValue("lic-ren-applied"),
      renewalGrantedOn: dateValue("lic-ren-granted"),
      markingFeeNextDueOn: dateValue("lic-fee-next"),
      markingFeeLastPaidOn: dateValue("lic-fee-last"),
      notes: byId("lic-notes").value
    };
    api("PUT", "/api/licence", payload).then(function () {
      fillLicenceForm(null);
      flash("Licence saved.", "ok");
      return refresh();
    }).catch(fail);
  });

  function removeLicence(l) {
    api("DELETE", "/api/licence" + query({ id: l.id })).then(function () {
      flash("Licence removed. Any product that pointed at it now reports that its licence is gone — that is deliberate.", "ok");
      return refresh();
    }).catch(fail);
  }

  /* ---------- products ---------- */

  function drawProducts() {
    var box = byId("product-list");
    clear(box);
    byId("product-empty").hidden = state.products.length > 0;
    if (!summary) return;

    summary.products.forEach(function (status) {
      var product = productById(status.id);
      var colour = { lapsed: "red", urgent: "red", warn: "amber", notice: "amber", notRecorded: "amber", inDate: "green" }[status.worst] || "amber";
      var card = el("div", "prod " + colour);

      var head = el("h4");
      head.appendChild(el("span", null, status.subject));
      head.appendChild(chip(status.worst, levelLabel(status.worst)));
      if (status.draft) head.appendChild(el("span", "chip draft", "DRAFT"));
      card.appendChild(head);

      var meta = el("p", "meta");
      meta.appendChild(el("b", null, "Standard: "));
      meta.appendChild(document.createTextNode(status.isStandard || "not recorded"));
      meta.appendChild(document.createTextNode(" · "));
      meta.appendChild(el("b", null, "Order: "));
      meta.appendChild(document.createTextNode(status.qco || "not recorded"));
      meta.appendChild(document.createTextNode(" · "));
      meta.appendChild(el("b", null, "Licence: "));
      meta.appendChild(document.createTextNode(
        status.licenceMissing ? "the linked licence is no longer on the register"
          : (status.licenceCaptured ? status.licenceLabel : "none captured")));
      card.appendChild(meta);

      card.appendChild(el("p", "meta", status.says));

      var list = el("ul", "dls");
      (status.deadlines || []).concat(status.licenceDeadlines || []).forEach(function (d) {
        var item = el("li");
        item.appendChild(chip(d.level, levelLabel(d.level)));
        item.appendChild(document.createTextNode(" " + d.what + (d.due ? " — " + d.due + " (" + d.timing + ")" : "")));
        if (d.draft) item.appendChild(el("span", "chip draft", "DRAFT"));
        item.appendChild(el("span", "say", d.says));
        list.appendChild(item);
      });
      card.appendChild(list);

      if (product && product.reports && product.reports.length) {
        var reps = el("ul", "reps");
        product.reports.forEach(function (rep, index) {
          var item = el("li");
          item.appendChild(el("span", "mono", rep.reportNumber || "(no number)"));
          item.appendChild(document.createTextNode(
            " " + outcomeLabel(rep.outcome) +
            (rep.sampleDrawnOn ? " · sample " + rep.sampleDrawnOn : " · sample date not recorded") +
            (rep.validUpTo ? " · valid to " + rep.validUpTo : " · no validity on the report") +
            (rep.lab ? " · " + rep.lab : "")));
          item.appendChild(el("span", "sp2"));
          var drop = el("button", "danger", "Remove");
          drop.type = "button";
          drop.addEventListener("click", function () {
            api("DELETE", "/api/report" + query({ product: product.id, index: index }))
              .then(function () { flash("Report removed.", "ok"); return refresh(); })
              .catch(fail);
          });
          item.appendChild(drop);
          reps.appendChild(item);
        });
        card.appendChild(reps);
      }

      var acts = el("div", "btnrow");
      var edit = el("button", "btn", "Edit this product");
      edit.type = "button";
      edit.addEventListener("click", function () { fillProductForm(product); });
      acts.appendChild(edit);
      var remove = el("button", "btn", "Remove");
      remove.type = "button";
      remove.addEventListener("click", function () {
        api("DELETE", "/api/product" + query({ id: status.id }))
          .then(function () { flash("Product removed.", "ok"); return refresh(); })
          .catch(fail);
      });
      acts.appendChild(remove);
      card.appendChild(acts);

      box.appendChild(card);
    });
  }

  function outcomeLabel(value) {
    if (!state) return value || "not recorded";
    for (var i = 0; i < state.outcomes.length; i++) {
      if (state.outcomes[i].value === (value || "")) return state.outcomes[i].label;
    }
    return value || "not recorded";
  }

  function fillProductForm(p) {
    byId("product-form").setAttribute("data-id", p ? p.id : "");
    byId("product-form-title").textContent = p ? "Edit " + productLabel(p) : "Add a product";
    byId("pr-sku").value = p ? p.sku : "";
    byId("pr-name").value = p ? p.name : "";
    byId("pr-is").value = p ? p.isStandard : "";
    byId("pr-qco").value = p ? p.qco : "";
    byId("pr-qco-src").value = p ? p.qcoSource : "";
    byId("pr-licence").value = p ? p.licenceId : "";
    byId("pr-sample").value = p ? p.sampleDrawnOn : "";
    var interval = (p && p.sampleInterval) || {};
    byId("pr-interval").value = interval.months ? interval.months : "";
    byId("pr-interval-src").value = interval.source || "";
    byId("pr-interval-eff").value = interval.effectiveFrom || "";
    byId("pr-interval-ok").checked = !!interval.confirmed;
    byId("pr-notes").value = p ? p.notes : "";
    show("products");
    byId("pr-sku").focus();
  }

  byId("pr-reset").addEventListener("click", function () { fillProductForm(null); });

  byId("product-form").addEventListener("submit", function (event) {
    event.preventDefault();
    var months = intValue("pr-interval");
    var payload = {
      id: byId("product-form").getAttribute("data-id") || "",
      sku: byId("pr-sku").value,
      name: byId("pr-name").value,
      isStandard: byId("pr-is").value,
      qco: byId("pr-qco").value,
      qcoSource: byId("pr-qco-src").value,
      licenceId: byId("pr-licence").value,
      sampleDrawnOn: dateValue("pr-sample"),
      sampleInterval: {
        key: "sampleTestMonths",
        months: months,
        source: byId("pr-interval-src").value,
        effectiveFrom: dateValue("pr-interval-eff"),
        confirmed: months > 0 && byId("pr-interval-ok").checked
      },
      reports: [],
      notes: byId("pr-notes").value
    };
    api("PUT", "/api/product", payload).then(function () {
      fillProductForm(null);
      flash("Product saved.", "ok");
      return refresh();
    }).catch(fail);
  });

  byId("report-form").addEventListener("submit", function (event) {
    event.preventDefault();
    api("POST", "/api/report", {
      productId: byId("rep-product").value,
      report: {
        reportNumber: byId("rep-number").value,
        lab: byId("rep-lab").value,
        sampleDrawnOn: dateValue("rep-sample"),
        issuedOn: dateValue("rep-issued"),
        validUpTo: dateValue("rep-valid"),
        outcome: byId("rep-outcome").value,
        notes: byId("rep-notes").value
      }
    }).then(function () {
      byId("report-form").reset();
      fillSelects();
      flash("Report filed.", "ok");
      return refresh();
    }).catch(fail);
  });

  /* ---------- the mark proofing block ---------- */

  function drawMark() {
    var box = byId("mark-out");
    clear(box);
    var id = byId("mark-product").value;
    if (!id) {
      box.appendChild(el("p", "empty", "Add a product first."));
      return;
    }
    api("GET", "/api/mark" + query({ product: id })).then(function (mark) {
      clear(box);
      box.appendChild(el("h3", "sub", mark.subject));

      var frame = el("div", "marksvg");
      // The schematic comes from the server with every value already escaped.
      // It is parsed and imported as a node rather than assigned as markup, so
      // this page contains no HTML-string assignment anywhere.
      var parsed = new DOMParser().parseFromString(mark.svg, "image/svg+xml");
      var root = parsed.documentElement;
      if (root && root.nodeName.toLowerCase() === "svg") {
        frame.appendChild(document.importNode(root, true));
        box.appendChild(frame);
      }

      box.appendChild(el("pre", "markblock", mark.text));

      if (!mark.ready) {
        box.appendChild(el("p", "meta", "This block is incomplete. It is not a mark and it is not ready for anything:"));
        var list = el("ul", "blocking");
        mark.blocking.forEach(function (line) { list.appendChild(el("li", null, line)); });
        box.appendChild(list);
      } else {
        box.appendChild(el("p", "meta", "All three strings are present. That says nothing whatever about whether the marking is correct, and this layout is still not the prescribed mark."));
      }
    }).catch(fail);
  }

  byId("mark-product").addEventListener("change", drawMark);

  /* ---------- scheme figures ---------- */

  function drawParams() {
    var box = byId("param-list");
    clear(box);
    state.params.forEach(function (info) {
      var card = el("div", "param" + (info.usable ? " ok" : ""));
      var head = el("h4");
      head.appendChild(el("span", null, info.label));
      head.appendChild(el("span", "chip " + (info.usable ? "green" : "amber"), info.usable ? "confirmed" : "unconfirmed"));
      card.appendChild(head);
      card.appendChild(el("p", "help", info.help));
      card.appendChild(el("p", "why", info.why));

      var form = el("form");
      var row = el("div", "row3");

      var monthsField = el("div", "field");
      var monthsLabel = el("label", null, "Months");
      var monthsId = "p-" + info.key + "-m";
      monthsLabel.setAttribute("for", monthsId);
      monthsField.appendChild(monthsLabel);
      var monthsWrap = el("div", "inp");
      var months = document.createElement("input");
      months.type = "number";
      months.id = monthsId;
      months.min = "0";
      months.max = "720";
      months.step = "1";
      months.value = info.param.months ? String(info.param.months) : "";
      monthsWrap.appendChild(months);
      monthsField.appendChild(monthsWrap);
      row.appendChild(monthsField);

      var sourceField = el("div", "field");
      var sourceId = "p-" + info.key + "-s";
      var sourceLabel = el("label", null, "Which document it came from");
      sourceLabel.setAttribute("for", sourceId);
      sourceField.appendChild(sourceLabel);
      var sourceWrap = el("div", "inp");
      var source = document.createElement("input");
      source.type = "text";
      source.id = sourceId;
      source.maxLength = 500;
      source.value = info.param.source || "";
      sourceWrap.appendChild(source);
      sourceField.appendChild(sourceWrap);
      row.appendChild(sourceField);

      var effField = el("div", "field");
      var effId = "p-" + info.key + "-e";
      var effLabel = el("label", null, "Effective from");
      effLabel.setAttribute("for", effId);
      effField.appendChild(effLabel);
      var effWrap = el("div", "inp");
      var eff = document.createElement("input");
      eff.type = "date";
      eff.id = effId;
      eff.value = info.param.effectiveFrom || "";
      effWrap.appendChild(eff);
      effField.appendChild(effWrap);
      row.appendChild(effField);

      form.appendChild(row);

      var checkField = el("div", "field");
      var checkLabel = el("label", "check");
      var check = document.createElement("input");
      check.type = "checkbox";
      check.checked = !!info.param.confirmed;
      checkLabel.appendChild(check);
      checkLabel.appendChild(document.createTextNode(" I have confirmed this figure against my own licence document or the current scheme"));
      checkField.appendChild(checkLabel);
      form.appendChild(checkField);

      var actions = el("div", "btnrow");
      var save = el("button", "btn primary", "Save");
      save.type = "submit";
      actions.appendChild(save);
      form.appendChild(actions);

      form.addEventListener("submit", function (event) {
        event.preventDefault();
        var value = months.value === "" ? 0 : parseInt(months.value, 10);
        if (isNaN(value)) value = 0;
        api("PUT", "/api/param", {
          key: info.key,
          months: value,
          source: source.value,
          effectiveFrom: eff.value || "",
          confirmed: value > 0 && check.checked
        }).then(function () {
          flash(info.label + " saved.", "ok");
          return refresh();
        }).catch(fail);
      });

      card.appendChild(form);
      box.appendChild(card);
    });
  }

  /* ---------- settings ---------- */

  byId("tier-form").addEventListener("submit", function (event) {
    event.preventDefault();
    api("PUT", "/api/settings", {
      tiers: {
        noticeDays: intValue("tier-notice"),
        warnDays: intValue("tier-warn"),
        urgentDays: intValue("tier-urgent")
      }
    }).then(function () { flash("Reminder tiers saved.", "ok"); return refresh(); }).catch(fail);
  });

  byId("holder-form").addEventListener("submit", function (event) {
    event.preventDefault();
    api("PUT", "/api/settings", {
      holder: {
        firm: byId("ho-firm").value,
        factory: byId("ho-factory").value,
        contact: byId("ho-contact").value,
        note: byId("ho-note").value
      }
    }).then(function () { flash("Saved.", "ok"); return refresh(); }).catch(fail);
  });

  /* ---------- wiring ---------- */

  function fillSelects() {
    var stage = byId("lic-stage");
    var keepStage = stage.value;
    clear(stage);
    state.stages.forEach(function (s) { stage.appendChild(option(s.value, s.label)); });
    if (keepStage) stage.value = keepStage;

    var outcome = byId("rep-outcome");
    var keepOutcome = outcome.value;
    clear(outcome);
    state.outcomes.forEach(function (o) { outcome.appendChild(option(o.value, o.label)); });
    outcome.value = keepOutcome || "conforms";

    var licence = byId("pr-licence");
    var keepLicence = licence.value;
    clear(licence);
    licence.appendChild(option("", "none captured yet"));
    state.licences.forEach(function (l) { licence.appendChild(option(l.id, licenceLabel(l))); });
    licence.value = keepLicence || "";

    [byId("rep-product"), byId("mark-product")].forEach(function (select) {
      var keep = select.value;
      clear(select);
      if (state.products.length === 0) {
        select.appendChild(option("", "no products on the register"));
      }
      state.products.forEach(function (p) { select.appendChild(option(p.id, productLabel(p))); });
      if (keep) select.value = keep;
    });
  }

  function refresh() {
    return api("GET", "/api/state").then(function (payload) {
      state = payload;
      byId("data-file").textContent = payload.dataFile;
      byId("data-file-full").textContent = payload.dataFile;
      byId("mark-disclaimer").textContent = payload.markDisclaimer;
      if (!byId("asof").value) byId("asof").value = payload.today;
      byId("tier-notice").value = payload.tiers.noticeDays;
      byId("tier-warn").value = payload.tiers.warnDays;
      byId("tier-urgent").value = payload.tiers.urgentDays;
      byId("ho-firm").value = payload.holder.firm || "";
      byId("ho-factory").value = payload.holder.factory || "";
      byId("ho-contact").value = payload.holder.contact || "";
      byId("ho-note").value = payload.holder.note || "";
      byId("dl-schedule").href = "/api/schedule.csv" + query({ asOf: asOf() });
      fillSelects();
      drawLicences();
      drawParams();
      return api("GET", "/api/summary" + query({ asOf: asOf() }));
    }).then(function (payload) {
      summary = payload;
      byId("headline").textContent = payload.headline + " " + payload.note;
      drawCounts(payload.counts);
      drawDraftBar();
      drawGaps(payload.gaps);
      drawProducts();
      return api("GET", "/api/alerts" + query({ asOf: asOf(), withinDays: within() }));
    }).then(function (payload) {
      drawBoard(payload.rows);
    }).catch(fail);
  }

  byId("asof").addEventListener("change", function () { refresh(); });
  byId("within").addEventListener("change", function () { refresh(); });

  refresh();
})();
