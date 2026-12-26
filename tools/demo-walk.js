#!/usr/bin/env node
// The acceptance run in the browser: one case taken from registration to the return of its items in the pages of a
// running demo, a change made directly in the database, and the alert on the Auditor's pages. It takes pictures.
//
// Needs, and the repository installs neither: the Node package "playwright" with a Chromium (require('playwright')
// must work), and "psql" for the one change in the database. Start the demo first:
//
//   make demo && node tools/demo-walk.js [folder for the pictures] ; make demo-stop
//
// Each step prints one line with PASS or FAIL; a failed step stops the walk, because the later pages need it.
'use strict';

const fs = require('fs');
const os = require('os');
const path = require('path');
const crypto = require('crypto');
const { execFileSync } = require('child_process');
const { chromium } = require('playwright');

const demo = process.env.CMS_DEMO_DIR || `/tmp/cms-demo-${process.getuid()}`;
const info = JSON.parse(fs.readFileSync(path.join(demo, 'demo.json'), 'utf8'));
const shots = process.argv[2] || path.join(os.tmpdir(), 'cms-demo-pictures');
const files = fs.mkdtempSync(path.join(os.tmpdir(), 'cms-demo-files-'));
const year = new Date().getFullYear();
const ref = `${100 + (Math.floor(Date.now() / 1000) % 800)}/${year}`;
const seal = 'WALK-S1';
const newSeal = 'WALK-S2';

fs.mkdirSync(shots, { recursive: true });
let browser, desk, signer, signerLink, shotNumber = 0;
const steps = new Map(); // officer and server -> the last code step used

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const officer = (id) => info.Officers.find((o) => o.ID === id);

async function code(id, secret) {
  let bits = '';
  for (const c of secret) bits += 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'.indexOf(c).toString(2).padStart(5, '0');
  const key = Buffer.from(bits.match(/.{8}/g).map((b) => parseInt(b, 2)));
  const name = `${id} ${secret}`;
  const now = () => Math.floor(Date.now() / 30000);
  const step = Math.max(now(), (steps.get(name) || 0) + 1);
  while (step > now() + 1) await sleep(500);
  steps.set(name, step);
  const counter = Buffer.alloc(8);
  counter.writeBigUInt64BE(BigInt(step));
  const mac = crypto.createHmac('sha1', key).update(counter).digest();
  const at = mac[mac.length - 1] & 15;
  return String((mac.readUInt32BE(at) & 0x7fffffff) % 1000000).padStart(6, '0');
}

async function shot(page, name) {
  await sleep(600); // the pages move a little when they open
  await page.screenshot({ path: path.join(shots, `${String(++shotNumber).padStart(2, '0')}-${name}.png`), fullPage: true });
}

/** Opens the signing program's window. The demo's page links to it once the program has been asked for something. */
async function window_(query = '') {
  for (let i = 0; !signerLink && i < 60; i++) {
    await desk.goto(info.Desk);
    const link = desk.locator(`a[href^="${info.Signer}"]`);
    if (await link.count()) signerLink = await link.first().getAttribute('href');
    else await sleep(500);
  }
  if (!signerLink) throw new Error("the demo's page does not link to the signing window");
  await signer.goto(signerLink + query);
}

/** The officer's click in the signing program's window: the first of its buttons that is there. */
async function approve(o) {
  for (let i = 0; i < 60; i++) {
    await window_();
    const button = signer.getByRole('button', { name: /^(Unlock|Sign|Check with the Auditor)$/ });
    if (await button.count()) {
      const pin = signer.locator('#pin');
      if (await pin.count()) await pin.fill(o.PIN);
      await button.first().click();
      return;
    }
    await sleep(500);
  }
  throw new Error(`the signing program asks for nothing: ${await signer.locator('body').innerText()}`);
}

/** Picks a new made-up file in the signing program, for the button of the page with that name. */
async function attach(page, label, name, content) {
  const file = path.join(files, `${name}.pdf`);
  if (!fs.existsSync(file)) fs.writeFileSync(file, content || `%PDF-1.4\nWALK, made up: ${name} ${crypto.randomUUID()}\n`);
  await page.getByRole('button', { name: label, exact: true }).click();
  const row = () => signer.locator('li').filter({ hasText: `${name}.pdf` });
  for (let i = 0; i < 60; i++) {
    await window_(`&dir=${encodeURIComponent(files)}`);
    if (await row().count()) break;
    await sleep(500);
  }
  await row().getByRole('button', { name: 'Pick' }).click();
  await page.getByText(`${name}.pdf`).first().waitFor({ timeout: 30000 }).catch(async (e) => {
    // A fingerprint that is only read shows no name: the button is free again.
    if (!(await page.getByRole('button', { name: label, exact: true }).isEnabled())) throw e;
  });
}

