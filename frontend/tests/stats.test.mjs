import test from 'node:test';
import assert from 'node:assert/strict';
import {
  aggregate, change, changeText, classify, formatKST, groupBy, lengthBandOf, listGroups, medianOf,
  overlapRows, recipientRows, teamMedian, teamRows, weekdayOf, clickRate, bounceOver, complaintOver, campaignSummary, followupPairs, NO_TEAM_KEY,
  sparkBars, SPARK_MAX, flowGroup, flowFigures, flowDays, linksAsBars,
} from '../src/stats.js';
import { readFileSync } from 'node:fs';
import { DEFINITIONS, MIN, FLOW, helpParts } from '../src/stats-definitions.js';

const en = JSON.parse(readFileSync(new URL('../../i18n/en.json', import.meta.url)));
const t = (key, params = {}) => (en[key] || key).replace(/\{(\w+)\}/g, (_, k) => params[k]);

const NOW = new Date('2026-11-25T00:05:00Z'); // 09:05 KST on a Wednesday
const day = (n) => new Date(NOW.getTime() - n * 86400000).toISOString();
let id = 0;
const camp = (o = {}) => ({
  id: (id += 1),
  name: `c${id}`,
  subject: 'subject',
  status: 'finished',
  startedAt: day(10),
  sent: 1000,
  viewers: 400,
  clickers: 80,
  hard: 10,
  soft: 10,
  complaint: 0,
  ledgerRows: 1000,
  overlap30: 0,
  trackingOff: false,
  teamTags: ['팀:가'],
  own: true,
  lists: [{ id: 1, name: 'L1' }],
  listsN: 1,
  ...o,
});

test('a campaign counts in the rates only when finished, tracked and three days old', () => {
  assert.equal(classify(camp(), NOW).rateOk, true);
  const young = classify(camp({ startedAt: day(1) }), NOW);
  assert.equal(young.collecting, true);
  assert.equal(young.rateOk, false);
  assert.equal(young.bounceOk, false);
  assert.equal(classify(camp({ status: 'running' }), NOW).rateOk, false);
  assert.equal(classify(camp({ status: 'cancelled' }), NOW).state, 'cancelled');
  const untracked = classify(camp({ trackingOff: true }), NOW);
  assert.equal(untracked.untracked, true);
  assert.equal(untracked.rateOk, false);
  assert.equal(untracked.bounceOk, true, 'bounces do not depend on tracking');
});

test('zero opens and clicks is not tracked, but zero clicks with recorded opens is a real zero', () => {
  const c = camp({ clickers: 0, viewers: 0 });
  assert.equal(classify(c, NOW).untracked, true);
  assert.equal(aggregate([c], NOW).click, null);
  assert.equal(aggregate([c], NOW).open, null);
  assert.equal(aggregate([c], NOW).nRate, 0);
  const tracked = camp({ clickers: 0 });
  assert.equal(classify(tracked, NOW).untracked, false);
  assert.equal(aggregate([tracked], NOW).click, 0);
});

test('aggregate: rates use the campaigns that count, sent counts every finished campaign', () => {
  const list = [
    camp({ sent: 100, clickers: 10, viewers: 40, hard: 1, soft: 1, complaint: 1 }),
    camp({ sent: 900, clickers: 90, viewers: 360, hard: 9, soft: 9 }),
    camp({ sent: 500, startedAt: day(1), clickers: 400 }), // collecting
    camp({ sent: 500, status: 'running', clickers: 400 }),
    camp({ sent: 300, trackingOff: true, clickers: 0, viewers: 0, hard: 3, soft: 0 }),
  ];
  const a = aggregate(list, NOW);
  assert.equal(a.n, 4, 'the running campaign is not counted');
  assert.equal(a.sent, 100 + 900 + 500 + 300);
  assert.equal(a.nRate, 2);
  assert.equal(a.click, 10); // 100 / 1000
  assert.equal(a.open, 40);
  assert.equal(a.sBounce, 1300);
  assert.equal(a.bounces, 2 + 18 + 3);
  assert.equal(a.complaints, 1);
  assert.equal(a.complaint.toFixed(2), '0.08');
  assert.equal(a.collecting, 1);
  assert.equal(a.untracked, 1);
});

