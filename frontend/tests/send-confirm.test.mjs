// What the pre-send confirmation (LST-48) says for an answer of the preflight API.
import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import {
  checkLines, fingerprint, skipMeta, skipNotice, mbText, offsetLabel, richParts, scheduleDisplay, sendConfirmModel, sendProgress, sizeMB, sizeSection, timeUntil, untilKey,
} from '../src/send-confirm.js';

const NOW = new Date('2026-11-19T12:00:00Z');
const trackingOk = {
  state: 'ok', view: 'manual', links: { total: 2, manual: 2, auto: 0, untracked: 0, untrackedUrls: [] },
};
const pf = (over = {}) => ({
  mode: 'start',
  name: 'C',
  recipients: 300,
  remaining: 300,
  sent: 0,
  toSend: 0,
  sendAt: null,
  asOf: '2026-11-19T05:37:00Z',
  lists: [{ id: 1, name: 'A', count: 280 }, { id: 2, name: 'B', count: 40 }],
  checks: [
    { key: 'from.placeholder', level: 'ok' },
    { key: 'unsubscribe.missing', level: 'ok' },
  ],
  tracking: trackingOk,
  ...over,
});
const model = (over, opts) => sendConfirmModel(pf(over), { now: NOW, tz: 'Asia/Seoul', ...opts });

test('delivery progress shows a minimum when earlier records may have been removed', () => {
  assert.deepEqual(sendProgress({ sent: 20, sentIsMinimum: true, toSend: 40 }), { sent: '≥20', total: 40 });
  assert.deepEqual(sendProgress({ sent: 30, toSend: 40 }), { sent: 30, total: 40 });
});

test('start: title and button carry the number, nothing is disabled', () => {
  const m = model();
  assert.equal(m.title.key, 'campaigns.sendConfirm.title.start');
  assert.deepEqual(m.title.params, { n: 300 });
  assert.equal(m.sub.key, 'campaigns.sendConfirm.sub.start');
  assert.equal(m.confirm.key, 'campaigns.sendConfirm.confirm.start');
  assert.equal(m.targetStatus, 'running');
  assert.equal(m.disabled, false);
  assert.equal(m.warnings, 0);
  assert.equal(m.when, null);
});

test('warnings rename the button and count in the subtitle, but do not disable it', () => {
  const m = model({
    checks: [{ key: 'from.placeholder', level: 'warn', params: { from: 'noreply@x' } }, { key: 'mail.headers', level: 'warn' }],
    tracking: { ...trackingOk, view: 'missing', links: { ...trackingOk.links, untracked: 3 } },
  });
  assert.equal(m.warnings, 4);
  assert.deepEqual(m.sub, { key: 'campaigns.sendConfirm.sub.warn', params: { n: 4 } });
  assert.equal(m.confirm.key, 'campaigns.sendConfirm.confirmAnyway.start');
  assert.equal(m.disabled, false);
});

test('schedule: the time with its zone, the time left, and the title in the zone', () => {
  const m = model({ mode: 'schedule', sendAt: '2026-11-20T00:00:00Z' });
  assert.equal(m.title.key, 'campaigns.sendConfirm.title.schedule');
  assert.equal(m.targetStatus, 'scheduled');
  assert.deepEqual(m.title.params, { n: 300, month: '11', day: '20', time: '09:00' });
  assert.equal(m.when.text, '2026-11-20 (금) 09:00');
  assert.equal(m.when.zone, 'Asia/Seoul');
  assert.equal(m.when.offset, 'UTC+9');
  assert.equal(m.confirm.key, 'campaigns.sendConfirm.confirm.schedule');
  assert.deepEqual(m.until, { days: 0, hours: 12, minutes: 0 });
  assert.equal(m.other, null, 'Korean time needs no second line');
});

test('schedule in another zone adds the Korean time of the same moment', () => {
  const m = model({ mode: 'schedule', sendAt: '2026-11-20T14:00:00Z' }, { tz: 'America/New_York' });
  assert.equal(m.when.text, '2026-11-20 (금) 09:00');
  assert.equal(m.when.offset, 'UTC-5');
  assert.equal(m.other.text, '2026-11-20 (금) 23:00');
  assert.equal(m.other.offset, 'UTC+9');
});

test('time zones: Asia/Seoul, UTC, America/Los_Angeles (with and without summer time), half hours', () => {
  const at = (iso, tz) => { const d = scheduleDisplay(iso, { tz }); return `${d.text} ${d.zone} ${d.offset}`; };
  assert.equal(at('2026-11-20T00:00:00Z', 'Asia/Seoul'), '2026-11-20 (금) 09:00 Asia/Seoul UTC+9');
  assert.equal(at('2026-11-20T00:00:00Z', 'UTC'), '2026-11-20 (금) 00:00 UTC UTC');
  assert.equal(at('2026-11-20T00:00:00Z', 'America/Los_Angeles'), '2026-11-19 (목) 16:00 America/Los_Angeles UTC-8');
  assert.equal(at('2026-07-01T00:00:00Z', 'America/Los_Angeles'), '2026-06-30 (화) 17:00 America/Los_Angeles UTC-7');
  assert.equal(at('2026-11-20T00:00:00Z', 'Asia/Kolkata'), '2026-11-20 (금) 05:30 Asia/Kolkata UTC+5:30');
  assert.equal(offsetLabel(0), 'UTC');
  assert.equal(offsetLabel(-210), 'UTC-3:30');
  // Midnight does not become 24:00.
  assert.equal(scheduleDisplay('2026-11-19T15:00:00Z', { tz: 'Asia/Seoul' }).time, '00:00');
});

