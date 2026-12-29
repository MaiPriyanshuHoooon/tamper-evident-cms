#!/usr/bin/env node
// The acceptance run in the browser: one case taken from registration to the return of its items in the pages of a
// running demo, a change made directly in the database, and the alert on the Auditor's pages. It takes pictures.
//
// Needs, and the repository installs neither: the Node package "playwright" with a Chromium (require('playwright')
// must work), and "psql" for the one change in the database. Start the demo first:
//
//   make demo && node tools/demo-walk.js [folder for the pictures] ; make demo-stop
//
// CMS_BROWSER names another Chromium to use, such as Brave.
//
// With HELP_OUT=web/src/help it also takes the pictures of the Help pages, on a demo that was just started, and
// writes where the arrows point to pictures.json. A picture that looks different for each role is taken once for each,
// with the role at the end of its name. Build the pages after it.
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
// A plain name: it can be read in the pictures of Help.
const files = '/tmp/demo-files';
fs.rmSync(files, { recursive: true, force: true });
fs.mkdirSync(files);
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
  // The start of the demo signs the officers in itself, and a code counts once: the first one here is made a minute
  // after the start.
  while (Date.now() - fs.statSync(path.join(demo, 'demo.json')).mtimeMs < 60000) await sleep(500);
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

/**
 * A picture for the Help page: `marks` gives the thing that a step of the text speaks of, by the number of the step.
 * `only` takes that part of the page alone.
 */
const helpOut = process.env.HELP_OUT;
const helpPictures = {};
async function help(page, name, marks, only) {
  if (!helpOut) return;
  const size = page.viewportSize();
  await page.evaluate(() => {
    scrollTo(0, 0);
    document.activeElement?.blur();
    document.querySelectorAll('.demo-band').forEach((e) => { e.style.display = 'none'; });
  });
  const boxes = {};
  for (const [n, what] of Object.entries(marks)) {
    await what.first().waitFor({ timeout: 10000 }).catch((e) => { throw new Error(`picture ${name}, number ${n}: ${e.message}`); });
    boxes[n] = await what.first().boundingBox();
  }
  const low = Math.max(...Object.values(boxes).map((b) => b.y + b.height));
  // As high as the last number needs, or moved down to it on a long page. The numbers are measured again after that.
  const height = Math.min(1080, Math.max(640, Math.ceil(low + 70)));
  await page.setViewportSize({ width: size.width, height });
  await page.evaluate((y) => scrollTo(0, y), Math.max(0, low + 70 - height));
  await sleep(900);
  const part = only ? await only.first().boundingBox() : { x: 0, y: 0, width: size.width, height };
  const clip = { x: Math.max(0, part.x - 8), y: Math.max(0, part.y - 8), width: Math.min(size.width, part.width + (only ? 16 : 0)), height: Math.min(height, part.height + (only ? 16 : 0)) };
  const at = [];
  for (const [n, what] of Object.entries(marks)) {
    const b = await what.first().boundingBox();
    const share = (part, whole) => Math.round((part / whole) * 1000) / 10;
    const inX = (b.x - clip.x) / clip.width, inY = (b.y + b.height / 2 - clip.y) / clip.height;
    if (inX < 0 || inX > 1 || inY < 0 || inY > 1) {
      console.log(`FAIL  picture ${name}: number ${n} is outside the picture`);
      process.exitCode = 1;
    }
    at.push([Number(n), share(inX, 1), share(inY, 1), share(b.width, clip.width), share(b.height, clip.height)]);
  }
  await page.screenshot({ path: path.join(helpOut, `${name}.jpg`), type: 'jpeg', quality: 78, scale: 'css', clip });
  helpPictures[name] = { width: Math.round(clip.width), height: Math.round(clip.height), marks: at };
  await page.setViewportSize(size);
  await page.evaluate(() => document.querySelectorAll('.demo-band').forEach((e) => { e.style.display = ''; }));
}
const menu = (page, name) => page.locator('.menu a').filter({ hasText: name });
const card = (page, title) => page.locator('.card').filter({ has: page.getByRole('heading', { name: title, exact: true }) });
const button = (page, name) => page.getByRole('button', { name, exact: true });