test('the hard and soft bounce and the complaint are shown apart (proof summary bounce = bounce + complaint)', () => {
  const a = aggregate([camp({ sent: 100, hard: 1, soft: 1, complaint: 1 })], NOW);
  assert.equal(a.bounces, 2);
  assert.equal(a.complaints, 1);
});

test('warnings compare raw counts and only apply at the metric’s minimum sample', () => {
  assert.equal(bounceOver(200, 10000), false);
  assert.equal(complaintOver(10, 10000), false);
  const above = campaignSummary(camp({ sent: 10000, hard: 204, soft: 0 }), [], NOW);
  assert.equal(above.bounce.toFixed(1), '2.0');
  assert.equal(above.bounceWarning, true);
  const complaint = campaignSummary(camp({ sent: 9900, complaint: 10 }), [], NOW);
  assert.equal(complaint.complaint.toFixed(2), '0.10');
  assert.equal(complaint.complaintWarning, true);
  const small = campaignSummary(camp({ sent: 71, hard: 3, soft: 0, complaint: 1 }), [], NOW);
  assert.equal(small.bounceWarning, false);
  assert.equal(small.complaintWarning, false);
  assert.equal(campaignSummary(camp({ sent: 200, complaint: 1 }), [], NOW).complaintWarning, false);
});

test('median needs three campaigns that count; small and collecting ones are left out', () => {
  assert.equal(medianOf([3, 1, 2]), 2);
  assert.equal(medianOf([1, 2, 3, 4]), 2.5);
  const two = [camp({ clickers: 10 }), camp({ clickers: 20 })];
  assert.equal(teamMedian([...two, camp({ sent: 199, clickers: 199 })], NOW), null);
  const three = [...two, camp({ clickers: 30 }), camp({ clickers: 999, startedAt: day(1) })];
  assert.deepEqual(teamMedian(three, NOW), { value: 2, n: 3 });
});

test('a change inside the neutral width is similar and a falling bounce rate is good', () => {
  assert.equal(change(0.4, 'click').dir, 'same');
  assert.equal(change(0.499, 'click').dir, 'same');
  assert.equal(change(0.5, 'click').dir, 'up');
  assert.equal(change(-1.2, 'click').good, false);
  assert.equal(change(1.2, 'click').good, true);
  assert.equal(change(-0.5, 'bounce').good, true);
  assert.equal(change(0.2, 'bounce').dir, 'same');
  assert.match(changeText(change(0.9, 'click'), t), /▲ \+0\.9%p/);
  assert.match(changeText(change(0.1, 'click'), t), /Similar/);
});

test('an exact half-point change computed from click counts is outside the neutral band', () => {
  const rate = (clickers) => aggregate(Array.from({ length: 3 }, () => camp({ clickers })), NOW).click;
  const previous = rate(4); // 12 of 3,000
  const current = rate(9); // 27 of 3,000
  assert.equal(change(current - previous, 'click').dir, 'up');
  assert.equal(change(previous - current, 'click').dir, 'down');
  assert.equal(change(rate(8) - previous, 'click').dir, 'same');
});

test('team rows: every team role is a row, one that sent nothing is empty, small teams come last', () => {
  const camps = [
    ...[1, 2, 3].map(() => camp({ teamTags: ['팀:가'], sent: 1000, clickers: 100 })),
    camp({ teamTags: ['팀:나'], sent: 71, clickers: 8 }),
    camp({ teamTags: ['팀:가', '팀:나'], sent: 1000, clickers: 50 }),
    camp({ teamTags: [], sent: 1000, clickers: 10 }),
  ];
  const rows = teamRows(camps, [{ tag: '팀:가', lists: 2 }, { tag: '팀:나', lists: 1 }, { tag: '팀:다', lists: 3 }], NOW);
  const by = Object.fromEntries(rows.map((r) => [r.tag, r]));
  assert.equal(by['팀:가'].a.n, 4, 'a campaign of two teams counts in both');
  assert.equal(by['팀:나'].a.n, 2);
  assert.equal(by['팀:나'].a.enough, false);
  assert.equal(by['팀:다'].empty, true);
  assert.equal(rows[rows.length - 1].tag, '팀:다', 'a team that sent nothing is last');
  assert.ok(by[NO_TEAM_KEY], 'a campaign without a team makes the no-team row');
  assert.equal(rows[0].tag, '팀:가', 'the team with a big enough sample comes first');
});