test('time left: largest unit, nothing for a moment that has passed', () => {
  assert.equal(timeUntil('2026-11-19T11:59:00Z', NOW), null);
  assert.deepEqual(timeUntil('2026-11-20T13:30:00Z', NOW), { days: 1, hours: 1, minutes: 30 });
  assert.equal(untilKey({ days: 1, hours: 1, minutes: 30 }).key, 'campaigns.sendConfirm.until.days');
  assert.equal(untilKey({ days: 0, hours: 2, minutes: 5 }).key, 'campaigns.sendConfirm.until.hours');
  assert.equal(untilKey({ days: 0, hours: 0, minutes: 5 }).key, 'campaigns.sendConfirm.until.minutes');
});

test('resume: the number is who is left, not the whole', () => {
  const m = model({ mode: 'resume', remaining: 120, recipients: 300, sent: 180, toSend: 300 });
  assert.equal(m.count, 120);
  assert.deepEqual(m.title, { key: 'campaigns.sendConfirm.title.resume', params: { n: 120 } });
  assert.deepEqual(m.confirm.params, { n: 120 });
  assert.equal(m.confirm.key, 'campaigns.sendConfirm.confirm.resume');
});

test('resume with a send time: the time is shown, the title says when, a passed time does not', () => {
  const ahead = model({ mode: 'resume', remaining: 12, sendAt: '2026-11-20T00:00:00Z' });
  assert.equal(ahead.title.key, 'campaigns.sendConfirm.title.resumeAt');
  assert.deepEqual(ahead.title.params, { n: 12, month: '11', day: '20', time: '09:00' });
  assert.equal(ahead.sub.key, 'campaigns.sendConfirm.sub.resumeAt');
  assert.equal(ahead.when.text, '2026-11-20 (금) 09:00');
  assert.deepEqual(ahead.until, { days: 0, hours: 12, minutes: 0 });
  const passed = model({ mode: 'resume', remaining: 12, sendAt: '2026-11-19T10:00:00Z' });
  assert.equal(passed.title.key, 'campaigns.sendConfirm.title.resume');
  assert.equal(passed.until, null);
  assert.equal(model({ mode: 'resume', remaining: 12 }).when, null);
});

test('nobody: a regular campaign cannot be confirmed, the reason leads the checks', () => {
  const m = model({ recipients: 0, checks: [{ key: 'recipients.zero', level: 'block' }, { key: 'from.placeholder', level: 'ok' }] });
  assert.equal(m.disabled, true);
  assert.equal(m.title.key, 'campaigns.sendConfirm.title.zero');
  assert.equal(m.sub.key, 'campaigns.sendConfirm.sub.blocked');
  assert.deepEqual(m.checks.map((c) => `${c.level}:${c.name}`), ['block:recipients.zero'], 'the reason is the only line');
  assert.equal(m.zero, true);
});

test('a blocked window keeps the plain button text: there is nothing to go ahead anyway with', () => {
  const m = model({ recipients: 0, checks: [{ key: 'recipients.zero', level: 'block' }, { key: 'from.placeholder', level: 'warn' }] });
  assert.equal(m.disabled, true);
  assert.equal(m.confirm.key, 'campaigns.sendConfirm.confirm.start');
});

test('no list left: its own title', () => {
  const m = model({ recipients: 0, lists: [], checks: [{ key: 'lists.none', level: 'block' }] });
  assert.equal(m.disabled, true);
  assert.equal(m.title.key, 'campaigns.sendConfirm.title.noList');
});

test('an opt-in campaign or a resume with nobody only warns, with its own text', () => {
  let m = model({ recipients: 0, checks: [{ key: 'recipients.zero', level: 'warn' }] });
  assert.equal(m.disabled, false);
  assert.equal(m.checks.find((c) => c.name === 'recipients.zero').key, 'campaigns.sendConfirm.check.recipients.zero.optin');
  m = model({ mode: 'resume', remaining: 0, checks: [{ key: 'recipients.zero', level: 'warn' }] });
  assert.equal(m.disabled, false);
  assert.equal(m.checks.find((c) => c.name === 'recipients.zero').key, 'campaigns.sendConfirm.check.recipients.zero.resume');
});

test('check lines: blocking first, warnings, then the passed ones; server order kept within a level', () => {
  const lines = checkLines(pf({
    checks: [
      { key: 'from.placeholder', level: 'ok' },
      { key: 'schedule.past', level: 'warn' },
      { key: 'recipients.zero', level: 'block' },
      { key: 'mail.headers', level: 'warn' },
      { key: 'unsubscribe.missing', level: 'ok' },
    ],
    tracking: { ...trackingOk, state: 'off' },
  }));
  assert.deepEqual(lines.map((l) => `${l.level}:${l.name}`), [
    'block:recipients.zero',
    'warn:schedule.past', 'warn:mail.headers', 'warn:tracking',
    'ok:from.placeholder', 'ok:unsubscribe.missing',
  ]);
  // The tracking text is the one of the tracking check (LST-44).
  assert.equal(lines.find((l) => l.name === 'tracking').key, 'campaigns.tracking.confirm.off');
});