/** Clicks Sign on the page, signs in the signing program and waits until the server saved it. */
async function sign(page, o, button = page.getByRole('button', { name: 'Sign', exact: true }).first()) {
  const saved = page.waitForResponse((r) => /\/commit$/.test(new URL(r.url()).pathname), { timeout: 60000 });
  saved.catch(() => {}); // waited for below; a failure before that is the one to report
  await button.click();
  await approve(o);
  const answer = await saved;
  if (!answer.ok()) throw new Error(`not saved: ${answer.status()} ${await answer.text()}`);
  await sleep(800);
}

async function choose(page, legend, option) {
  await page.getByRole('group', { name: legend, exact: true }).getByText(option, { exact: true }).click();
}

const field = (page, label) => page.getByLabel(label, { exact: true });

/** A browser of the officer's own: the token is put in on the demo's page, then the sign-in page. */
async function signIn(id, server = info.Main) {
  const o = officer(id);
  await desk.goto(info.Desk);
  await desk.locator(`button[name="officer"][value="${id}"]`).click();
  // The signing program looks for another token about once a second, and drops what it was asked before it saw
  // it. Waiting less than that makes the sign-in fail with "no such request".
  await sleep(3000);
  const context = await browser.newContext({ ignoreHTTPSErrors: true, deviceScaleFactor: 2, viewport: { width: 1440, height: 900 } });
  await context.grantPermissions(['local-network-access'], { origin: server }).catch((e) => console.log(`note: ${e.message.split('\n')[0]}`));
  const page = await context.newPage();
  page.setDefaultTimeout(30000);
  // The page asks before it drops what was typed; the walk leaves only after what it typed is signed.
  page.on('dialog', (d) => d.accept());
  await page.goto(server);
  await page.locator('input[name="user_id"]').fill(id);
  await page.locator('input[name="password"]').fill(o.Password);
  await page.locator('input[name="otp"]').fill(await code(id, server === info.Auditor ? o.AuditorTOTP : o.TOTP));
  await page.getByRole('button', { name: 'Sign in', exact: true }).click();
  await approve(o);
  await page.getByRole('button', { name: 'Sign out' }).waitFor();
  return { page, o, context };
}

const open = async (page, server, where) => {
  await page.goto(`${server}/#/${where}`);
  await page.waitForLoadState('networkidle');
};
const there = encodeURIComponent(ref);

async function step(what, f) {
  try {
    await f();
  } catch (e) {
    console.log(`FAIL  ${what}: ${e.message.split('\n').slice(0, 6).join(' ')}`);
    for (const context of browser.contexts()) {
      for (const page of context.pages()) await shot(page, 'failure').catch(() => {});
    }
    throw e;
  }
  console.log(`PASS  ${what}`);
}