test('groups: a group needs three campaigns and 1,000 messages, and the best needs two that qualify', () => {
  assert.equal(MIN.groupCampaigns, 3);
  const mon = new Date('2026-11-16T01:00:00Z').toISOString(); // Monday 10:00 KST
  const tue = new Date('2026-11-17T01:00:00Z').toISOString(); // Tuesday 10:00 KST
  const wed = new Date('2026-11-18T09:00:00Z').toISOString(); // Wednesday 18:00 KST
  assert.equal(weekdayOf({ startedAt: mon }), 0);
  assert.equal(weekdayOf({ startedAt: tue }), 1);
  const camps = [
    ...[1, 2, 3].map(() => camp({ startedAt: mon, clickers: 100 })),
    ...[1, 2, 3].map(() => camp({ startedAt: tue, clickers: 50 })),
    camp({ startedAt: wed, clickers: 900 }),
  ];
  const g = groupBy(camps, ['월', '화', '수'], (c) => weekdayOf(c), NOW);
  assert.deepEqual(g.ok.map((r) => r.label), ['월', '화']);
  assert.equal(g.best.label, '월');
  assert.equal(g.rows[2].ok, false, 'one campaign is a small sample');
  // A card lists the groups that may be compared; the small one is only counted.
  assert.deepEqual(g.listed.map((r) => r.label), ['월', '화']);
  assert.equal(g.small, 1);
  const gaps = groupBy(camps, ['월', '화', '수', '목'], (c) => weekdayOf(c), NOW);
  assert.deepEqual(gaps.listed.map((r) => r.label), ['월', '화', '목'], 'a group without sends stays, as "no sends"');
  assert.equal(gaps.small, 1);
  const lone = groupBy(camps.slice(0, 3), ['월', '화'], (c) => weekdayOf(c), NOW);
  assert.equal(lone.best, null, 'no best with one group that qualifies');
});

test('a group with only campaigns still collecting is listed, without a rate or a small-sample count', () => {
  const mon = new Date('2026-11-16T01:00:00Z').toISOString(); // Monday, settled by NOW
  const wed = new Date('2026-11-24T18:00:00Z').toISOString(); // Wednesday 03:00 KST, a few hours old
  const thu = new Date('2026-11-19T01:00:00Z').toISOString(); // Thursday
  const youngMon = new Date('2026-11-23T01:00:00Z').toISOString(); // Monday, under three days
  const labels = ['월', '화', '수', '목'];
  const settled = [1, 2, 3].map(() => camp({ startedAt: mon, sent: 1000, clickers: 100 }));
  const fresh = camp({ startedAt: wed, sent: 8272, clickers: 900 });
  const running = camp({ status: 'running', startedAt: thu, sent: 500, clickers: 100 });
  const paused = camp({ status: 'paused', startedAt: thu, sent: 500 });
  const g = groupBy([...settled, fresh, running, paused], labels, (c) => weekdayOf(c), NOW);
  assert.equal(g.rows[2].label, '수');
  assert.deepEqual(g.rows[2].collecting, { n: 1, sent: 8272 });
  assert.equal(g.rows[2].n, 0);
  assert.equal(g.rows[2].ok, false);
  assert.equal(g.rows[2].a.click, null);
  assert.ok(g.listed.includes(g.rows[2]));
  assert.equal(g.rows[1].collecting, null, 'a day with no campaign stays "no sends"');
  assert.equal(g.rows[1].n, 0);
  assert.equal(g.rows[3].collecting, null, 'running and paused are not collecting');
  assert.equal(g.rows[3].n, 0);
  assert.equal(g.small, 0);
  assert.equal(g.best, null, 'one settled group is not a comparison');
  assert.ok(!g.ok.includes(g.rows[2]));

  const mixed = groupBy([
    ...settled,
    camp({ startedAt: youngMon, sent: 4000, clickers: 2000 }),
  ], labels, (c) => weekdayOf(c), NOW);
  assert.equal(mixed.rows[0].collecting, null, 'collecting campaigns are not added to a settled line');
  assert.equal(mixed.rows[0].n, 3);
  assert.equal(mixed.rows[0].a.sent, 3000);

  const small = groupBy([
    camp({ startedAt: mon, sent: 1000, clickers: 100 }),
    camp({ startedAt: youngMon, sent: 8000, clickers: 100 }),
  ], ['월'], () => 0, NOW);
  assert.equal(small.rows[0].collecting, null);
  assert.equal(small.rows[0].a.sent, 1000);
  assert.equal(small.listed.length, 0);
  assert.equal(small.small, 1, 'a small settled sample is still only a count, even with a collecting sibling');

  const unsent = groupBy([
    camp({ startedAt: wed, sent: 0, clickers: 0 }),
    camp({ status: 'cancelled', startedAt: wed, sent: 100 }),
  ], ['수'], () => 0, NOW);
  assert.equal(unsent.rows[0].collecting, null);
  assert.equal(unsent.rows[0].n, 0);
});

