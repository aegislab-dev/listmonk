// Statistics dashboard calculations (LST-64). Plain functions over the answer of
// /api/stats/campaigns: rates, what counts in a rate, teams, comparisons and the groups of
// the "for the next send" cards. No Vue, no browser state: tests/stats.test.mjs pins them.
import {
  MIN, SETTLE_DAYS, BASELINE, NEUTRAL, FLOW,
} from './stats-definitions.js'; // eslint-disable-line import/extensions
import { trackingStateFor } from './proof-summary.js'; // eslint-disable-line import/extensions
import { teamName } from './teams.js'; // eslint-disable-line import/extensions

export const NO_TEAM_KEY = '__none__';
const DAY_MS = 24 * 60 * 60 * 1000;

// Keep full precision for comparisons and round only when displaying a rate.
export const pct = (n, d) => (d > 0 ? (n / d) * 100 : null);
export const fmt = (n) => Number(n).toLocaleString('en-US');
export const pctText = (v, digits = 1) => (v === null ? '—' : `${v.toFixed(digits)}%`);
export const statsNow = (now = new Date()) => new Date(Math.floor(now.getTime() / 300000) * 300000 + 300000);

// What a campaign is in the statistics. State: done (finished), running, paused, cancelled.
// settled: three days have passed. rateOk: opens and clicks count (done, tracked, settled);
// bounceOk: bounces count (done, settled). Running, paused, cancelled, collecting and
// untracked campaigns are shown but left out of every rate and median.
export function classify(c, now = new Date()) {
  const state = c.status === 'finished' ? 'done' : c.status;
  const started = c.startedAt ? new Date(c.startedAt).getTime() : 0;
  const age = now.getTime() - started;
  const settled = started > 0 && age >= SETTLE_DAYS * DAY_MS;
  const done = state === 'done';
  const tracked = trackingStateFor({
    privacy: { disable_tracking: !!c.trackingOff, individual_tracking: true },
    sent: c.sent,
    viewsTotal: c.viewers,
    clicksTotal: c.clickers,
  });
  return {
    state,
    settled,
    hours: Math.max(0, Math.floor(age / 3600000)),
    collecting: done && !settled,
    untracked: c.sent > 0 && !tracked,
    rateOk: done && tracked && settled && c.sent > 0,
    bounceOk: done && settled && c.sent > 0,
  };
}

// The totals of a set of campaigns: `n` finished campaigns, their `sent`, and the rates with
// the campaigns that count for them.
export function aggregate(camps, now = new Date()) {
  const a = {
    n: 0, sent: 0, nRate: 0, sRate: 0, viewers: 0, clickers: 0, nBounce: 0, sBounce: 0, bounces: 0, complaints: 0, collecting: 0, untracked: 0,
  };
  camps.forEach((c) => {
    const k = classify(c, now);
    if (k.state !== 'done') {
      return;
    }
    a.n += 1;
    a.sent += c.sent;
    if (k.collecting) {
      a.collecting += 1;
    }
    if (k.untracked) {
      a.untracked += 1;
    }
    if (k.rateOk) {
      a.nRate += 1;
      a.sRate += c.sent;
      a.viewers += c.viewers;
      a.clickers += c.clickers;
    }
    if (k.bounceOk) {
      a.nBounce += 1;
      a.sBounce += c.sent;
      a.bounces += c.hard + c.soft;
      a.complaints += c.complaint;
    }
  });
  a.click = pct(a.clickers, a.sRate);
  a.open = pct(a.viewers, a.sRate);
  a.bounce = pct(a.bounces, a.sBounce);
  a.complaint = pct(a.complaints, a.sBounce);
  a.enough = a.nRate >= MIN.groupCampaigns && a.sRate >= MIN.groupSent;
  a.enoughBounce = a.nBounce >= MIN.groupCampaigns && a.sBounce >= MIN.groupSent;
  return a;
}

