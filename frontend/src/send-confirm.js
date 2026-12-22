// The pre-send confirmation (LST-48): what the window says for an answer of
// GET /api/campaigns/:id/preflight. Everything here returns i18n keys with their params;
// the component translates. The functions do not read the clock or the browser unless
// they are asked to, so they can be tested.
// The extension is for the node tests, which do not resolve without it.
// eslint-disable-next-line import/extensions
import { trackingConfirmLines } from './tracking-check.js';

const K = 'campaigns.sendConfirm';

const RANK = {
  block: 0, warn: 1, ok: 2, info: 3,
};

const pad = (n) => String(n).padStart(2, '0');

// "UTC", "UTC+9", "UTC+5:30", "UTC-5" for an offset in minutes.
export const offsetLabel = (minutes) => {
  if (minutes === 0) return 'UTC';
  const abs = Math.abs(minutes);
  const h = Math.floor(abs / 60);
  const m = abs % 60;
  return `UTC${minutes < 0 ? '-' : '+'}${h}${m ? `:${pad(m)}` : ''}`;
};

// A moment as the wall clock of a time zone shows it. tz: an IANA name, or undefined for
// the one of this browser.
export const zonedParts = (date, tz, lang = 'ko') => {
  const dtf = new Intl.DateTimeFormat('en-US', {
    timeZone: tz, hourCycle: 'h23', year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit',
  });
  const p = {};
  dtf.formatToParts(date).forEach(({ type, value }) => { p[type] = value; });
  const weekday = new Intl.DateTimeFormat(lang, { timeZone: tz, weekday: 'short' }).format(date);
  // The offset is what the wall clock reads minus the real moment (seconds dropped on both sides).
  const wall = Date.UTC(+p.year, +p.month - 1, +p.day, +p.hour, +p.minute);
  const offset = Math.round((wall - Math.floor(date.getTime() / 60000) * 60000) / 60000);
  return {
    year: p.year, month: p.month, day: p.day, hour: p.hour, minute: p.minute, weekday, offset,
  };
};

// "2026-11-20 (금) 09:00" with the zone name and its offset ("Asia/Seoul", "UTC+9").
export const scheduleDisplay = (iso, { tz, lang = 'ko' } = {}) => {
  const date = new Date(iso);
  const z = zonedParts(date, tz, lang);
  const name = tz || Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
  return {
    text: `${z.year}-${z.month}-${z.day} (${z.weekday}) ${z.hour}:${z.minute}`,
    month: String(+z.month),
    day: String(+z.day),
    time: `${z.hour}:${z.minute}`,
    zone: name,
    offset: offsetLabel(z.offset),
    offsetMinutes: z.offset,
  };
};

// The time left to a moment, as days/hours/minutes. null when it is not ahead.
export const timeUntil = (iso, now) => {
  const ms = new Date(iso).getTime() - now.getTime();
  if (!(ms > 0)) return null;
  const total = Math.floor(ms / 60000);
  return { days: Math.floor(total / 1440), hours: Math.floor((total % 1440) / 60), minutes: total % 60 };
};

// The key for "in 1 day 3 hours" style text, by the largest unit that matters.
export const untilKey = (t) => {
  if (t.days > 0) return { key: `${K}.until.days`, params: t };
  if (t.hours > 0) return { key: `${K}.until.hours`, params: t };
  return { key: `${K}.until.minutes`, params: t };
};

// A text with **bold** and `code` marks as parts: {text, bold, code}.
export const richParts = (text) => text.split(/(\*\*.+?\*\*|`.+?`)/).filter((t) => t !== '').map((t) => {
  if (t.length > 4 && t.startsWith('**') && t.endsWith('**')) return { text: t.slice(2, -2), bold: true };
  if (t.length > 2 && t.startsWith('`') && t.endsWith('`')) return { text: t.slice(1, -1), code: true };
  return { text: t };
});

// A count as the new lines show it, with thousands separators (approved design S1: "18,240").
// The older lines keep their plain numbers.
export const countText = (n) => (typeof n === 'number' ? n.toLocaleString('en-US') : n);