test('tracking: ok adds a passed line, a missing pixel and untracked links are two warnings, a failed check warns', () => {
  assert.equal(checkLines(pf()).find((l) => l.name === 'tracking').key, 'campaigns.sendConfirm.check.tracking.ok');
  const two = checkLines(pf({ tracking: { ...trackingOk, state: 'warn', view: 'missing', links: { ...trackingOk.links, untracked: 3 } } })).filter((l) => l.name === 'tracking');
  assert.deepEqual(two.map((l) => l.key), ['campaigns.tracking.confirm.viewMissing', 'campaigns.tracking.confirm.untracked']);
  assert.deepEqual(two[1].params, { n: 3 });
  // What is not tracked is not said to be: plain text has no views, no links no clicks.
  const track = (over) => checkLines(pf({ tracking: { ...trackingOk, ...over } })).filter((l) => l.name === 'tracking').map((l) => `${l.level}:${l.key.split('.').pop()}`);
  assert.deepEqual(track({ view: 'unsupported', links: { ...trackingOk.links, total: 0 } }), ['info:viewUnsupported']);
  assert.deepEqual(track({ view: 'unsupported', links: { ...trackingOk.links, total: 2, manual: 2 } }), ['ok:clickOnly', 'info:viewUnsupported']);
  assert.deepEqual(track({ view: 'manual', links: { ...trackingOk.links, total: 0 } }), ['ok:viewOnly']);
  assert.deepEqual(track({ view: 'auto' }), ['ok:ok']);
  assert.deepEqual(track({ view: 'n/a', applicable: false }), ['info:notApplicable']);
  assert.deepEqual(track({ state: 'off', view: 'off' }), ['warn:off']);
  const failed = checkLines(pf({ tracking: null, trackingError: 'boom' })).find((l) => l.name === 'tracking');
  assert.equal(failed.level, 'warn');
  assert.equal(failed.key, 'campaigns.sendConfirm.check.tracking.failed');
});

test('the recent rule line is information that says who is left out; the unsubscribe line carries the tag', () => {
  const line = (mode, params) => checkLines(pf({ mode, checks: [{ key: 'recent.applied', level: 'info', params }] })).find((l) => l.name === 'recent.applied');
  const a = line('start', { days: 14, scope: 'all', excluded: 42, held: 0, fresh: 0 });
  assert.equal(a.key, 'campaigns.sendConfirm.check.recent.applied.all');
  assert.equal(a.level, 'info');
  assert.equal(line('start', { days: 14, scope: 'team', excluded: 3 }).key, 'campaigns.sendConfirm.check.recent.applied.team');
  assert.equal(line('start', { days: 14, scope: 'campaigns', excluded: 3 }).key, 'campaigns.sendConfirm.check.recent.applied.campaigns');
  assert.equal(line('start', { days: 14, scope: 'all', excluded: 0 }).key, 'campaigns.sendConfirm.check.recent.applied.none');
  // Resuming: who was left out already, who is newly caught, both, or none.
  assert.equal(line('resume', { days: 7, excluded: 12, held: 12, fresh: 0 }).key, 'campaigns.sendConfirm.check.recent.applied.resumeHeld');
  assert.equal(line('resume', { days: 7, excluded: 12, held: 0, fresh: 12 }).key, 'campaigns.sendConfirm.check.recent.applied.resumeFresh');
  assert.equal(line('resume', { days: 7, excluded: 15, held: 12, fresh: 3 }).key, 'campaigns.sendConfirm.check.recent.applied.resumeBoth');
  assert.equal(line('resume', { days: 7, excluded: 0, held: 0, fresh: 0 }).key, 'campaigns.sendConfirm.check.recent.applied.resumeNone');
  assert.equal(line('start', { days: 14, scope: 'all', excluded: 9, held: 9, fresh: 0 }).key, 'campaigns.sendConfirm.check.recent.applied.resumeHeld');
  assert.equal(line('start', { days: 14, scope: 'all', excluded: 10, held: 9, fresh: 1 }).key, 'campaigns.sendConfirm.check.recent.applied.resumeBoth');
  assert.equal(line('scheduled', { excluded: 2, held: 2, scope: '' }).key, 'campaigns.sendConfirm.check.recent.applied.resumeHeld');
  assert.equal(checkLines(pf({ mode: 'scheduled', resumed: true, checks: [{ key: 'recent.applied', level: 'info', params: { excluded: 2, held: 2, scope: '' } }] }))
    .find((l) => l.name === 'recent.applied').key,
    'campaigns.sendConfirm.check.recent.applied.resumeHeld');
  assert.equal(line('scheduled', { excluded: 2, held: 0, scope: '' }).key, 'campaigns.sendConfirm.check.recent.applied.scopeUnavailable');
  const c = checkLines(pf({ checks: [{ key: 'unsubscribe.missing', level: 'warn' }] }))[0];
  assert.equal(c.params.tag, '{{ UnsubscribeURL }}');
});

test('all-held and mixed recent exclusions keep their own blocking reason', () => {
  for (const [key, params] of [
    ['recent.heldAll', { held: 12 }],
    ['recent.mixedAll', { fresh: 4, held: 8 }],
  ]) {
    const m = model({ willSend: 0, checks: [{ key, level: 'block', params }] });
    const line = m.checks.find((item) => item.name === key);
    assert.equal(line.level, 'block');
    assert.equal(line.key, `campaigns.sendConfirm.check.${key}.block`);
    assert.deepEqual(line.params, params);
    assert.equal(m.disabled, true);
    assert.equal(m.confirm.key, 'campaigns.sendConfirm.confirm.blocked');
  }
});