/** Opens the address in a new tab in place of `page`: both the demo's page and the signing window load themselves anew every few seconds, which would break into a second opening. */
async function reopen(page, address) {
  const context = page.context();
  await page.close();
  const next = await context.newPage();
  await next.goto(address);
  return next;
}

/** Opens the signing program's window. The demo's page links to it once the program has been asked for something. */
async function window_() {
  for (let i = 0; !signerLink && i < 60; i++) {
    desk = await reopen(desk, info.Desk);
    const link = desk.locator(`a[href^="${info.Signer}"]`);
    if (await link.count()) signerLink = await link.first().getAttribute('href');
    else await sleep(500);
  }
  if (!signerLink) throw new Error("the demo's page does not link to the signing window");
  signer = await reopen(signer, signerLink);
}

/** The officer's click in the signing program's window: the first of its buttons that is there. */
async function approve(o) {
  for (let i = 0; i < 60; i++) {
    await window_();
    const button = signer.getByRole('button', { name: /^(Unlock|Sign|Check with the Auditor)$/ });
    if (await button.count()) {
      const pin = signer.locator('#pin');
      const unlocks = (await pin.count()) > 0;
      const name = unlocks ? 'signer-unlock' : 'signer-sign';
      if (!helpPictures[name]) await help(signer, name, { [unlocks ? 4 : 1]: unlocks ? pin : button.first() });
      if (unlocks) await pin.fill(o.PIN);
      await button.first().click();
      return;
    }
    await sleep(500);
  }
  throw new Error(`the signing program asks for nothing: ${await signer.locator('body').innerText()}`);
}