// A length of time in seconds as hours, minutes and seconds ("1시간", "1분 30초").
export const durationText = (seconds, t) => {
  const s = Math.max(0, Math.round(Number(seconds) || 0));
  const parts = [];
  if (s >= 3600) parts.push(t(`${K}.duration.h`, { n: Math.floor(s / 3600) }));
  if (s % 3600 >= 60) parts.push(t(`${K}.duration.m`, { n: Math.floor((s % 3600) / 60) }));
  if (s % 60 || !parts.length) parts.push(t(`${K}.duration.s`, { n: s % 60 }));
  return parts.join(' ');
};

// At most this many attribute names are written in a line; the rest are "N more".
export const ATTRIB_NAMES_SHOWN = 5;

// The attributes a campaign reads, as one line part (LST-127): "`company`(회사) 1,204명 ·
// `follower`(팔로워 수) 136명". A standard attribute carries its label. counts: write the number
// of people with nothing in it (only those with some); guarded ones say they have a default.
export const attribNames = (items, more, { counts, t, te }) => {
  const shown = (items || []).filter((it) => !counts || it.guarded || it.n > 0);
  const name = (it) => {
    const label = `subscribers.standard.${it.key}`;
    return te(label) ? t(`${K}.attrib.label`, { key: it.key, label: t(label) }) : `\`${it.key}\``;
  };
  const parts = shown.slice(0, ATTRIB_NAMES_SHOWN).map((it) => {
    if (it.guarded) return t(`${K}.attrib.guarded`, { name: name(it) });
    if (counts) return t(`${K}.attrib.count`, { name: name(it), n: countText(it.n) });
    return name(it);
  });
  const rest = Math.max(0, shown.length - ATTRIB_NAMES_SHOWN) + (more || 0);
  if (rest > 0) parts.push(t(`${K}.attrib.more`, { n: countText(rest) }));
  return parts.join(' · ');
};

// The params of the new lines (LST-127) are written out here: the numbers with separators, the
// attribute names, the parts of the skips. key is the key to show.
const newLine = (c, p, key, tr) => {
  const NUMS = ['n', 'k', 'used', 'mails', 'others', 'total', 'limit', 'over', 'left', 'scheduled', 'cairn', 'max'];
  const q = { ...p };
  NUMS.forEach((f) => { if (f in q) q[f] = countText(q[f]); });
  let k = key;
  switch (c.key) {
    case 'attribs.missing':
    case 'attribs.uncounted':
      q.keys = attribNames(p.items, p.more, { ...tr, counts: c.level === 'warn' });
      delete q.items;
      break;
    case 'subject.novalue':
    case 'header.novalue':
      if (!p.key) k = `${K}.check.${c.key}Any.${c.level}`;
      break;
    case 'render.skip':
      break;
    case 'skips.recorded': {
      const parts = [];
      if (p.render > 0) parts.push(tr.t('campaigns.sendSkips.render', { n: countText(p.render) }));
      if (p.send > 0) parts.push(tr.t('campaigns.sendSkips.send', { n: countText(p.send) }));
      q.parts = parts.join(', ');
      if (p.minimum) k = `${K}.check.skips.recordedMinimum.${c.level}`;
      break;
    }
    case 'quota.over':
      if (!(p.max > 0)) k = `${K}.check.quota.overNoPause.${c.level}`;
      break;
    case 'window.limit':
      q.duration = durationText(p.seconds, tr.t);
      break;
    default:
      // The other new lines (quota.ok, quota.scheduled, …) take their params as they are, with
      // the numbers written out above.
      break;
  }
  return { key: k, params: q };
};

const NEW_LINES = ['attribs.', 'subject.novalue', 'header.novalue', 'render.', 'skips.recorded', 'quota.', 'window.limit'];

// Without a translator (the node tests of the older lines) a text is its key and params.
const plainTr = {
  t: (key, params) => (params ? `${key}${JSON.stringify(params)}` : key),
  te: () => false,
};