test('the team sparkline keeps the latest 12 campaigns that count, oldest first inside that window', () => {
  assert.equal(SPARK_MAX, 12);
  const camps = Array.from({ length: 14 }, (_, i) => camp({ startedAt: day(30 - i), clickers: 10 + i }));
  camps.push(camp({ startedAt: day(1), clickers: 900 }));
  camps.push(camp({ status: 'running', startedAt: day(2), clickers: 900 }));
  const s = sparkBars(camps, NOW);
  assert.equal(s.total, 14);
  assert.equal(s.bars.length, 12);
  assert.ok(s.bars[s.bars.length - 1] > s.bars[0], 'the newest bar is the taller one');
  const dozen = Array.from({ length: 12 }, (_, i) => camp({ startedAt: day(20 - i), clickers: 80 }));
  const exact = sparkBars(dozen, NOW);
  assert.equal(exact.total, 12);
  assert.equal(exact.bars.length, 12);
});

test('subject length bands count characters, not bytes', () => {
  assert.equal(lengthBandOf({ subject: '가'.repeat(20) }), 0);
  assert.equal(lengthBandOf({ subject: '가'.repeat(21) }), 1);
  assert.equal(lengthBandOf({ subject: '가'.repeat(41) }), 2);
});

test('list groups name only lists of the caller; the others are merged', () => {
  const camps = [
    camp({ lists: [{ id: 1, name: '뉴스레터' }], clickers: 100 }),
    camp({ lists: [{ id: 1, name: '뉴스레터' }], clickers: 90 }),
    camp({ lists: [{ id: 2, name: '설문' }], clickers: 50 }),
    camp({ own: false, lists: undefined, clickers: 300 }),
    camp({ listsN: 2, lists: [{ id: 3, name: 'A' }, { id: 4, name: 'B' }], clickers: 10 }),
  ];
  const g = listGroups(camps, NOW);
  assert.deepEqual(g.rows.filter((r) => !r.hidden).filter((r) => r.list).map((r) => r.label).sort(), ['뉴스레터', '설문']);
  const hidden = g.rows.find((r) => r.hidden);
  assert.equal(hidden.a.n, 1);
  assert.ok(g.rows.find((r) => r.key === 'multiple'));
  assert.equal(g.best.label, '뉴스레터', 'the hidden group is never named best');
  // The ranking a card shows starts with the best group and ends with the hidden one, whatever its rate.
  assert.deepEqual(g.listed.map((r) => r.key), ['list:1', 'list:2', 'multiple', 'hidden']);
  assert.equal(g.listed[0], g.best);
  assert.equal(g.small, 0);
  const small = listGroups([
    ...camps,
    camp({ lists: [{ id: 5, name: '작은 리스트' }], sent: 71, clickers: 40 }),
    camp({ lists: [{ id: 6, name: '더 작은 리스트' }], sent: 199, clickers: 100 }),
  ], NOW);
  assert.equal(small.rows[0].label, '작은 리스트', 'a small list has the highest rate of all');
  assert.deepEqual(small.listed.map((r) => r.key), ['list:1', 'list:2', 'multiple', 'hidden'], 'and is not ranked');
  assert.equal(small.small, 2);
  assert.equal(small.listed[0], small.best);
  assert.ok(!JSON.stringify(g).includes('"name":"B"'));
});