async function walk() {
  let io, lm, tl, an;
  await step('sign-in of the Investigating Officer, Lab Manager, Team Lead and Analyst with their demo tokens', async () => {
    io = await signIn('demo-io');
    await shot(io.page, 'io-dashboard');
    lm = await signIn('demo-manager');
    await shot(lm.page, 'manager-dashboard');
    tl = await signIn('demo-lead');
    await shot(tl.page, 'lead-dashboard');
    an = await signIn('demo-analyst');
    await shot(an.page, 'analyst-queue');
  });
  await step('sign-in of the Super Admin, and the users page', async () => {
    const sa = await signIn('demo-admin');
    await shot(sa.page, 'admin-users');
    await sa.context.close();
  });

  // The signing program's sitting is that of the last token put in, so each officer signs in again before signing.
  const again = async (who) => {
    await who.context.close();
    return signIn(who.o.ID);
  };

  await step(`registration of case ${ref} with one mobile phone and its lock PIN`, async () => {
    io = await again(io);
    const p = io.page;
    await open(p, info.Main, 'new-case');
    await field(p, 'Case reference').fill(ref);
    const day = (n) => new Date(Date.now() + 19800000 + n * 86400000).toISOString().slice(0, 10);
    await field(p, 'Date registered').fill(day(0));
    await field(p, 'Unit').fill('DEMO unit');
    await field(p, 'Nature of offence').fill('Made-up offence');
    await p.locator('textarea').first().fill('Extract the chats');
    await choose(p, 'Priority requested', 'Urgent');
    await field(p, 'Reason').fill('Made-up reason');
    await field(p, 'FIR number').fill('1/DEMO');
    await field(p, 'FIR date').fill(day(-3));
    await field(p, 'Police station').fill('DEMO police station');
    await field(p, 'Sections of law (separate with a semicolon)').fill('DEMO section');
    await field(p, 'Forwarding court').fill('DEMO court');
    await field(p, 'Legal due date').fill(day(20));
    await field(p, 'Reason for this date').fill('DEMO court date');
    await choose(p, 'Was this matter pending before 1 July 2024?', 'No');
    await attach(p, 'Attach request letter', 'request-letter');
    await shot(p, 'intake-case-details');
    await p.getByRole('button', { name: 'Next: evidence items' }).click();
    await p.getByRole('button', { name: 'Mobile phone / tablet' }).click();
    await field(p, 'Make').fill('DEMO');
    await field(p, 'Model').fill('Model 1');
    await field(p, 'Serial number').fill('WALK-1');
    await field(p, 'IMEI').fill('490154203237518');
    await field(p, 'Seal number').fill(seal);
    await field(p, 'Seized by').fill('Demo constable');
    await field(p, 'Seized on (IST)').fill(`${day(-2)}T11:30`);
    await field(p, 'Place').fill('Demo address');
    await attach(p, 'Attach photograph', 'photograph-at-seizure');
    await choose(p, 'Power', 'Off');
    await choose(p, 'Flight mode or shielded bag', 'Shielded bag');
    await choose(p, 'SIM card present', 'Yes');
    await choose(p, 'Memory card present', 'No');
    await field(p, 'Device lock PIN').fill('2580');
    await shot(p, 'intake-item');
    await p.getByRole('button', { name: 'Save item' }).click();
    await p.getByRole('button', { name: 'Next: review and sign' }).click();
    await shot(p, 'intake-review-and-sign');
    await sign(p, io.o);
    await shot(p, 'intake-signed');
  });

  await step('acceptance by the Lab Manager', async () => {
    lm = await again(lm);
    const p = lm.page;
    await open(p, info.Main, `incoming/${there}`);
    await choose(p, 'Are the seals intact?', 'Yes');
    await choose(p, 'Are all documents present?', 'Yes');
    await choose(p, 'Are the items as described?', 'Yes');
    await field(p, 'Handed over by').fill('Demo constable');
    await field(p, 'Received by').fill('Demo custodian');
    await choose(p, 'Power', 'Off');
    await choose(p, 'Flight mode or shielded bag', 'Shielded bag');
    await choose(p, 'SIM card present', 'Yes');
    await choose(p, 'Memory card present', 'No');
    await attach(p, 'Attach photograph of item A', 'photograph-on-arrival');
    await choose(p, 'Priority you approve', 'Urgent');
    // The first Sign shows what is missing; when nothing is, it is the button that signs.
    await shot(p, 'acceptance');
    await sign(p, lm.o);
  });

  await step('assignment by the Team Lead', async () => {
    tl = await again(tl);
    const p = tl.page;
    await open(p, info.Main, 'assign');
    const analyst = p.getByLabel(`Analyst for item A of case ${ref}`);
    await analyst.selectOption('demo-analyst');
    await sleep(700); // the page may read its list again just after it opens, and clear what was chosen
    const kept = await analyst.inputValue();
    if (kept !== 'demo-analyst') {
      console.log(`note: the choice of the analyst was cleared by the page (now "${kept}"); chosen again`);
      await analyst.selectOption('demo-analyst');
    }
    await shot(p, 'assignment');
    await sign(p, tl.o);
  });

  await step('receipt of the item by the Analyst', async () => {
    an = await again(an);
    const p = an.page;
    await open(p, info.Main, `receive/${there}`);
    await p.getByLabel('Seal number on item A').fill(seal);
    await choose(p, 'Seal of item A', 'Intact');
    await shot(p, 'receipt-of-item');
    await sign(p, an.o);
  });

  await step('examination: imaging and the signed report', async () => {
    const p = an.page;
    await open(p, info.Main, `examinations/${there}`);
    const image = `%PDF-1.4\nWALK image ${ref}\n`;
    await attach(p, 'Read the image of item A', 'image', image);
    await attach(p, 'Read the image of item A again, after verification', 'image', image);
    await shot(p, 'imaging');
    await sign(p, an.o);
    // The page says "Signed and saved" but still shows the item as waiting for its image: the officer leaves it
    // by the menu and comes back. Not by a reload, which would end the page's sitting with the signing program.
    await p.getByRole('link', { name: 'My queue' }).click();
    await p.getByRole('link', { name: ref, exact: true }).first().waitFor();
    await open(p, info.Main, `examinations/${there}`);
    await attach(p, 'Attach the report of item A', 'report');
    await attach(p, "Attach the tool's log for item A", 'tool-log');
    await field(p, 'Tool used').fill('DEMO tool');
    await field(p, 'Version of the tool').fill('1.0');
    await shot(p, 'report');
    await sign(p, an.o);
  });

  await step('technical review by the Team Lead', async () => {
    tl = await again(tl);
    await open(tl.page, info.Main, `technical-review/${there}`);
    await shot(tl.page, 'technical-review');
    await sign(tl.page, tl.o);
  });

  await step('final review and release by the Lab Manager', async () => {
    lm = await again(lm);
    await open(lm.page, info.Main, `final-review/${there}`);
    await shot(lm.page, 'final-review');
    await sign(lm.page, lm.o);
  });

  await step('re-sealing by the Analyst', async () => {
    an = await again(an);
    const p = an.page;
    await open(p, info.Main, `examinations/${there}`);
    await field(p, 'New seal number').fill(newSeal);
    await attach(p, 'Attach the impression of the new seal of item A', 'seal-impression');
    await choose(p, 'Power', 'Off');
    await choose(p, 'Flight mode or shielded bag', 'Shielded bag');
    await choose(p, 'SIM card present', 'Yes');
    await choose(p, 'Memory card present', 'No');
    await attach(p, 'Attach photograph of item A', 'photograph-at-resealing');
    await shot(p, 're-sealing');
    await sign(p, an.o);
  });

  await step('return of the item to the Investigating Officer: the case is closed', async () => {
    io = await again(io);
    const p = io.page;
    await open(p, info.Main, `return/${there}`);
    await field(p, 'Handed over by').fill('Demo custodian');
    await field(p, 'Seal number on item A').fill(newSeal);
    await choose(p, 'Seal of item A', 'Intact');
    await choose(p, 'Condition of item A', 'As described');
    await p.getByRole('checkbox').check();
    await shot(p, 'return');
    await sign(p, io.o);
  });

  await step('custody history, printed receipts and court package of the closed case', async () => {
    const p = io.page;
    await open(p, info.Main, `custody/${there}`);
    await shot(p, 'custody-history');
    await open(p, info.Main, `receipt/${there}`);
    await shot(p, 'printed-receipts');
    await open(p, info.Main, `court-packages/${there}`);
    await shot(p, 'court-package');
    await p.getByRole('button', { name: 'हिन्दी' }).click();
    await open(p, info.Main, `custody/${there}`);
    await shot(p, 'custody-history-hindi');
    await open(p, info.Main, 'dashboard');
    await shot(p, 'io-dashboard-hindi');
    await p.getByRole('button', { name: 'English' }).click();
  });

  await step("a seal number changed directly in the database, and the alert on the Auditor's pages", async () => {
    const password = fs.readFileSync(path.join(demo, 'main-database', 'superuser-password'), 'utf8');
    execFileSync('psql', ['-h', '127.0.0.1', '-p', '15432', '-U', 'postgres', '-d', 'cms', '-v', 'ON_ERROR_STOP=1', '-c',
      `UPDATE items SET seal_no = 'CHANGED' WHERE case_ref = '${ref}' AND mark = 'A'`],
    { env: { ...process.env, PGPASSWORD: password, PGSSLMODE: 'require' } });
    const au = await signIn('demo-auditor', info.Auditor);
    const p = au.page;
    await open(p, info.Auditor, 'checks');
    await shot(p, 'auditor-integrity-checks');
    await open(p, info.Auditor, 'ledger');
    await shot(p, 'auditor-ledger');
    let seen = false;
    for (let i = 0; i < 40 && !seen; i++) {
      await sleep(3000);
      await open(p, info.Auditor, 'alerts');
      await p.reload();
      await p.waitForLoadState('networkidle');
      seen = (await p.locator('body').innerText()).includes(ref);
    }
    await shot(p, 'auditor-alerts');
    if (!seen) throw new Error(`no alert names case ${ref} after two minutes`);
    await open(p, info.Auditor, 'audit-log');
    await shot(p, 'auditor-audit-log');
    await p.getByRole('button', { name: 'हिन्दी' }).click();
    await open(p, info.Auditor, 'alerts');
    await shot(p, 'auditor-alerts-hindi');
  });

  await step("the Lab Manager's page shows the case on hold", async () => {
    lm = await again(lm);
    await open(lm.page, info.Main, 'alerts');
    await shot(lm.page, 'manager-alerts-after-the-change');
    await open(lm.page, info.Main, `custody/${there}`);
    await shot(lm.page, 'case-on-hold');
    await lm.page.getByRole('button', { name: 'हिन्दी' }).click();
    await shot(lm.page, 'case-on-hold-hindi');
  });
}

(async () => {
  browser = await chromium.launch();
  const context = await browser.newContext({ deviceScaleFactor: 2 });
  desk = await context.newPage();
  await desk.goto(info.Desk);
  signer = await context.newPage();
  await shot(desk, 'demo-desk');
  try {
    await walk();
  } catch {
    process.exitCode = 1;
  } finally {
    await browser.close();
    fs.rmSync(files, { recursive: true, force: true });
    console.log(`pictures in ${shots}`);
  }
})();