// The click rate of one campaign, and the middle value of a team's click rates (null when the
// team has fewer than three campaigns that count).
export const clickRate = (c) => pct(c.clickers, c.sent);
export function medianOf(values) {
  if (values.length === 0) {
    return null;
  }
  const v = [...values].sort((x, y) => x - y);
  const m = Math.floor(v.length / 2);
  return v.length % 2 ? v[m] : (v[m - 1] + v[m]) / 2;
}
export function teamMedian(camps, now = new Date()) {
  const rates = camps.filter((c) => c.sent >= MIN.campaignSent && classify(c, now).rateOk).map(clickRate);
  return rates.length >= MIN.groupCampaigns ? { value: medianOf(rates), n: rates.length } : null;
}

// Team-table sparkline (LST-85): the click rates that count, oldest first, and only the latest
// SPARK_MAX of them. The bar height is the same scale as before (14% fills the 24px cell).
export const SPARK_MAX = 12;
export function sparkBars(camps, now = new Date()) {
  const all = camps.filter((c) => classify(c, now).rateOk)
    .sort((x, y) => new Date(x.startedAt) - new Date(y.startedAt) || x.id - y.id);
  const shown = all.slice(-SPARK_MAX);
  return {
    total: all.length,
    bars: shown.map((c) => Math.max(1, Math.min(24, (clickRate(c) / 14) * 24))),
  };
}

// How a change reads: 'same' inside the neutral width, else up or down; `good` tells whether
// that direction is the better one (a falling bounce rate is). No red or green: the screen
// colors a good change blue and the rest grey.
export function change(delta, kind) {
  const width = NEUTRAL[kind];
  // Subtracting two percentages can place an exact boundary a few bits below its value.
  const ratePrecision = 100 * Number.EPSILON;
  if (Math.abs(delta) < width - ratePrecision) {
    return { dir: 'same', good: false, delta };
  }
  const up = delta > 0;
  const higherIsBetter = kind === 'click' || kind === 'open';
  return { dir: up ? 'up' : 'down', good: up === higherIsBetter, delta };
}
export function previousStatus(previous, failed) {
  if (failed) return 'previousError';
  if (!previous?.n) return 'noPrev';
  return previous.nRate ? 'previousSmall' : 'previousUnavailable';
}

export const signedPoints = (delta) => `${delta > 0 ? '+' : ''}${delta.toFixed(1)}%p`;

export const changeText = (ch, t) => {
  const v = signedPoints(ch.delta);
  if (ch.dir === 'same') {
    return t('stats.similar', { delta: v });
  }
  return `${ch.dir === 'up' ? '▲' : '▼'} ${v}`;
};

// Compare counts with policy thresholds before applying display rounding.
export const bounceOver = (count, sent, min = MIN.campaignSent) => (
  sent >= min && count * 100 > BASELINE.bounce * sent
);
export const complaintOver = (count, sent, min = MIN.complaintSent) => (
  sent >= min && count * 1000 > (BASELINE.complaint * 10) * sent
);

// The teams of a campaign as tags; a campaign without a team is NO_TEAM_KEY.
export const campaignTeams = (c) => (c.teamTags && c.teamTags.length > 0 ? c.teamTags : [NO_TEAM_KEY]);
export const teamLabel = (tag, t) => (tag === NO_TEAM_KEY ? t('stats.noTeam') : teamName(tag));

// The team rows: every team role (even one that sent nothing), then a team that only the
// campaigns know, then "no team" when a campaign has none. Sorted by click rate, teams whose
// sample is too small and teams that sent nothing last.
export function teamRows(camps, teams, now = new Date()) {
  const byTeam = new Map();
  (teams || []).forEach((t) => byTeam.set(t.tag, { tag: t.tag, lists: t.lists, camps: [] }));
  camps.forEach((c) => campaignTeams(c).forEach((t) => {
    if (!byTeam.has(t)) {
      byTeam.set(t, { tag: t, lists: null, camps: [] });
    }
    byTeam.get(t).camps.push(c);
  }));
  const rows = [...byTeam.values()].map((r) => {
    const a = aggregate(r.camps, now);
    return {
      tag: r.tag, lists: r.lists, camps: r.camps, a, empty: a.n === 0 && !r.camps.some((c) => c.status !== 'finished'),
    };
  });
  const rank = (r) => {
    if (r.empty) {
      return 2;
    }
    return r.a.enough ? 0 : 1;
  };
  return rows.sort((x, y) => rank(x) - rank(y) || (rank(x) === 0 ? y.a.click - x.a.click : y.a.sent - x.a.sent) || x.tag.localeCompare(y.tag));
}