const checkLine = (c, pf, tr = plainTr) => {
  const p = { ...(c.params || {}) };
  let key = `${K}.check.${c.key}.${c.level}`;
  if (NEW_LINES.some((pre) => c.key.startsWith(pre))) {
    const l = newLine(c, p, key, tr);
    if (l) {
      return {
        key: l.key, params: l.params, level: c.level, name: c.key,
      };
    }
  }
  if (c.key === 'recipients.zero' && c.level === 'warn') {
    key = `${K}.check.recipients.zero.${pf.mode === 'resume' ? 'resume' : 'optin'}`;
  }
  // The recent-send rule is applied by the sender (LST-65): who it leaves out, who it left out
  // already when resuming, and the rule on with nobody to leave out.
  if (c.key === 'recent.applied') {
    if (p.held > 0 || pf.mode === 'resume' || pf.resumed) {
      // Who it left out already stays out; who is newly caught is left out when it goes on.
      const kind = (p.held > 0 ? 'held' : '') + (p.fresh > 0 ? 'Fresh' : '');
      key = `${K}.check.recent.applied.resume${{ held: 'Held', Fresh: 'Fresh', heldFresh: 'Both' }[kind] || 'None'}`;
    } else if (p.excluded > 0 && !['all', 'team', 'campaigns'].includes(p.scope)) {
      key = `${K}.check.recent.applied.scopeUnavailable`;
    } else {
      key = `${K}.check.recent.applied.${p.excluded > 0 ? p.scope : 'none'}`;
    }
  }
  if (c.key === 'unsubscribe.missing') p.tag = '{{ UnsubscribeURL }}';
  // LST-126: the mail is over the size limit. The line is the text the API refuses with.
  if (c.key === 'size.exceeded') key = 'campaigns.size.exceeded';
  // The size could not be checked (a file that cannot be read): the start refuses it the same way.
  if (c.key === 'size.failed') key = 'campaigns.size.failed';
  return {
    key, params: p, level: c.level, name: c.key,
  };
};

// The lines under "checks before sending", the blocking ones first, then the warnings and
// the passed ones; within a level the order of the server and then of the tracking check.
// tr: {t, te} of vue-i18n, to write the names and parts inside the new lines (LST-127).
export const checkLines = (pf, tr = plainTr) => {
  const lines = (pf.checks || []).map((c) => checkLine(c, pf, tr));

  // Tracking (LST-44): its own report decides, with its own texts. A line that says it is
  // tracked only appears for what is tracked: a plain text mail records no views, a link
  // that is not there records no clicks.
  if (pf.tracking) {
    const t = pf.tracking;
    const warn = trackingConfirmLines(t);
    warn.forEach((l) => lines.push({
      key: l.key, params: l.params || {}, level: 'warn', name: 'tracking', raw: true,
    }));
    const line = (level, key) => lines.push({
      key: `${K}.check.tracking.${key}`, params: {}, level, name: 'tracking',
    });
    if (t.state !== 'off') {
      const viewOn = t.view === 'manual' || t.view === 'auto';
      if (t.view === 'unsupported') line('info', 'viewUnsupported');
      else if (t.view === 'n/a') line('info', 'notApplicable');
      if (!warn.length) {
        if (viewOn && t.links.total > 0) line('ok', 'ok');
        else if (viewOn) line('ok', 'viewOnly');
        else if (t.view === 'unsupported' && t.links.total > 0 && t.links.untracked === 0) line('ok', 'clickOnly');
      }
    }
  } else {
    lines.push({
      key: `${K}.check.tracking.failed`, params: { error: pf.trackingError || '' }, level: 'warn', name: 'tracking',
    });
  }

  return lines
    .map((l, i) => ({ l, i }))
    .sort((a, b) => (RANK[a.l.level] - RANK[b.l.level]) || (a.i - b.i))
    .map(({ l }) => l);
};

// A number of bytes in MB (1,000,000 bytes) with d decimals, rounded half up: "53.6MB" (LST-126).
export const mbText = (n, d = 1) => {
  const scale = 10 ** d;
  const step = 1000000 / scale;
  const q = Math.floor((Math.max(0, Number(n) || 0) + step / 2) / step);
  return `${Math.floor(q / scale).toLocaleString('en-US')}.${String(q % scale).padStart(d, '0')}MB`;
};