test('a rule that leaves out everybody blocks, keeps the other lines and says the button cannot send (LST-65)', () => {
  const m = model({
    recipients: 40, willSend: 0,
    recent: { enabled: true, days: 14, scope: 'all', excluded: 40, held: 0 },
    checks: [
      { key: 'recent.all', level: 'block', params: { days: 14 } },
      { key: 'from.placeholder', level: 'ok' },
    ],
  });
  assert.equal(m.disabled, true);
  assert.equal(m.title.key, 'campaigns.sendConfirm.title.zero');
  assert.equal(m.confirm.key, 'campaigns.sendConfirm.confirm.blocked');
  assert.deepEqual(m.checks.map((c) => c.name), ['recent.all', 'from.placeholder', 'tracking']);
  assert.equal(m.recent.excluded, 40);
});

test('the count is what goes out: the recipients less the ones the rule leaves out', () => {
  const m = model({ recipients: 40, willSend: 28, recent: { enabled: true, days: 14, scope: 'all', excluded: 12, held: 0 } });
  assert.equal(m.count, 28);
  assert.equal(m.title.params.n, 28);
  assert.equal(m.recent.excluded, 12);
});

test('rich parts: bold and code marks', () => {
  assert.deepEqual(richParts('a **b** c `d`'), [
    { text: 'a ' }, { text: 'b', bold: true }, { text: ' c ' }, { text: 'd', code: true },
  ]);
  assert.deepEqual(richParts('plain'), [{ text: 'plain' }]);
});