/** Gives a new made-up file to the button of the page with that name. */
async function attach(page, label, name, content) {
  const file = path.join(files, `${name}.pdf`);
  if (!fs.existsSync(file)) fs.writeFileSync(file, content || `%PDF-1.4\nWALK, made up: ${name} ${crypto.randomUUID()}\n`);
  const button = page.getByRole('button', { name: label, exact: true });
  const chooser = page.waitForEvent('filechooser');
  await button.click();
  await (await chooser).setFiles(file);
  await page.getByText(`${name}.pdf`).first().waitFor({ timeout: 30000 }).catch(async (e) => {
    // A fingerprint that is only read shows no name: the button is free again.
    if (!(await button.isEnabled())) throw e;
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
  desk = await reopen(desk, info.Desk);
  await desk.locator(`button[name="officer"][value="${id}"]`).click();
  // The page is drawn again with the new token; only then can it be opened again.
  await desk.getByText(`Token in the reader: ${o.Name}.`).waitFor();
  const context = await browser.newContext({ ignoreHTTPSErrors: true, deviceScaleFactor: 2, viewport: { width: 1440, height: 900 } });
  await context.grantPermissions(['local-network-access'], { origin: server }).catch((e) => console.log(`note: ${e.message.split('\n')[0]}`));
  const page = await context.newPage();
  page.setDefaultTimeout(30000);
  // The page asks before it drops what was typed; the walk leaves only after what it typed is signed.
  page.on('dialog', (d) => d.accept());
  await page.goto(server);
  if (!helpPictures['sign-in']) {
    await page.locator('.backdrop.ready').waitFor(); // the print behind the card
    await sleep(3000);
    await help(page, 'sign-in', { 3: page.locator('input[name="user_id"]') });
    await help(page, 'forgotten', { 1: page.getByRole('link', { name: 'Forgot password or lost phone?' }) }, page.locator('form.card'));
  }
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
  await sleep(800); // the old page stays until the new one has its data
};
const roleOf = (id) => ({ 'demo-io': 'io', 'demo-manager': 'lab_manager', 'demo-lead': 'team_lead', 'demo-analyst': 'analyst', 'demo-admin': 'super_admin', 'demo-auditor': 'auditor' })[id];

/** The parts of the frame, which every role has: the bell, the search and Settings; and Find cases. */
async function helpOfTheFrame({ page, o }, server = info.Main) {
  if (!helpOut) return;
  const role = roleOf(o.ID);
  const bell = page.locator('button.bell');
  await bell.click();
  await help(page, `bell-${role}`, { 1: bell });
  await page.keyboard.press('Escape');
  await page.keyboard.press('Control+k');
  await help(page, `palette-${role}`, { 1: page.locator('.palette-box') });
  await page.keyboard.press('Escape');
  const last = new URL(page.url()).hash.slice(2);
  await open(page, server, 'settings');
  await help(page, `settings-${role}`, { 3: menu(page, 'Settings') });
  if (await menu(page, 'Find cases').count()) {
    await open(page, server, 'search');
    await help(page, `find-cases-${role}`, { 1: page.locator('input[type="search"]'), 2: page.locator('form[role="search"] select') });
  }
  await open(page, server, last);
}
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

/**
 * With WORDS_OUT=web/src/pagewords.json it only collects the fixed words of every page, for the search from anywhere:
 * headings, columns, fields, buttons and states. A word counts only when it stands in the program itself, so that no
 * name, number or reason of a case comes with it.
 */
async function collectWords(out) {
  const src = path.join(__dirname, '..', 'web', 'src');
  const source = fs.readdirSync(src, { recursive: true }).filter((f) => /\.tsx?$/.test(f) && !/\.test\./.test(f)).map((f) => fs.readFileSync(path.join(src, f), 'utf8')).join('\n');
  const read = (page) => page.evaluate(() => [...document.querySelectorAll('#content :is(h1, h2, h3, th, dt, legend, label, button, .btn, .note, .status, .empty, p, summary, a, .sub)')]
    .filter((e) => e.checkVisibility() && !e.closest('.sr-only, dialog'))
    .flatMap((e) => [e.textContent, ...[...e.childNodes].filter((n) => n.nodeType === 3).map((n) => n.nodeValue)]).map((w) => w.trim()));
  const words = {};
  const cases = ['901', '902', '903', '904'].map((n) => encodeURIComponent(`${n}/${year}`));
  const more = { incoming: cases, priority: [], 'final-review': cases, 'technical-review': cases, team: cases, assign: [], examinations: cases, reports: cases, custody: cases, 'court-packages': cases, collect: cases };
  for (const o of info.Officers) {
    const server = o.ID === 'demo-auditor' ? info.Auditor : info.Main, role = roleOf(o.ID), { page, context } = await signIn(o.ID, server);
    const names = await page.locator('nav a').evaluateAll((all) => all.map((a) => a.getAttribute('href').replace('#/', '')));
    words[role] = {};
    for (const name of names.filter((n) => n !== 'help')) {
      const good = async (where) => { await open(page, server, where); return (await read(page)).filter((w) => w.length > 2 && source.includes(`"${w}"`)); };
      const on = [...new Set(await good(name))], inside = new Set();
      for (const ref of more[name] || []) for (const w of await good(`${name}/${ref}`)) if (!on.includes(w)) inside.add(w);
      words[role][name] = { on, ...(inside.size && { inside: [...inside] }) };
    }
    await context.close();
    console.log(`words of ${role}: ${Object.values(words[role]).reduce((n, p) => n + p.on.length + (p.inside?.length || 0), 0)}`);
  }
  fs.writeFileSync(out, `${JSON.stringify(words, null, 1)}\n`);
}

async function helpOfTheAdmin(p) {
  if (!helpOut) return;
  await help(p, 'propose-user', { 1: field(p, 'User ID') });
  await open(p, info.Main, 'acting');
  await help(p, 'acting', { 1: button(p, 'Sign') });
  await open(p, info.Main, 'revocation-lists');
  await help(p, 'cancelled-certificates', { 1: p.locator('input[type="file"]') });
  await open(p, info.Main, 'roles');
  await help(p, 'roles', { 2: menu(p, 'Roles') });
  await open(p, info.Main, 'health');
  await help(p, 'health', { 3: menu(p, 'System health') });
  await open(p, info.Main, 'backups');
  await help(p, 'backups', { 4: menu(p, 'Backups') });
}

/** Pages that the walk itself does not need. The demo's own cases 901 and 902 are used. */
async function helpOfTheOthers() {
  const old = (n) => encodeURIComponent(`${n}/${year}`);
  const sa = await signIn('demo-admin');
  await card(sa.page, 'Propose a change').locator('select').first().selectOption('demo-analyst');
  await field(sa.page, 'Name').fill('Demo Analyst, new name');
  await sign(sa.page, sa.o, card(sa.page, 'Propose a change').getByRole('button', { name: 'Sign', exact: true }));
  await sa.context.close();

  const lm = await signIn('demo-manager');
  let p = lm.page;
  await open(p, info.Main, 'user-changes');
  await card(p, 'Waiting for your signature').getByText('Open', { exact: true }).click();
  await help(p, 'user-change', { 1: p.getByRole('button', { name: /Confirm/ }) });
  await open(p, info.Main, 'figures');
  await help(p, 'figures', { 1: p.getByLabel('Month', { exact: true }), 2: button(p, 'Print the monthly report') });
  await open(p, info.Main, `court-packages/${there}`);
  await help(p, 'court-package', { 1: menu(p, 'Court packages'), 2: p.getByText('Export draft', { exact: true }) });
  await open(p, info.Main, `custody/${there}`);
  await help(p, 'custody-lab_manager', { 1: p.getByRole('link', { name: 'Printed receipts' }) });
  await open(p, info.Main, `receipt/${there}`);
  await help(p, 'printed-receipts-lab_manager', { 2: button(p, 'Print this receipt') });
  await open(p, info.Main, `incoming/${old(901)}`);
  await field(p, 'Reason for rejection').fill('Made-up reason: the seizure list is missing');
  await sign(p, lm.o, card(p, 'Reject instead').getByRole('button', { name: 'Sign', exact: true }));
  await lm.context.close();

  const io = await signIn('demo-io');
  p = io.page;
  await help(p, 'reports-ready', { 1: p.getByRole('button', { name: /^Download/ }) });
  await open(p, info.Main, 'my-cases');
  await help(p, 'my-cases', { 1: p.getByRole('link', { name: /Correct and send again/ }) });
  await help(p, 'my-cases-correct', { 1: p.getByRole('link', { name: /Correct a record/ }) });
  await io.context.close();

  const tl = await signIn('demo-lead');
  await open(tl.page, info.Main, 'team');
  await help(tl.page, 'team', { 1: tl.page.getByRole('link', { name: /Change analyst/ }) });
  await tl.context.close();
}

async function helpOfTheAuditor(p) {
  await open(p, info.Auditor, 'maintenance');
  await help(p, 'maintenance', { 1: button(p, 'Sign with DSC') });
  await open(p, info.Auditor, 'time-comparison');
  await help(p, 'time-comparison', { 2: button(p, 'Sign with DSC and record') });
  await open(p, info.Auditor, 'alerts');
  const held = p.locator('tbody tr').filter({ hasText: `904/${year}` }).getByRole('link');
  await help(p, 'alerts', { 3: held });
  await held.first().click();
  await p.getByRole('link', { name: 'Open incident record' }).first().waitFor();
  await help(p, 'alert', { 2: p.getByRole('link', { name: 'Open incident record' }) });
  await p.getByRole('link', { name: 'Open incident record' }).first().click();
  await p.getByRole('button', { name: /Save/ }).first().waitFor();
  await help(p, 'incident', { 2: p.getByRole('button', { name: /Save/ }) });
}

async function walk() {
  let io, lm, tl, an;
  await step('sign-in of the Investigating Officer, Lab Manager, Team Lead and Analyst with their demo tokens', async () => {
    io = await signIn('demo-io');
    await shot(io.page, 'io-dashboard');
    await helpOfTheFrame(io);
    lm = await signIn('demo-manager');
    await shot(lm.page, 'manager-dashboard');
    await helpOfTheFrame(lm);
    tl = await signIn('demo-lead');
    await shot(tl.page, 'lead-dashboard');
    await helpOfTheFrame(tl);
    an = await signIn('demo-analyst');
    await shot(an.page, 'analyst-queue');
    await helpOfTheFrame(an);
  });
  await step('sign-in of the Super Admin, and the users page', async () => {
    const sa = await signIn('demo-admin');
    await shot(sa.page, 'admin-users');
    await helpOfTheFrame(sa);
    await helpOfTheAdmin(sa.page);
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
    await help(p, 'new-case', { 1: menu(p, 'New case'), 2: button(p, 'Attach request letter') });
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
    await help(p, 'new-item', { 3: button(p, 'Mobile phone / tablet') });
    await p.getByRole('button', { name: 'Save item' }).click();
    await p.getByRole('button', { name: 'Next: review and sign' }).click();
    await shot(p, 'intake-review-and-sign');
    await help(p, 'review-and-sign', { 4: button(p, 'Sign') });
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
    await help(p, 'acceptance', { 1: menu(p, 'Incoming cases'), 2: p.getByRole('group', { name: 'Are the seals intact?' }) });
    await help(p, 'acceptance-priority', { 3: p.getByRole('group', { name: 'Priority you approve' }) });
    await sign(p, lm.o);
  });

  await step('assignment by the Team Lead', async () => {
    tl = await again(tl);
    const p = tl.page;
    await open(p, info.Main, 'assign');
    const analyst = p.getByLabel(`Analyst for item A of case ${ref}`);
    await analyst.selectOption('demo-analyst');
    await shot(p, 'assignment');
    await help(p, 'assignment', { 1: analyst });
    await sign(p, tl.o);
  });

  await step('receipt of the item by the Analyst', async () => {
    an = await again(an);
    const p = an.page;
    await open(p, info.Main, `receive/${there}`);
    await p.getByLabel('Seal number on item A').fill(seal);
    await choose(p, 'Seal of item A', 'Intact');
    await shot(p, 'receipt-of-item');
    await help(p, 'receive-item', { 1: p.getByLabel('Seal number on item A'), 3: p.getByRole('group', { name: 'Seal of item A' }) });
    await sign(p, an.o);
    if (helpOut) {
      await open(p, info.Main, 'dashboard');
      await help(p, 'queue', { 1: p.getByRole('button', { name: /Reveal lock PIN/ }) });
    }
  });

  await step('examination: imaging and the signed report', async () => {
    const p = an.page;
    await open(p, info.Main, `examinations/${there}`);
    const image = `%PDF-1.4\nWALK image ${ref}\n`;
    await help(p, 'imaging', { 1: button(p, 'Read the image of item A') });
    await attach(p, 'Read the image of item A', 'image', image);
    await attach(p, 'Read the image of item A again, after verification', 'image', image);
    await shot(p, 'imaging');
    await sign(p, an.o);
    // The same page goes on to the report, with the words of the answer.
    await p.getByRole('button', { name: 'Attach the report of item A', exact: true }).waitFor();
    await p.getByText(/^Saved as block \d+\. Signed, awaiting Auditor/).waitFor();
    await shot(p, 'imaging-signed');
    await attach(p, 'Attach the report of item A', 'report');
    await attach(p, "Attach the tool's log for item A", 'tool-log');
    await field(p, 'Tool used').fill('DEMO tool');
    await field(p, 'Version of the tool').fill('1.0');
    await shot(p, 'report');
    await help(p, 'examination-report', { 2: button(p, 'Attach the report of item A') });
    await sign(p, an.o);
  });

  await step('technical review by the Team Lead', async () => {
    tl = await again(tl);
    await open(tl.page, info.Main, `technical-review/${there}`);
    await shot(tl.page, 'technical-review');
    await help(tl.page, 'technical-review', { 1: menu(tl.page, 'Technical review'), 2: button(tl.page, 'Sign') });
    await sign(tl.page, tl.o);
  });

  await step('final review and release by the Lab Manager', async () => {
    lm = await again(lm);
    await open(lm.page, info.Main, `final-review/${there}`);
    await shot(lm.page, 'final-review');
    await help(lm.page, 'final-review', { 1: menu(lm.page, 'Final review'), 2: button(lm.page, 'Sign') });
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
    await help(p, 're-sealing', { 2: field(p, 'New seal number') });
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
    await help(p, 'return', { 3: field(p, 'Seal number on item A') });

    await sign(p, io.o);
  });

  await step('custody history, printed receipts and court package of the closed case', async () => {
    const p = io.page;
    await open(p, info.Main, `custody/${there}`);
    await shot(p, 'custody-history');
    await help(p, 'custody-io', { 1: p.getByRole('link', { name: 'Printed receipts' }) });
    await open(p, info.Main, `receipt/${there}`);
    await shot(p, 'printed-receipts');
    await help(p, 'printed-receipts-io', { 2: button(p, 'Print this receipt') });
    await open(p, info.Main, `court-packages/${there}`);
    await shot(p, 'court-package');
  });

  if (helpOut) await step('the other pages that Help shows', helpOfTheOthers);

  await step("a seal number changed directly in the database, and the alert on the Auditor's pages", async () => {
    const password = fs.readFileSync(path.join(demo, 'main-database', 'superuser-password'), 'utf8');
    execFileSync('psql', ['-h', '127.0.0.1', '-p', '15432', '-U', 'postgres', '-d', 'cms', '-v', 'ON_ERROR_STOP=1', '-c',
      `UPDATE items SET seal_no = 'CHANGED' WHERE case_ref = '${ref}' AND mark = 'A'`],
    { env: { ...process.env, PGPASSWORD: password, PGSSLMODE: 'require' } });
    const au = await signIn('demo-auditor', info.Auditor);
    const p = au.page;
    await helpOfTheFrame(au, info.Auditor);
    await open(p, info.Auditor, 'checks');
    await shot(p, 'auditor-integrity-checks');
    await help(p, 'checks', { 2: button(p, 'Run check now') });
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
    await help(p, 'audit-log', { 4: p.getByRole('columnheader').first() });
    if (helpOut) await helpOfTheAuditor(p);
  });

  await step("the Lab Manager's page shows the case on hold", async () => {
    lm = await again(lm);
    await open(lm.page, info.Main, 'alerts');
    await shot(lm.page, 'manager-alerts-after-the-change');
    await help(lm.page, 'manager-alerts', { 1: menu(lm.page, 'Alerts') });
    await open(lm.page, info.Main, `custody/${there}`);
    await shot(lm.page, 'case-on-hold');
  });
}

(async () => {
  browser = await chromium.launch({ executablePath: process.env.CMS_BROWSER || undefined });
  const context = await browser.newContext({ deviceScaleFactor: 2 });
  desk = await context.newPage();
  await desk.goto(info.Desk);
  signer = await context.newPage();
  if (process.env.WORDS_OUT) return void (await collectWords(process.env.WORDS_OUT).finally(() => browser.close()));
  await shot(desk, 'demo-desk');
  if (helpOut) fs.mkdirSync(helpOut, { recursive: true });
  try {
    await walk();
    if (helpOut) fs.writeFileSync(path.join(helpOut, 'pictures.json'), `${JSON.stringify(helpPictures, null, 1)}\n`);
  } catch {
    process.exitCode = 1;
  } finally {
    await browser.close();
    fs.rmSync(files, { recursive: true, force: true });
    console.log(`pictures in ${shots}`);
  }
})();