// A size and its limit in MB with one decimal (approved design v1). A size over the limit that
// would read the same as the limit gets more decimals: it never reads as equal or smaller. The
// server writes its texts the same way.
export const sizeMB = (size, limit) => {
  let d = 1;
  while (d < 6 && size > limit && mbText(size, d) === mbText(limit, d)) d += 1;
  return { size: mbText(size, d), limit: mbText(limit, d) };
};

// The size section of the window (LST-126): shown when the sender stopped the campaign for its size
// before, with what is true now beside it. null when there is no such block.
export const sizeSection = (pf) => {
  const last = pf.lastSizeBlock;
  if (!last) return null;
  const cur = pf.currentSize && pf.currentSize.applies ? pf.currentSize : null;
  let now = 'unknown';
  if (cur) now = cur.exceeded ? 'exceeded' : 'ok';
  return {
    last: {
      blockedAt: last.blockedAt,
      phaseKey: `campaigns.size.phase.${last.phase}`,
      message: last.message,
    },
    now,
    current: cur ? { size: cur.estimatedBytes, limit: cur.limitBytes } : null,
  };
};

// Use the same progress figures in the label and the bar.
export const sendProgress = (pf) => ({
  sent: pf.sentIsMinimum ? `≥${pf.sent}` : pf.sent,
  total: Math.max(pf.toSend, pf.sent),
});