test('every i18n key the window can use exists in Korean and English, with the same parameters', () => {
  const read = (l) => JSON.parse(fs.readFileSync(new URL(`../../i18n/${l}.json`, import.meta.url), 'utf8'));
  const ko = read('ko');
  const en = read('en');
  const keys = Object.keys(ko).filter((k) => k.startsWith('campaigns.sendConfirm.'));
  assert.ok(keys.length > 40);
  const params = (s) => [...s.matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort().join(',');
  keys.forEach((k) => {
    assert.ok(en[k], `${k} is missing in English`);
    assert.equal(params(en[k]), params(ko[k]), `${k}: parameters differ`);
  });
  // Every check the server can send, at every level it can send it.
  const combos = [
    ['from.placeholder', 'ok'], ['from.placeholder', 'warn'], ['lists.none', 'block'], ['lists.none', 'warn'],
    ['recipients.zero', 'block'], ['recipients.zero', 'warn'], ['schedule.past', 'warn'], ['unsubscribe.missing', 'ok'],
    ['unsubscribe.missing', 'warn'], ['mail.headers', 'warn'],
  ];
  combos.forEach(([key, level]) => {
    ['start', 'resume'].forEach((mode) => {
      const line = checkLines(pf({ mode, checks: [{ key, level, params: { days: 7, excluded: 1 } }] }))[0];
      assert.ok(ko[line.key] && en[line.key], `${key}.${level} (${mode}) has no text: ${line.key}`);
    });
  });
  // The keys the model returns.
  const used = new Set();
  const take = (i) => used.add(i.key);
  [
    pf({ mode: 'resume', checks: [{ key: 'recent.applied', level: 'info', params: { days: 7, held: 1, fresh: 0 } }, { key: 'recent.applied', level: 'info', params: { days: 7, held: 0, fresh: 2 } }, { key: 'recent.applied', level: 'info', params: { days: 7, held: 1, fresh: 2 } }, { key: 'recent.applied', level: 'info', params: { days: 7 } }] }),
    pf({ checks: [{ key: 'recent.all', level: 'block', params: { days: 7 } }], recipients: 3, willSend: 0 }),
    pf(), pf({ mode: 'schedule', sendAt: '2026-11-20T00:00:00Z' }), pf({ mode: 'resume' }),
    pf({ recipients: 0, checks: [{ key: 'recipients.zero', level: 'block' }, { key: 'lists.none', level: 'block' }] }),
    pf({ checks: [{ key: 'from.placeholder', level: 'warn' }, { key: 'from.placeholder', level: 'ok' }, { key: 'schedule.past', level: 'warn' }, { key: 'unsubscribe.missing', level: 'warn' }, { key: 'unsubscribe.missing', level: 'ok' }, { key: 'recent.applied', level: 'info', params: { days: 7, scope: 'all', excluded: 1 } }, { key: 'recent.applied', level: 'info', params: { days: 7, scope: 'team', excluded: 1 } }, { key: 'recent.applied', level: 'info', params: { days: 7, scope: 'campaigns', excluded: 1 } }, { key: 'recent.applied', level: 'info', params: { days: 7, excluded: 0 } }, { key: 'recent.all', level: 'block', params: { days: 7 } }, { key: 'recipients.zero', level: 'warn' }], tracking: null }),
  ].forEach((p) => {
    const m = sendConfirmModel(p, { now: NOW, tz: 'UTC' });
    [m.title, m.sub, m.confirm].forEach(take);
    m.checks.forEach(take);
  });
  used.forEach((k) => assert.ok(ko[k] && en[k], `${k} is not in the language files`));
});

test('a refused From blocks but keeps every other line: the rest is to be fixed too (LST-48 review)', () => {
  const m = model({
    recipients: 11,
    checks: [
      { key: 'unsubscribe.missing', level: 'warn' },
      { key: 'recent.applied', level: 'info', params: { days: 14, scope: 'all', excluded: 2 } },
      { key: 'from.refused', level: 'block', params: { message: 'x' } },
      { key: 'from.placeholder', level: 'warn' },
    ],
  });
  assert.equal(m.disabled, true);
  assert.equal(m.title.key, 'campaigns.sendConfirm.title.fromRefused');
  assert.deepEqual(m.checks.map((c) => `${c.level}:${c.name}`).slice(0, 1), ['block:from.refused'], 'the blocking line first');
  for (const name of ['unsubscribe.missing', 'recent.applied', 'from.placeholder']) {
    assert.ok(m.checks.some((c) => c.name === name), `${name} is kept`);
  }
});

// LST-67: a campaign that is already scheduled, read again after it was saved.
test('scheduled: the title says it is scheduled, with the time in its zone', () => {
  const m = model({ mode: 'scheduled', sendAt: '2026-11-20T00:00:00Z' });
  assert.equal(m.title.key, 'campaigns.sendConfirm.title.scheduled');
  assert.deepEqual(m.title.params, { n: 300, month: '11', day: '20', time: '09:00' });
  assert.equal(m.when.text, '2026-11-20 (금) 09:00');
  assert.equal(m.sub.key, 'campaigns.sendConfirm.sub.scheduled');
});

test('scheduled: warnings count in the subtitle and the one way on is keeping the schedule', () => {
  const m = model({
    mode: 'scheduled',
    sendAt: '2026-11-20T00:00:00Z',
    checks: [{ key: 'unsubscribe.missing', level: 'warn' }, { key: 'from.placeholder', level: 'ok' }],
    tracking: { ...trackingOk, view: 'missing' },
  });
  assert.equal(m.warnings, 2);
  assert.deepEqual(m.sub, { key: 'campaigns.sendConfirm.sub.scheduledWarn', params: { n: 2 } });
  assert.equal(m.confirm.key, 'campaigns.sendConfirm.review.keep');
  assert.equal(m.targetStatus, null);
  assert.equal(m.disabled, false);
});

test('scheduled: all passed is no warning and no block, so the page says it in one line', () => {
  const m = model({ mode: 'scheduled', sendAt: '2026-11-20T00:00:00Z' });
  assert.equal(m.warnings, 0);
  assert.equal(m.blocked, false);
});

test('scheduled: a campaign that would reach nobody is still named, and nothing is disabled', () => {
  const m = model({
    mode: 'scheduled', sendAt: '2026-11-20T00:00:00Z', recipients: 0, checks: [{ key: 'recipients.zero', level: 'block' }],
  });
  assert.equal(m.title.key, 'campaigns.sendConfirm.title.zero');
  assert.equal(m.blocked, true);
  assert.equal(m.disabled, false);
});

test('scheduled: the new texts exist in the Korean and English files', () => {
  for (const lang of ['ko', 'en']) {
    const t = JSON.parse(fs.readFileSync(new URL(`../../i18n/${lang}.json`, import.meta.url)));
    ['title.scheduled', 'sub.scheduled', 'sub.scheduledWarn', 'review.keep', 'review.unschedule', 'review.loadFailed']
      .forEach((k) => assert.ok(t[`campaigns.sendConfirm.${k}`], `${lang} ${k}`));
    ['recheck.noLists', 'recheck.zero', 'recheck.passed'].forEach((k) => assert.ok(t[`campaigns.${k}`], `${lang} ${k}`));
  }
});

test('scheduled: shows when the recent exclusion leaves nobody and can undo the schedule', () => {
  const m = model({
    mode: 'scheduled', sendAt: '2026-11-20T00:00:00Z', recipients: 3, willSend: 0,
    recent: { enabled: true, days: 14, scope: 'all', excluded: 3 },
    checks: [{ key: 'recent.all', level: 'block', params: { days: 14 } }],
  });
  assert.equal(m.count, 0);
  assert.equal(m.blocked, true);
  assert.equal(m.zero, false);
  assert.equal(m.recent.excluded, 3);
  assert.equal(m.title.key, 'campaigns.sendConfirm.title.zero');
  assert.equal(m.confirm.key, 'campaigns.sendConfirm.review.keep');
  assert.equal(m.targetStatus, null);
});

// LST-67 review: a campaign paused and scheduled again goes on after its checkpoint, so its people
// are the ones left.
test('scheduled and sent from before: the title counts the people left, not all that are eligible', () => {
  const m = model({
    mode: 'scheduled', resumed: true, sendAt: '2026-11-20T00:00:00Z', recipients: 40, remaining: 20,
  });
  assert.equal(m.count, 20);
  assert.deepEqual(m.title.params, { n: 20, month: '11', day: '20', time: '09:00' });
  const none = model({
    mode: 'scheduled', resumed: true, sendAt: '2026-11-20T00:00:00Z', recipients: 40, remaining: 0, checks: [{ key: 'recipients.zero', level: 'block' }],
  });
  assert.equal(none.zero, true);
  assert.equal(none.blocked, true);
});

test('an unscheduled started campaign uses only remaining recipients for an immediate start', () => {
  const m = model({ mode: 'start', resumed: true, recipients: 12, remaining: 0, willSend: 1,
    recent: { enabled: true, days: 14, scope: 'all', excluded: 11, held: 11 },
    checks: [{ key: 'recipients.zero', level: 'block' }] });
  assert.equal(m.count, 0);
  assert.equal(m.title.key, 'campaigns.sendConfirm.title.zero');
  assert.equal(m.blocked, true);
  assert.equal(m.recent.excluded, 11);
  assert.equal(m.zero, false, 'the summary remains visible when the recent rule accounts for the zero');
});


// LST-123: a campaign that the Cairn sender sends is not started here. The window says why with its
// own title and the one line; no count, no warnings, no "nobody to send to".
test('Cairn: its own title and line, the button off, no zero or warnings', () => {
  for (const mode of ['start', 'resume', 'schedule']) {
    const m = model({
      mode,
      sendAt: mode === 'schedule' ? '2026-11-20T00:00:00Z' : null,
      recipients: 0,
      remaining: 0,
      checks: [{ key: 'cairn.sending', level: 'block' }],
      tracking: { ...trackingOk, view: 'missing' },
    });
    assert.equal(m.title.key, 'campaigns.sendConfirm.title.cairn', mode);
    assert.equal(m.sub.key, 'campaigns.sendConfirm.sub.blocked', mode);
    assert.equal(m.confirm.key, 'campaigns.sendConfirm.confirm.blocked', mode);
    assert.equal(m.disabled, true, mode);
    assert.equal(m.cairn, true, mode);
    assert.equal(m.zero, false, mode);
    assert.equal(m.warnings, 0, mode);
    assert.deepEqual(m.checks.map((c) => c.key), ['campaigns.sendConfirm.check.cairn.sending.block'], mode);
  }
  // Every key the window uses is in both languages.
  for (const lang of ['ko', 'en']) {
    const dict = JSON.parse(fs.readFileSync(new URL(`../../i18n/${lang}.json`, import.meta.url), 'utf8'));
    for (const k of ['campaigns.sendConfirm.title.cairn', 'campaigns.sendConfirm.check.cairn.sending.block', 'campaigns.cairn.blocked']) {
      assert.ok(dict[k], `${lang} ${k}`);
    }
  }
});

test('Cairn: a campaign without the tag reads as before', () => {
  const m = model({ checks: [{ key: 'from.placeholder', level: 'ok' }] });
  assert.equal(m.cairn, false);
  assert.equal(m.title.key, 'campaigns.sendConfirm.title.start');
});

// LST-126: the size of the mail with its files.
const sizeOver = { key: 'size.exceeded', level: 'block', params: { size: '40.2MB', limit: '38.0MB' } };
const readLang = (l) => JSON.parse(fs.readFileSync(new URL(`../../i18n/${l}.json`, import.meta.url), 'utf8'));

test('size: a mail over the limit blocks the window with the text the API refuses with', () => {
  const m = model({ checks: [{ key: 'from.placeholder', level: 'ok' }, sizeOver], currentSize: { applies: true, estimatedBytes: 40231596, limitBytes: 38000000, exceeded: true } });
  assert.equal(m.blocked, true);
  assert.equal(m.disabled, true);
  assert.equal(m.title.key, 'campaigns.sendConfirm.title.size');
  assert.equal(m.checks[0].key, 'campaigns.size.exceeded');
  assert.deepEqual(m.checks[0].params, { size: '40.2MB', limit: '38.0MB' });
  // The resume window of the list and of the editor read the same answer.
  const r = model({ mode: 'resume', checks: [sizeOver] });
  assert.equal(r.title.key, 'campaigns.sendConfirm.title.size');
  assert.equal(r.disabled, true);
  // Nobody to send to stays the reason in the title.
  assert.equal(model({ checks: [sizeOver, { key: 'recipients.zero', level: 'block' }] }).title.key, 'campaigns.sendConfirm.title.zero');
  // A From the send refuses is said first.
  assert.equal(model({ checks: [sizeOver, { key: 'from.refused', level: 'block', params: { message: 'x' } }] }).title.key,
    'campaigns.sendConfirm.title.fromRefused');
});

test('size: a size that could not be checked blocks, with the text the start refuses with', () => {
  const m = model({ sizeError: 'x', checks: [{ key: 'size.failed', level: 'block', params: { error: 'no file' } }] });
  const line = m.checks.find((c) => c.name === 'size.failed');
  assert.equal(line.level, 'block');
  assert.equal(line.key, 'campaigns.size.failed');
  assert.deepEqual(line.params, { error: 'no file' });
  assert.equal(m.disabled, true);
  assert.equal(m.checks.some((c) => c.name === 'size.unknown'), false);
});

test('size: a past block is shown apart from the size now', () => {
  assert.equal(model().size, null);
  const last = {
    blockedAt: '2026-12-16T01:00:00Z', phase: 'after_personalization', estimatedBytes: 40231596, limitBytes: 38000000, message: 'M',
  };
  const ok = sizeSection({ lastSizeBlock: last, currentSize: { applies: true, estimatedBytes: 33526330, limitBytes: 38000000, exceeded: false } });
  assert.deepEqual(ok, {
    last: { blockedAt: last.blockedAt, phaseKey: 'campaigns.size.phase.after_personalization', message: 'M' },
    now: 'ok',
    current: { size: 33526330, limit: 38000000 },
  });
  assert.equal(sizeSection({ lastSizeBlock: last, currentSize: { applies: true, estimatedBytes: 1, limitBytes: 0, exceeded: true } }).now, 'exceeded');
  assert.equal(sizeSection({ lastSizeBlock: last, currentSize: null }).now, 'unknown');
  // The past block does not block: only the check of now does.
  const m = model({ mode: 'resume', lastSizeBlock: last, currentSize: { applies: true, estimatedBytes: 33526330, limitBytes: 38000000, exceeded: false } });
  assert.equal(m.blocked, false);
  assert.equal(m.size.now, 'ok');
});

test('size: the texts exist in Korean and English with the same parameters', () => {
  const ko = readLang('ko');
  const en = readLang('en');
  const params = (s) => [...s.matchAll(/\{(\w+)\}/g)].map((x) => x[1]).sort().join(',');
  Object.keys(ko).filter((k) => k.startsWith('campaigns.size.')).concat(['campaigns.sendConfirm.title.size']).forEach((k) => {
    assert.ok(ko[k] && en[k], k);
    assert.equal(params(ko[k]), params(en[k]), k);
  });
  ['before_send', 'after_personalization'].forEach((p) => assert.ok(ko[`campaigns.size.phase.${p}`], p));
  assert.equal(ko['campaigns.size.exceeded'], '첨부를 포함한 예상 메일 크기가 {size}로 한도 {limit}를 넘습니다. 첨부를 줄여 주세요.');
});

test('size: MB with one decimal, as the server writes it; over never reads as equal', () => {
  const cases = [
    [53648934, 38000000, '53.6MB', '38.0MB'], [40231596, 38000000, '40.2MB', '38.0MB'], [33526330, 38000000, '33.5MB', '38.0MB'],
    [38000000, 38000000, '38.0MB', '38.0MB'], [37960000, 38000000, '38.0MB', '38.0MB'], [38040000, 38000000, '38.04MB', '38.00MB'],
    [38000001, 38000000, '38.000001MB', '38.000000MB'], [38050000, 38000000, '38.1MB', '38.0MB'], [49999, 100000, '0.0MB', '0.1MB'],
    [1234567890, 38000000, '1,234.6MB', '38.0MB'],
  ];
  cases.forEach(([s, l, ws, wl]) => assert.deepEqual(sizeMB(s, l), { size: ws, limit: wl }, `${s} ${l}`));
  assert.equal(mbText(26826964), '26.8MB');
});

// LST-127: the new lines write their numbers with separators, the attributes by name, and the
// quota lines are compared only by whether they fit.
const KO = JSON.parse(fs.readFileSync(new URL('../../i18n/ko.json', import.meta.url)));
const koT = (key, params = {}) => (KO[key] || key).replace(/\{(\w+)\}/g, (m, k) => (k in params ? String(params[k]) : m));
const koTr = { t: koT, te: (key) => key in KO };
const lineOf = (checks, opts = {}) => checkLines({ ...pf({ checks }), ...opts }, koTr)
  .filter((l) => l.name !== 'tracking');

test('LST-127 empty attributes: counted names with labels, five at most, then "more"', () => {
  const [l] = lineOf([{
    key: 'attribs.missing',
    level: 'warn',
    params: {
      n: 1340,
      more: 0,
      items: [{ key: 'company', n: 1204 }, { key: 'follower', n: 136 }, { key: 'nick', n: 0 }],
    },
  }]);
  assert.equal(l.key, 'campaigns.sendConfirm.check.attribs.missing.warn');
  assert.equal(l.params.n, '1,340');
  assert.equal(l.params.keys, '`company`(회사) 1,204명 · `follower`(팔로워 수) 136명');
  const items = Array.from({ length: 7 }, (_, i) => ({ key: `k${i}`, n: 1 }));
  const [m] = lineOf([{ key: 'attribs.missing', level: 'warn', params: { n: 7, more: 3, items } }]);
  assert.equal(m.params.keys, '`k0` 1명 · `k1` 1명 · `k2` 1명 · `k3` 1명 · `k4` 1명 · 외 5개');
  const [ok] = lineOf([{ key: 'attribs.missing', level: 'ok', params: { items: [{ key: 'company', guarded: true }, { key: 'a.b', n: 0 }] } }]);
  assert.equal(ok.params.keys, '`company`(회사) — 기본값 있음 · `a.b`');
});

test('LST-127 no value, render skip, skips and window lines', () => {
  const by = (ls) => Object.fromEntries(ls.map((l) => [l.name, l]));
  const {
    'subject.novalue': a, 'render.skip': b, 'skips.recorded': c, 'window.limit': d, 'quota.over': e,
  } = by(lineOf([
    { key: 'subject.novalue', level: 'warn', params: { key: '', sample: '<no value> 님' } },
    { key: 'render.skip', level: 'warn', params: { where: '본문 1행', func: 'gt', key: 'follower', k: 10, n: 1 } },
    { key: 'skips.recorded', level: 'info', params: { n: 1212, render: 1000, send: 212, minimum: true } },
    { key: 'window.limit', level: 'info', params: { n: 20000, seconds: 5400 } },
    { key: 'quota.over', level: 'warn', params: { used: 86410, mails: 18240, total: 104650, limit: 100000, over: 4650, max: 0 } },
  ], { mode: 'resume' }));
  assert.equal(a.key, 'campaigns.sendConfirm.check.subject.novalueAny.warn');
  assert.equal(b.key, 'campaigns.sendConfirm.check.render.skip.warn');
  assert.equal(koT(b.key, b.params).includes('표본 10명 중 1명'), true);
  assert.equal(e.key, 'campaigns.sendConfirm.check.quota.overNoPause.warn');
  assert.equal(e.params.total, '104,650');
  assert.equal(c.key, 'campaigns.sendConfirm.check.skips.recordedMinimum.info');
  assert.equal(c.params.parts, '본문 오류 1,000명, 메일 서버 거절 212명');
  assert.equal(d.params.duration, '1시간 30분');
  assert.equal(d.params.n, '20,000');
});

test('LST-127 every quota line writes its numbers with separators', () => {
  const lines = lineOf([
    { key: 'quota.ok', level: 'ok', params: { used: 41206, mails: 2310, others: 6120, total: 49636, limit: 100000 } },
    { key: 'quota.overWithOthers', level: 'warn', params: { used: 61000, mails: 18240, k: 2, cairn: 1, others: 24000, total: 103240, limit: 100000, over: 3240 } },
    { key: 'quota.scheduled', level: 'warn', params: { used: 78586, mails: 18240, k: 2, scheduled: 36480, total: 133306, limit: 100000, over: 33306, left: 0 } },
    { key: 'quota.unknown', level: 'info', params: { used: 2005, mails: 2310, total: 4315 } },
    { key: 'quota.over', level: 'warn', params: { used: 87846, mails: 18240, total: 106086, limit: 100000, over: 6086, max: 1000 } },
  ], {});
  assert.equal(lines.length, 5);
  for (const l of lines) {
    const text = koT(l.key, l.params);
    assert.equal(/\d{4,}/.test(text), false, `${l.name}: ${text}`);
  }
  const by = Object.fromEntries(lines.map((l) => [l.name, l]));
  assert.equal(koT(by['quota.ok'].key, by['quota.ok'].params).includes('41,206통 + 이번 2,310통'), true);
  assert.equal(by['quota.scheduled'].params.total, '133,306');
  assert.equal(by['quota.unknown'].params.total, '4,315');
});

test('LST-127 the quota lines count as one when only the numbers moved', () => {
  const read = (used, level = 'ok') => pf({
    checks: [{ key: 'quota.ok', level, params: { used, mails: 10, others: 0, total: used + 10, limit: 100 } },
      { key: 'window.limit', level: 'info', params: { n: used, seconds: 60 } }],
  });
  assert.equal(fingerprint(read(1)), fingerprint(read(50)));
  assert.notEqual(fingerprint(read(1)), fingerprint(read(1, 'warn')));
  const attr = (n) => pf({ checks: [{ key: 'attribs.missing', level: 'warn', params: { n, items: [] } }] });
  assert.notEqual(fingerprint(attr(1)), fingerprint(attr(2)));
});

test('LST-127 the line under the notice title: so far, and the last record today as 오늘 HH:mm', () => {
  const now = new Date(2026, 11, 22, 19, 30);
  assert.equal(skipMeta(true, new Date(2026, 11, 22, 13, 20), now, koT), '· 지금까지 확정된 수 · 마지막 기록 오늘 13:20');
  assert.equal(skipMeta(false, new Date(2026, 11, 21, 9, 5), now, koT), '· 마지막 기록 12-21 09:05');
  assert.equal(skipMeta(false, new Date(2025, 0, 2, 9, 5), now, koT), '· 마지막 기록 2025-01-02 09:05');
  assert.equal(skipMeta(true, null, now, koT), '· 지금까지 확정된 수');
  assert.equal(skipMeta(false, null, now, koT), '');
});

test('LST-127 the campaign page notice', () => {
  const s = {
    total: 340,
    render: 136,
    send: 204,
    minimum: false,
    lastAt: '2026-12-18T07:42:00Z',
    reasons: [
      { kind: 'render', part: 'body', line: 1, func: 'gt', n: 136 },
      { kind: 'send', code: 454, text: 'Daily message quota exceeded', n: 200 },
      { kind: 'send', other: true, n: 4 },
    ],
  };
  const n = skipNotice(s, 'finished', koT);
  assert.equal(n.title, '발송 중 빠진 사람 340명');
  assert.equal(n.sofar, false);
  assert.deepEqual(n.rows, [
    { label: '본문 오류 136명', text: '`gt` 호출 오류 (본문 1행)' },
    { label: '메일 서버 거절 200명', text: '454 Daily message quota exceeded' },
    { label: '그 밖의 메일 서버 거절 4명', text: '' },
  ]);
  const p = skipNotice({ ...s, minimum: true }, 'paused', koT);
  assert.equal(p.title, '발송 중 빠진 사람 340명 이상');
  assert.equal(p.sofar, true);
  assert.equal(p.help, KO['campaigns.sendSkips.helpRunning'] + ' ' + KO['campaigns.sendSkips.helpMinimum']);
  assert.equal(skipNotice({ total: 0 }, 'finished', koT), null);
  assert.equal(skipNotice(null, 'finished', koT), null);
  const h = skipNotice({ total: 1, reasons: [{ kind: 'render', part: 'header', header: 'X-Tag', n: 1 }] }, 'finished', koT);
  assert.equal(h.rows[0].text, 'X-Tag 헤더 오류');
});