test('overlap uses per-campaign rows and the distinct period total for the selected team', () => {
  const a = camp();
  const b = camp();
  const totals = [
    { id: 0, team: '', recipients: 300, overlap7: 100, overlap30: 200 },
    { id: 0, team: '팀:가', recipients: 100, overlap7: 50, overlap30: 100 },
  ];
  const o = overlapRows([a, b], [
    { id: a.id, ledgerRows: 100, overlap7: 50, overlap30: 100 },
    { id: b.id, ledgerRows: 100, overlap7: 50, overlap30: 100 },
    ...totals,
  ], '팀:가');
  assert.equal(o.rows.length, 2);
  assert.ok(o.rows.every((r) => r.startedAt && r.name && r.teams.length === 1));
  assert.equal(o.total.overlap30, 100);
  assert.equal(o.rate, 100);
  assert.equal(o.recentRate, 50);
});

test('recipient groups: rates per group, the merged other group last', () => {
  const groups = [
    { team: '', key: 'KR', sent: 2000, recipients: 200, trackedSent: 1000, trackedRecipients: 200, opened: 800, clicked: 160, bounced: 20 },
    { team: '', key: '__other__', sent: 25, recipients: 20, opened: 5, clicked: 1, bounced: 0 },
    { team: '', key: 'JP', sent: 100, recipients: 90, opened: 40, clicked: 5, bounced: 1 },
    { team: '팀:가', key: 'KR', sent: 10, recipients: 5, opened: 1, clicked: 0, bounced: 0 },
  ];
  const rows = recipientRows(groups, '');
  assert.deepEqual(rows.map((r) => r.key), ['KR', 'JP', '__other__']);
  assert.equal(rows[0].click, 16);
  assert.equal(rows[0].bounce, 1);
  assert.equal(rows[1].click, null);
  assert.equal(rows[1].open, null);
  assert.equal(rows[1].ok, false);
  assert.deepEqual(rows.map((r) => r.small), [false, true, false], 'too few people: left out of a card for its sample');
  assert.deepEqual(rows.map((r) => r.merged), [false, false, true], 'the merged rest is left out for being merged, not for its size');
});

// LST-82: the merged group was called a small sample ("fewer than 200 tracked recipients") even with 850 people.
test('recipient groups: a big merged group is merged, not a small sample, and has no rate of its own', () => {
  const [kr, other] = recipientRows([
    { team: '', key: '__other__', sent: 900, recipients: 850, trackedSent: 900, trackedRecipients: 850, opened: 320, clicked: 70, bounced: 9 },
    { team: '', key: 'KR', sent: 4000, recipients: 4000, trackedSent: 4000, trackedRecipients: 4000, opened: 1800, clicked: 380, bounced: 50 },
  ], '');
  assert.equal(kr.key, 'KR');
  assert.deepEqual([kr.merged, kr.small], [false, false]);
  assert.equal(other.key, '__other__');
  assert.equal(other.merged, true);
  assert.equal(other.small, false);
  assert.equal(other.ok, false);
  assert.equal(other.click, null, 'a mix of classes is not compared with a single class');
  assert.equal(other.recipients, 850);
});

test('recipient groups require 200 tracked people to show engagement rates', () => {
  const [row] = recipientRows([{
    team: '', key: 'KR', sent: 601, recipients: 200, trackedSent: 1, trackedRecipients: 1, opened: 1, clicked: 1, bounced: 3,
  }], '');
  assert.equal(row.ok, true);
  assert.equal(row.click, null);
  assert.equal(row.open, null);
  assert.equal(row.small, true, 'too few tracked people: left out of a card');
  const [untracked] = recipientRows([{
    team: '', key: 'KR', sent: 601, recipients: 200, trackedSent: 0, trackedRecipients: 0, opened: 0, clicked: 0, bounced: 3,
  }], '');
  assert.equal(untracked.small, false, 'no tracking at all is not a small sample');
  assert.equal(row.trackedSent, 1);
  assert.equal(row.trackedRecipients, 1);
  assert.equal(row.bounce, (3 / 601) * 100);
});

