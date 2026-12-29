// The button "Fill with demo details" in the demo's band. It types made-up details into the page that is open, as
// an officer would, and attaches made-up files. It signs nothing and presses no other button. The pages of an
// installation have nothing of it.
"use strict";
(() => {
  const signer = "http://127.0.0.1:47615";
  const pause = (ms) => new Promise((done) => setTimeout(done, ms));
  const some = (from, to) => String(Math.floor(from + Math.random() * (to - from)));
  const year = () => new Date().getFullYear();
  const day = (n) => new Date(Date.now() + 5.5 * 3600e3 + n * 864e5).toISOString().slice(0, 10); // in India

  // The first rule that fits the name of the field counts.
  const values = [
    [/^Date registered|^First day/, () => day(0)], [/^FIR date/, () => day(-3)], [/^Legal due date/, () => day(20)],
    [/^Last day/, () => day(7)], [/^Seized on/, () => `${day(-2)}T11:30`],
    [/^FIR number/, () => `${some(100, 999)}/${year()}`],
    [/^Seal number on item (\S+)$/, (input, [, mark]) => registeredSeal(input, mark)],
    [/^(New s|S)eal number$/, () => `DEMO-S${some(1000, 9999)}`],
    [/^IMEI/, () => "490154203237518"], // the example number of the standard
    [/^MAC/, () => "00:1A:2B:3C:4D:5E"], [/^UIN/, () => `UA${some(1e6, 1e7)}DEMO`], [/^ICCID/, () => `8991${some(1e14, 1e15)}`],
    [/^Account ID/, () => "demo.account@example.com"], [/^Serial number/, () => `DEMO-${some(1e5, 1e6)}`],
    [/^Battery/, () => "80"], [/^Visible damage/, () => "DEMO: small scratch on the back"],
    [/^Device lock/, () => "2580"], [/^Colour/, () => "Black"], [/^Make/, () => "DEMO"], [/^Model/, () => "Model 1"],
    [/^User ID of the Super Admin/, () => "demo-admin"], [/^User ID/, () => `demo-user-${some(100, 999)}`],
    [/^Name/, () => "Demo New Officer"], [/^Rank/, () => "Constable"], [/^ID number/, () => `DEMO-${some(100, 999)}`],
    [/^(Handed over|Seized) by|^Who does it/, () => "Demo constable"], [/^Received by/, () => "Demo custodian"],
    [/^Unit/, () => "DEMO unit"], [/^Nature of offence/, () => "DEMO: made-up offence"], [/^Police station/, () => "DEMO police station"],
    [/^Sections/, () => "DEMO section 1; DEMO section 2"], [/^Forwarding court/, () => "DEMO court"], [/^Place/, () => "Demo address"],
    [/^Examination required/, () => "DEMO: extract the chats and the call records"],
    [/^Tool used/, () => "DEMO tool"], [/^Version of the tool/, () => "1.0"], [/reason|^Why/i, () => "DEMO: made-up reason"],
  ];
  const answers = [[/pending before/, "No"], [/^Priority/, "Urgent"]]; // of any other question, the first answer
  const never = /^Return item|cannot sign$/; // the other way out of a page, not the usual one

  const nameOf = (el) => {
    const label = el.closest("label")?.cloneNode(true);
    label?.querySelectorAll("input, select, textarea, .field-error").forEach((e) => e.remove());
    return (el.getAttribute("aria-label") ?? label?.textContent ?? "").replace(/\s+/g, " ").trim();
  };
  const open = (el) => el.checkVisibility() && !el.disabled && !el.readOnly && !el.closest("[inert], .filter-panel, [data-kept]") && (el.required || !el.closest(".find"));
  const all = (selector) => [...document.querySelectorAll(selector)].filter(open);

  // The seal that the record shows beside the field, or on the item's card of the same page.
  function registeredSeal(input, mark) {
    const row = input.closest("tr")?.querySelectorAll("td .mono:not(input)")[1] ?? input.closest(".form.one")?.querySelector(".sub .mono");
    const card = [...document.querySelectorAll(".card")].find((c) => c.textContent.includes(`Item ${mark} as re-sealed`));
    return (row ?? card?.querySelector("dd.mono"))?.textContent ?? "";
  }

  // React hears a value only when it is set through the element's own property.
  function put(el, value) {
    Object.getOwnPropertyDescriptor(Object.getPrototypeOf(el), "value").set.call(el, value);
    el.dispatchEvent(new Event(el.tagName === "SELECT" ? "change" : "input", { bubbles: true }));
  }

  function valueFor(el) {
    const name = nameOf(el);
    if (el.dataset.field === "case_ref") return `${some(1000, 9999)}/${year()}`;
    if (/^Case reference/.test(name)) return `901/${year()}`; // a case of the demo, to look at
    const rule = values.find(([is]) => is.test(name));
    if (rule) return rule[1](el, name.match(rule[0]));
    return el.type === "date" ? day(-1) : el.type === "text" || el.tagName === "TEXTAREA" ? `DEMO: ${name.toLowerCase()}`.slice(0, 200) : "";
  }

  // One change at a time: a choice can bring new fields.
  function fillOne(tried) {
    const fresh = (el) => !tried.has(el) && tried.add(el);
    for (const set of all("#content fieldset.choice")) {
      const labels = [...set.querySelectorAll("label")];
      if (!labels.length || set.querySelector("input:checked, input:disabled") || !fresh(set)) continue;
      const wanted = answers.find(([is]) => is.test(set.querySelector("legend").textContent))?.[1];
      (labels.find((l) => l.textContent === wanted) ?? labels[0]).querySelector("input").click();
      return true;
    }
    for (const el of all("#content select")) {
      const option = [...el.options].find((o) => o.value && !o.disabled);
      if (el.value || !option || !(el.required || /^Analyst for item/.test(nameOf(el))) || !fresh(el)) continue;
      put(el, option.value);
      return true;
    }
    for (const el of all("#content .confirm input[type=checkbox]")) {
      if (el.checked || never.test(nameOf(el)) || !fresh(el)) continue;
      el.click();
      return true;
    }
    for (const el of all("#content :is(input, textarea)")) {
      if (/^(checkbox|radio|file|search|month)$/.test(el.type) || el.value || !fresh(el)) continue;
      const value = valueFor(el);
      if (!value) continue;
      put(el, value);
      return true;
    }
    return false;
  }

  // The form takes a certificate or a list from a file of the browser: the demo has one of each.
  async function chooseFile(input) {
    const list = input.accept === ".crl";
    const name = list ? "demo-list.crl" : /authority/.test(nameOf(input)) ? "demo-dsc-root.pem" : "demo-new-officer.pem";
    const answer = await fetch(`/${name}`);
    if (!answer.ok) throw new Error(`${name}: ${answer.status}`);
    const files = new DataTransfer();
    files.items.add(new File([await answer.blob()], name));
    input.files = files.files;
    input.dispatchEvent(new Event("change", { bubbles: true }));
  }

  // The next request for a file carries the name of a made-up one, which the demo's signing program then picks
  // itself. Its window is not opened.
  let wanted = "";
  const plainFetch = window.fetch;
  window.fetch = (to, options) => {
    if (wanted && to === `${signer}/v1/files`) {
      to += `?demo=${wanted}`;
      wanted = "";
    }
    return plainFetch.call(window, to, options);
  };

  async function attach(button, run) {
    const label = (button.getAttribute("aria-label") ?? button.textContent).toLowerCase();
    const page = decodeURIComponent(location.hash);
    // The two readings of one image, and the officer's copy of an uploaded file, are the same file each time.
    const image = label.match(/^read the image of item (\S+)/);
    wanted = image ? `image-${page.match(/\d+\/\d{4}/)?.[0] ?? "case"}-${image[1]}`
      : /^read your copy|the uploaded file$/.test(label) ? "uploaded-file"
      : `${label.replace(/^attach (an? |the )?/, "")}-${run}`;
    wanted = wanted.toLowerCase().replace(/[^a-z0-9]+/g, "-").slice(0, 60);
    button.click();
    for (let i = 0; i < 300; i++) {
      await pause(100);
      if (!button.isConnected || !button.disabled) break;
    }
    wanted = "";
    const message = button.isConnected ? button.parentElement.querySelector(".action-message")?.textContent : "";
    if (message) throw new Error(message);
  }

  const without = (button) => {
    const place = button.closest(".pick-field, li.row");
    if (place) return !place.querySelector(".sub button.link");
    const before = button.closest(".pick").previousElementSibling; // the list of the files, or the last file
    return !before?.matches("p.sub") && !before?.querySelector("li");
  };

  async function fill(say) {
    const run = some(1e5, 1e6);
    const tried = new Set();
    let n = 0;
    // New case, step 2: a first item, of the first kind.
    const tiles = all("#content .tile");
    if (tiles.length && !document.querySelector(".tile.on") && /No item is added yet/.test(document.querySelector("#content").textContent)) {
      tiles[0].click();
      n++;
      await pause(300);
    }
    for (let round = 0; round < 20; round++) {
      const before = n;
      while (fillOne(tried)) {
        n++;
        await pause(25);
      }
      for (const input of all("#content input[type=file]")) {
        if (input.files.length || tried.has(input)) continue;
        tried.add(input);
        await chooseFile(input);
        n++;
      }
      const button = all("#content .pick > button.btn").find((b) => !tried.has(b) && without(b));
      if (button) {
        tried.add(button);
        say("Attaching made-up files…");
        await attach(button, run);
        n++;
      }
      await pause(60);
      if (n === before) break;
    }
    return n;
  }

  document.addEventListener("click", async (ev) => {
    const button = ev.target.closest?.(".demo-fill");
    if (!button) return;
    const words = button.nextElementSibling;
    const say = (text) => { words.textContent = text; };
    button.disabled = true;
    say("Filling…");
    try {
      say(await fill(say) ? "Filled. Look at it, then go on or sign." : "Nothing on this page is left to fill.");
    } catch (e) {
      say(`Stopped: ${e.message}`);
    }
    button.disabled = false;
  });
})();