// The whole window for an answer: title, button, whether it can be confirmed, the lines.
export const sendConfirmModel = (pf, {
  tz, lang = 'ko', now = new Date(), tr = plainTr,
} = {}) => {
  const resume = pf.mode === 'resume';
  const schedule = pf.mode === 'schedule';
  // LST-67: a campaign that is already scheduled, read again after it was saved. Nothing is asked
  // for: the window says what the send will be and the person keeps or undoes the schedule.
  const scheduled = pf.mode === 'scheduled';
  // A scheduled campaign that was sent from before (paused, then scheduled again) goes on after
  // its checkpoint: its people are the ones left, as for a resume (LST-67 review).
  const left = resume || !!pf.resumed;
  const n = left ? pf.remaining : (pf.willSend ?? pf.recipients);
  // Keep the count visible on an unscheduled continuation too: its immediate-start
  // preflight still reports people excluded by the locked recent-send rule.
  const recent = pf.recent && pf.recent.excluded > 0
    && (pf.recent.enabled || pf.recent.heldInAudience > 0) ? pf.recent : null;
  const all = checkLines(pf, tr);
  const blocked = all.some((c) => c.level === 'block');
  // LST-123: the Cairn sender sends this campaign. Nothing is started here: that is the only line
  // (no count, no tracking), with its own title.
  const cairn = all.some((c) => c.level === 'block' && c.name === 'cairn.sending');
  // Nobody to send to (approved design A5): the reason is the only line. Otherwise (a From the
  // send refuses) every line stays, the blocking one first: the rest is to be fixed too (A2).
  const nobody = all.some((c) => c.level === 'block' && (c.name === 'recipients.zero' || c.name === 'lists.none'));
  let checks = nobody ? all.filter((c) => c.level === 'block') : all;
  if (cairn) checks = all.filter((c) => c.name === 'cairn.sending');
  const warnings = cairn ? 0 : all.filter((c) => c.level === 'warn').length;
  // A paused campaign with a send time is scheduled by the status change, not sent at once.
  const timed = (schedule || scheduled || resume) && pf.sendAt;
  const when = timed ? scheduleDisplay(pf.sendAt, { tz, lang }) : null;
  const until = timed ? timeUntil(pf.sendAt, now) : null;

  let title;
  if (blocked) {
    let why = 'zero';
    if (cairn) why = 'cairn';
    else if (checks.some((c) => c.name === 'lists.none')) why = 'noList';
    else if (checks.some((c) => c.name === 'from.refused')) why = 'fromRefused';
    else if (checks.some((c) => c.name === 'size.exceeded') && !checks.some((c) => c.name === 'recipients.zero')) why = 'size';
    title = { key: `${K}.title.${why}`, params: {} };
  } else if (resume && when && until) {
    title = {
      key: `${K}.title.resumeAt`,
      params: {
        n, month: when.month, day: when.day, time: when.time,
      },
    };
  } else if (resume) {
    title = { key: `${K}.title.resume`, params: { n } };
  } else if ((schedule || scheduled) && when) {
    title = {
      key: `${K}.title.${scheduled ? 'scheduled' : 'schedule'}`,
      params: {
        n, month: when.month, day: when.day, time: when.time,
      },
    };
  } else {
    title = { key: `${K}.title.start`, params: { n } };
  }

  let sub;
  if (blocked) sub = { key: `${K}.sub.blocked`, params: {} };
  else if (warnings) sub = { key: `${K}.sub.warn`, params: { n: warnings } };
  else if (resume && when && until) sub = { key: `${K}.sub.resumeAt`, params: {} };
  else sub = { key: `${K}.sub.${pf.mode}`, params: {} };
  if (scheduled && warnings && !blocked) sub = { key: `${K}.sub.scheduledWarn`, params: { n: warnings } };

  // The window of a scheduled campaign has one way on: it stays scheduled (the other button
  // takes the schedule off). No "anyway": nothing is being started here.
  let confirmKey = scheduled
    ? `${K}.review.keep`
    : `${K}.${warnings && !blocked ? 'confirmAnyway' : 'confirm'}.${pf.mode}`;
  if (!scheduled && checks.some((c) => c.level === 'block' && (c.name.startsWith('recent.') || c.name === 'cairn.sending'))) {
    confirmKey = `${K}.confirm.blocked`;
  }
  const targetStatus = schedule ? 'scheduled' : 'running';
  const asOf = pf.asOf ? new Date(pf.asOf) : null;

  return {
    mode: pf.mode,
    targetStatus: scheduled ? null : targetStatus,
    count: n,
    title,
    sub,
    confirm: { key: confirmKey, params: { n } },
    // A scheduled campaign is already saved: the window has nothing to disable.
    disabled: blocked && !scheduled,
    blocked,
    warnings,
    checks,
    when,
    until,
    // The browser's clock differs from Korea: say what the time is there (LST-50 fixes the
    // input to Korean time; then this stays empty).
    other: when && when.offsetMinutes !== 540
      ? scheduleDisplay(pf.sendAt, { tz: 'Asia/Seoul', lang })
      : null,
    overlap: pf.overlap || 0,
    excluded: pf.excluded || 0,
    zero: !cairn && !resume && n === 0 && !recent,
    cairn,
    // The rule leaves out some of the recipients: the line that sums it up (null when none).
    recent,
    asOf,
    // LST-126: the last time the sender stopped the campaign for its size (the past), and the size
    // now; the window shows both when there is a past block, apart from each other.
    size: sizeSection(pf),
  };
};

// What a reading of the checks shows, to tell whether a new reading differs from the one on
// screen. Not the times of the reading itself, nor the passed send time that the window adds
// on its own a few seconds early.
// A part of the envelope that varies between mails (a subject with the campaign's change time,
// Date) is rendered anew at each reading: its value is not compared, only that it varies (LST-48
// review: such a subject never sent). Only those parts, Cc and Bcc apart: a fixed Bcc beside a
// varying subject or Cc is still compared (LST-48 review: a changed SMTP Bcc went out unseen).
export const fingerprint = (pf) => {
  const v = new Set(pf.varies || []);
  const keep = (part, value) => (v.has(part) ? null : value);
  const progress = pf.mode === 'resume' ? [pf.sent, pf.sentIsMinimum, pf.toSend] : null;
  return JSON.stringify([
    pf.mode, pf.sendAt, pf.sendTz, pf.subjectNote, [...v].sort(), pf.senderPerSubscriber,
    keep('subject', pf.subject), keep('from', pf.fromEmail), keep('reply_to', pf.replyTo),
    // Each header's own list: the merged list drops an address of the Bcc that the Cc also has.
    keep('cc', (pf.copyLists || {}).cc), keep('bcc', (pf.copyLists || {}).bcc),
    pf.recipients, pf.remaining, pf.willSend, pf.recent, progress,
    (pf.lists || []).map((l) => [l.id, l.name, l.count, l.deleted]),
    (pf.checks || []).filter((c) => c.key !== 'schedule.past')
      .map((c) => {
        // The addresses are compared above, kind by kind; the line itself by its count.
        if (c.key === 'mail.copies') return [c.key, c.level, v.has('cc') || v.has('bcc') ? null : c.params];
        if (c.key === 'from.placeholder') return [c.key, c.level, keep('from', c.params)];
        // LST-127: the quota moves with every mail anyone sends; only whether it fits is compared.
        if (c.key.startsWith('quota.') || c.key === 'window.limit') return [c.key, c.level];
        return [c.key, c.level, c.params];
      }),
    pf.tracking ? [pf.tracking.state, pf.tracking.view, pf.tracking.links && pf.tracking.links.untracked] : null,
    pf.trackingError || '',
    // LST-126: whether the mail is over the limit now (the size itself is in the check's line).
    pf.currentSize ? !!pf.currentSize.exceeded : null, !!pf.sizeError,
  ]);
};