test('KST date text does not depend on the zone of the machine', () => {
  assert.equal(formatKST('2026-11-23T16:05:00Z', 'ko'), '11-24(화) 01:05');
});

test('every figure the screen explains has a definition with a meaning, a formula and a sample', () => {
  ['sent', 'click', 'open', 'bounce', 'complaint', 'neutral', 'small', 'collecting', 'untracked', 'median', 'followup'].forEach((k) => {
    const d = DEFINITIONS.find((x) => x.key === k);
    assert.ok(d, k);
    assert.ok(d.name && d.meaning && d.formula && d.compare && d.sample, k);
    const help = helpParts(k, t);
    assert.equal(help.name, t(d.name));
    assert.equal(help.meaning, t(d.meaning));
    assert.deepEqual(help.rows.map((r) => r.text), [t(d.formula), t(d.compare), t(d.sample)]);
  });
  assert.equal(helpParts('nope', t), null);
  assert.equal(clickRate({ clickers: 1, sent: 8 }), 12.5);
});

test('source tags group different lists together and same-name untagged lists stay separate', () => {
  const lists = [
    { id: 1, name: 'Same' }, { id: 2, name: 'Same' },
    { id: 3, name: 'First', source: 'Webinar' }, { id: 4, name: 'Second', source: 'Webinar' },
  ];
  const { rows } = listGroups(lists.map((list) => camp({ lists: [list] })), NOW);
  assert.deepEqual(rows.map((r) => [r.key, r.a.sent, r.a.bounce]), [
    ['list:1', 1000, 2], ['list:2', 1000, 2], ['source:Webinar', 2000, 2],
  ]);
});

test('campaign median uses only its own team, with the current campaign in the sample', () => {
  const current = camp({ clickers: 100 });
  const peers = [camp({ clickers: 100 }), camp({ clickers: 100 })];
  const others = Array.from({ length: 3 }, () => camp({ clickers: 20, teamTags: ['팀:나'] }));
  assert.equal(campaignSummary(current, [current, peers[0], ...others], NOW).median, null);
  const summary = campaignSummary(current, [current, ...peers, ...others], NOW);
  assert.equal(summary.team, '팀:가');
  assert.deepEqual(summary.median, { value: 10, n: 3 });
  assert.equal(summary.cmp.delta, 0);
});

test('a follow-up shows combined unique people over original sent even outside the current range', () => {
  const child = camp({
    followupOf: 900, followupParentSent: 2000, combinedClickers: 120, combinedViewers: 550,
    followupCondition: { open: 'any', click: 'any' },
  });
  const [pair] = followupPairs([child]);
  assert.equal(pair.click, 6);
  assert.equal(pair.open.toFixed(1), '27.5');
  assert.equal(pair.followup.followupCondition.click, 'any');
  // The original started before the period: it is not among the campaigns, so nothing is said about it alone.
  assert.equal(pair.parent, null);
  assert.deepEqual([pair.parentClick, pair.parentOpen, pair.gain, pair.addedClickers], [null, null, null, null]);
});

// LST-82: the card says what the follow-up added to the original, so the pair carries the original.
test('a follow-up is paired with its original: the original alone, with the follow-up, and the difference', () => {
  const parent = camp({ id: 900, name: 'Original', sent: 2000, clickers: 80, viewers: 400 });
  const child = camp({
    id: 901, followupOf: 900, followupParentSent: 2000, sent: 1500, clickers: 45, viewers: 200, combinedClickers: 120, combinedViewers: 550,
    followupCondition: { open: 'any', click: 'no' },
  });
  // The team filter can leave the original out of the first list: it is looked up among all campaigns.
  const [pair] = followupPairs([child], [child, parent]);
  assert.equal(pair.parent, parent);
  assert.equal(pair.parentClick, 4);
  assert.equal(pair.click, 6);
  assert.equal(pair.gain, 2);
  assert.equal(pair.addedClickers, 40);
  assert.equal(pair.parentOpen, 20);
  assert.equal(followupPairs([child, parent]).length, 1, 'the original is not a row of its own');
  // An original sent without tracking has no rate of its own; the combined rate stays.
  const [untracked] = followupPairs([child], [child, { ...parent, trackingOff: true }]);
  assert.deepEqual([untracked.parentClick, untracked.gain, untracked.click], [null, null, 6]);
});