// KST pieces of a time (the weekday 0=Mon..6=Sun), whatever the browser's zone.
const kstParts = (iso) => {
  const p = new Intl.DateTimeFormat('en-US', {
    timeZone: 'Asia/Seoul', weekday: 'short',
  }).formatToParts(new Date(iso)).reduce((o, x) => ({ ...o, [x.type]: x.value }), {});
  return { wd: ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'].indexOf(p.weekday) };
};
export const weekdayOf = (c) => kstParts(c.startedAt).wd;
export const lengthBandOf = (c) => {
  const n = [...String(c.subject || '')].length;
  if (n <= 20) {
    return 0;
  }
  return n <= 40 ? 1 : 2;
};

// "11-24(화) 01:05" in KST.
export function formatKST(iso, locale = 'en') {
  const d = new Date(iso);
  const p = new Intl.DateTimeFormat('en-US', {
    timeZone: 'Asia/Seoul', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
  }).formatToParts(d).reduce((o, x) => ({ ...o, [x.type]: x.value }), {});
  const weekday = new Intl.DateTimeFormat(locale, { timeZone: 'Asia/Seoul', weekday: 'short' }).format(d);
  return `${p.month}-${p.day}(${weekday}) ${p.hour}:${p.minute}`;
}

// Groups of campaigns by a function of the campaign: the label, the settled campaigns, the totals,
// whether the group may be compared (enough campaigns and messages), and the best one (only
// when two or more groups may be compared). Rates use settled campaigns only. `listed` is what a
// card shows: the groups that may be compared, those without sends, and a group whose only sends
// are still inside the three-day window (`collecting`: how many, and how many messages). A group
// with settled sends but too few of them is only counted (`small`). Running, paused and cancelled
// campaigns are not sends and not "collecting".
export function groupBy(camps, labels, indexOf, now = new Date()) {
  const rows = labels.map((label, i) => {
    const settled = camps.filter((c) => classify(c, now).bounceOk && indexOf(c) === i);
    const collectingCamps = camps.filter((c) => {
      const k = classify(c, now);
      return k.collecting && c.startedAt && c.sent > 0 && indexOf(c) === i;
    });
    const a = aggregate(settled, now);
    // A settled campaign, even a small sample, keeps the line about settled results. Collecting
    // campaigns that share the group stay out of that line (the team table already counts them).
    const collecting = settled.length === 0 && collectingCamps.length > 0
      ? { n: collectingCamps.length, sent: collectingCamps.reduce((sum, c) => sum + c.sent, 0) }
      : null;
    return {
      label, n: settled.length, a, ok: a.enough, collecting,
    };
  });
  const ok = rows.filter((r) => r.ok);
  const best = ok.length >= 2 ? ok.reduce((b, r) => (r.a.click > b.a.click ? r : b)) : null;
  const listed = rows.filter((r) => r.ok || !r.n);
  return {
    rows, ok, best, listed, small: rows.length - listed.length,
  };
}

// Named sources may cover multiple lists. Untagged lists keep their ID as their identity.
// `listed` is the ranking a card shows, highest click rate first: only groups with enough sends,
// the merged group of other teams' lists after them because it is never named best. The groups
// left out for a small sample are counted in `small`.
export function listGroups(camps, now = new Date()) {
  const groups = new Map();
  camps.filter((c) => classify(c, now).bounceOk).forEach((c) => {
    const list = c.own && c.listsN === 1 ? c.lists?.[0] : null;
    const hidden = !c.own || (c.listsN === 1 && !list);
    let key = hidden ? 'hidden' : 'multiple';
    if (list) key = list.source ? `source:${list.source}` : `list:${list.id}`;
    if (!groups.has(key)) {
      groups.set(key, {
        key, label: list?.source || list?.name, list, hidden, camps: [],
      });
    }
    groups.get(key).camps.push(c);
  });
  const rows = [...groups.values()].map(({ camps: cs, ...g }) => {
    const a = aggregate(cs, now);
    return { ...g, a, ok: a.sRate >= MIN.campaignSent };
  });
  rows.sort((x, y) => (y.a.click ?? -1) - (x.a.click ?? -1));
  const ok = rows.filter((r) => r.ok && !r.hidden);
  const best = ok.length >= 2 ? ok.reduce((b, r) => (r.a.click > b.a.click ? r : b)) : null;
  const listed = [...ok, ...rows.filter((r) => r.ok && r.hidden)];
  return {
    rows, best, listed, small: rows.length - listed.length,
  };
}

// The server has already checked ledger coverage and counted overlap per campaign.
export function overlapRows(camps, overlaps, team = '') {
  const byID = new Map(overlaps.filter((r) => r.id > 0).map((r) => [r.id, r]));
  const rows = camps.filter((c) => byID.has(c.id)).map((c) => {
    const r = byID.get(c.id);
    return {
      id: c.id,
      name: c.name,
      startedAt: c.startedAt,
      teams: campaignTeams(c),
      ledger: r.ledgerRows,
      overlap7: r.overlap7,
      overlap30: r.overlap30,
      rate: pct(r.overlap30, r.ledgerRows),
    };
  });
  rows.sort((x, y) => y.rate - x.rate || y.id - x.id);
  const total = overlaps.find((r) => r.id === 0 && r.team === team);
  return {
    rows,
    total,
    rate: total ? pct(total.overlap30, total.recipients) : null,
    recentRate: total ? pct(total.overlap7, total.recipients) : null,
  };
}

// The groups of recipients the server sent for one team ('' for everyone), as rows with rates
// in the order of `order` (keys), the rest by size; the merged "other" group last. `small` marks a
// group a card leaves out for its sample: too few people, or too few of them tracked to give a click
// rate (a group without any tracking is not small, it has no rate for another reason). `merged` marks
// the group the server put together from the classes below MIN.recipientGroup people: a card leaves
// it out as well, for that reason and not for its size (it can hold hundreds of people).
export function recipientRows(groups, team, order = null) {
  const g = (groups || []).filter((x) => x.team === team).map((x) => {
    const merged = x.key === '__other__';
    const ok = x.recipients >= MIN.recipientSample && !merged;
    const enoughTracking = ok && x.trackedRecipients >= MIN.recipientSample;
    return {
      key: x.key,
      sent: x.sent,
      recipients: x.recipients,
      trackedSent: x.trackedSent,
      trackedRecipients: x.trackedRecipients,
      click: enoughTracking ? pct(x.clicked, x.trackedSent) : null,
      open: enoughTracking ? pct(x.opened, x.trackedSent) : null,
      bounce: pct(x.bounced, x.sent),
      ok,
      merged,
      small: !merged && (!ok || (!enoughTracking && x.trackedSent > 0)),
    };
  });
  const rank = (r) => {
    if (r.merged) {
      return 1e9;
    }
    return order ? order.indexOf(r.key) : 0;
  };
  g.sort((x, y) => rank(x) - rank(y) || y.sent - x.sent);
  return g;
}

// Include the pair even when the original started before the selected period.
// `all` is where the original is looked up (every team's campaigns of the period): a follow-up names its
// original by number only, and an original that started before the period is not there (`parent` is null,
// only its send count is known). The original's own rates use the same denominator as the combined ones.
export function followupPairs(camps, all = camps) {
  const byId = new Map(all.map((c) => [c.id, c]));
  return camps.filter((c) => c.followupOf && c.status === 'finished' && c.sent > 0).map((followup) => {
    const tracked = !followup.trackingOff && (followup.combinedClickers > 0 || followup.combinedViewers > 0);
    const parent = byId.get(followup.followupOf) || null;
    const alone = tracked && parent && !parent.trackingOff;
    const click = tracked ? pct(followup.combinedClickers, followup.followupParentSent) : null;
    const parentClick = alone ? pct(parent.clickers, followup.followupParentSent) : null;
    return {
      followup,
      parent,
      click,
      open: tracked ? pct(followup.combinedViewers, followup.followupParentSent) : null,
      parentClick,
      parentOpen: alone ? pct(parent.viewers, followup.followupParentSent) : null,
      // What the follow-up added to the original: percentage points and people.
      gain: click !== null && parentClick !== null ? click - parentClick : null,
      addedClickers: click !== null && parentClick !== null ? followup.combinedClickers - parent.clickers : null,
    };
  });
}

export function campaignSummary(c, camps, now = new Date()) {
  const k = classify(c, now);
  const team = campaignTeams(c)[0];
  const small = c.sent < MIN.campaignSent;
  const median = k.rateOk && !small ? teamMedian(camps.filter((x) => campaignTeams(x).includes(team)), now) : null;
  const click = clickRate(c);
  return {
    k,
    team,
    click,
    open: pct(c.viewers, c.sent),
    bounce: pct(c.hard + c.soft, c.sent),
    complaint: pct(c.complaint, c.sent),
    bounceWarning: k.bounceOk && bounceOver(c.hard + c.soft, c.sent),
    complaintWarning: k.bounceOk && complaintOver(c.complaint, c.sent),
    median,
    cmp: median ? change(click - median.value, 'click') : null,
    small,
  };
}

// Flow chart of one campaign (LST-88). `flow` is the answer of /api/stats/campaigns/:id/flow. What is drawn
// of the comparison group: nothing when it is too small to be a baseline (the same three campaigns and
// 1,000 messages as a team), the middle line from three campaigns, the middle half too from five.
export function flowGroup(flow) {
  const n = flow.groupN || 0;
  if (n < MIN.groupCampaigns || (flow.groupSent || 0) < MIN.groupSent) return { kind: 'short', n };
  return { kind: n >= FLOW.bandMin ? 'band' : 'line', n };
}

// A point of the chart at an hour, or null.
export const flowAt = (flow, h) => (flow.points || []).find((p) => p.h === h) || null;

// The three figures above the chart: the campaign's rate at 24 and 72 hours with the group's middle value
// and the difference (the dashboard's "similar" width for the kind), and the share of the 72 hours' people
// who came in the first day. `kind` is the NEUTRAL key of the metric ('open', 'click', 'bounce').
export function flowFigures(flow, kind) {
  const group = flowGroup(flow);
  const at = (h) => {
    const p = flowAt(flow, h);
    if (!p || p.target === null || p.target === undefined) return null;
    const median = group.kind === 'short' || p.p50 === null || p.p50 === undefined ? null : p.p50;
    return {
      value: p.target, median, cmp: median === null ? null : change(p.target - median, kind),
    };
  };
  const day = at(24);
  const all = at(FLOW.hours);
  return {
    group, day, all, firstDay: day && all && all.value > 0 ? (day.value / all.value) * 100 : null,
  };
}

// Daily bars (people who opened for the first time that day) with the running share of the total.
export function flowDays(days) {
  const total = days.reduce((sum, d) => sum + d.count, 0);
  let run = 0;
  return days.map((d) => {
    run += d.count;
    return { ...d, total: run, share: total > 0 ? (run / total) * 100 : null };
  });
}

// How a campaign's links are shown: as lines up to LINK_BAR_MIN - 1 links, as a bar chart from there on.
export const linksAsBars = (links) => links.length >= FLOW.linkBarMin;