// Where in the mail a render error is, as a text: "본문 1행", "Subject 헤더" (LST-127).
export const skipWhere = (r, t) => {
  const part = r.part === 'header'
    ? t(`${K}.part.header`, { name: r.header || '' })
    : t(`${K}.part.${r.part || 'body'}`);
  return r.line > 0 ? t(`${K}.where`, { part, line: r.line }) : part;
};

// The line after the notice's title: "· 지금까지 확정된 수 · 마지막 기록 오늘 13:20" (approved design
// ⑤-2). at is when the last record was written (null: none), now the time to compare it with, in
// the browser's zone.
export const skipMeta = (sofar, at, now, t) => {
  const pad = (n) => String(n).padStart(2, '0');
  const parts = [];
  if (sofar) parts.push(t('campaigns.sendSkips.sofar'));
  if (at) {
    const hm = `${pad(at.getHours())}:${pad(at.getMinutes())}`;
    const md = `${pad(at.getMonth() + 1)}-${pad(at.getDate())}`;
    let time = `${at.getFullYear()}-${md} ${hm}`;
    if (at.getFullYear() === now.getFullYear()) time = `${md} ${hm}`;
    if (at.toDateString() === now.toDateString()) time = t('campaigns.sendSkips.today', { time: hm });
    parts.push(t('campaigns.sendSkips.lastAt', { time }));
  }
  return parts.map((p) => `· ${p}`).join(' ');
};

// The people a campaign's send passed over (GET /api/campaigns/:id send_skips) as the campaign
// page writes them: the head, whether it is a running count, the rows ({label, text}) and the
// help lines. null when there is nothing to say.
export const skipNotice = (s, status, t) => {
  if (!s || !(s.total > 0)) return null;
  const sofar = status === 'paused' || status === 'running';
  const rows = (s.reasons || []).filter((r) => r.n > 0).map((r) => {
    const n = countText(r.n);
    if (r.kind === 'render') {
      if (r.other) return { label: t('campaigns.sendSkips.otherRender', { n }), text: '' };
      const where = skipWhere(r, t);
      return {
        label: t('campaigns.sendSkips.render', { n }),
        text: r.func ? t('campaigns.sendSkips.call', { func: r.func, where }) : t('campaigns.sendSkips.at', { where }),
      };
    }
    if (r.other) return { label: t('campaigns.sendSkips.otherSend', { n }), text: '' };
    return { label: t('campaigns.sendSkips.send', { n }), text: [r.code || '', r.text || ''].join(' ').trim() };
  });
  const help = [t('campaigns.sendSkips.help')];
  if (sofar) help[0] = t('campaigns.sendSkips.helpRunning');
  if (s.minimum) help.push(t('campaigns.sendSkips.helpMinimum'));
  return {
    title: t(`campaigns.sendSkips.${s.minimum ? 'titleMinimum' : 'title'}`, { n: countText(s.total) }),
    sofar,
    rows,
    help: help.join(' '),
  };
};