test('follow-up history includes recently finished sends while results are collecting', () => {
  const fresh = camp({ followupOf: 900, startedAt: new Date(NOW.getTime() - 3600000).toISOString(), sent: 3 });
  const active = { ...fresh, status: 'running' };
  const unsent = { ...fresh, sent: 0 };
  assert.deepEqual(followupPairs([fresh, active, unsent]).map((pair) => pair.followup), [fresh]);
});

// LST-88: the flow chart of the campaign analytics screen.
const flow = (o = {}) => ({
  state: 'ok',
  sent: 1000,
  groupN: 8,
  groupSent: 8000,
  points: [
    { h: 0, p25: 0, p50: 0, p75: 0, target: 0 },
    { h: 24, p25: 20, p50: 25, p75: 28, target: 31.9 },
    { h: 72, p25: 25, p50: 30, p75: 33, target: 36.9 },
  ],
  ...o,
});

test('the comparison group is drawn only from the same three campaigns and 1,000 messages as a team median', () => {
  assert.deepEqual(flowGroup(flow({ groupN: MIN.groupCampaigns - 1 })), { kind: 'short', n: MIN.groupCampaigns - 1 });
  assert.equal(flowGroup(flow({ groupN: 3, groupSent: MIN.groupSent - 1 })).kind, 'short');
  assert.equal(flowGroup(flow({ groupN: 3, groupSent: MIN.groupSent })).kind, 'line');
  assert.equal(flowGroup(flow({ groupN: FLOW.bandMin - 1 })).kind, 'line');
  assert.equal(flowGroup(flow({ groupN: FLOW.bandMin })).kind, 'band');
  assert.equal(flowGroup({ state: 'ok' }).kind, 'short');
});

test('the figures above the chart compare the campaign with the middle of the group at 24 and 72 hours', () => {
  const f = flowFigures(flow(), 'open');
  assert.equal(f.day.value, 31.9);
  assert.equal(f.day.median, 25);
  assert.equal(f.day.cmp.dir, 'up');
  assert.equal(f.day.cmp.good, true);
  assert.equal(f.all.median, 30);
  assert.ok(Math.abs(f.firstDay - (31.9 / 36.9) * 100) < 1e-9);
  // Within the dashboard's width for an open rate (1.0 point) the two are "similar".
  const near = flowFigures(flow({ points: [{ h: 24, p50: 31, target: 31.5 }, { h: 72, p50: 36, target: 36.4 }] }), 'open');
  assert.equal(near.day.cmp.dir, 'same');
});

test('a group that is too small leaves the middle value out and the figures say so', () => {
  const f = flowFigures(flow({ groupN: 2, groupSent: 2000 }), 'open');
  assert.equal(f.group.kind, 'short');
  assert.equal(f.day.median, null);
  assert.equal(f.day.cmp, null);
  assert.equal(f.day.value, 31.9);
});

test('the campaign\'s own line stops where its time has not come yet', () => {
  const f = flowFigures(flow({ points: [{ h: 24, p50: 25, target: 12 }, { h: 72, p50: 30, target: null }] }), 'open');
  assert.equal(f.all, null);
  assert.equal(f.firstDay, null);
});

test('daily bars carry the running share of everyone who reacted', () => {
  const rows = flowDays([{ day: '2026-11-25', count: 60 }, { day: '2026-11-26', count: 30 }, { day: '2026-11-27', count: 10 }]);
  assert.deepEqual(rows.map((r) => r.share), [60, 90, 100]);
  assert.deepEqual(flowDays([]), []);
  assert.equal(flowDays([{ day: '2026-11-25', count: 0 }])[0].share, null);
});

test('links are told in lines up to two and drawn as bars from three', () => {
  assert.equal(linksAsBars([]), false);
  assert.equal(linksAsBars([{}, {}]), false);
  assert.equal(linksAsBars([{}, {}, {}]), true);
});
