// Statistics dashboard (LST-64). The first part pins the screen with fixed API answers (the
// numbers are synthetic); the last test runs against the real server of the CI.
const NOW = new Date('2026-11-25T00:05:00Z').getTime(); // 11-25 09:05 KST (Wednesday)
const day = (n) => new Date(NOW - n * 86400000).toISOString();

// Lines a block of text takes, and the words inside it that break across lines (LST-85).
const textLines = (el) => {
  const range = el.ownerDocument.createRange();
  range.selectNodeContents(el);
  return new Set([...range.getClientRects()].map((r) => Math.round(r.top))).size;
};
const splitWords = (el) => {
  const doc = el.ownerDocument;
  const broken = [];
  const walker = doc.createTreeWalker(el, NodeFilter.SHOW_TEXT);
  let node = walker.nextNode();
  while (node) {
    const re = /\S+/g;
    let m = re.exec(node.textContent);
    while (m) {
      const range = doc.createRange();
      range.setStart(node, m.index);
      range.setEnd(node, m.index + m[0].length);
      const tops = new Set([...range.getClientRects()].map((r) => Math.round(r.top)));
      if (tops.size > 1) broken.push(m[0]);
      m = re.exec(node.textContent);
    }
    node = walker.nextNode();
  }
  return broken;
};

const camp = (o = {}) => ({
  id: 1,
  name: 'Synthetic',
  subject: 'Synthetic subject',
  status: 'finished',
  started_at: day(10),
  sent: 1000,
  to_send: 1000,
  lists_n: 1,
  team_tags: ['팀:가'],
  viewers: 400,
  clickers: 80,
  hard: 10,
  soft: 10,
  complaint: 0,
  ledger_rows: 1000,
  overlap30: 20,
  tracking_off: false,
  followup_of: null,
  own: true,
  lists: [{ id: 1, name: '내 리스트' }],
  ...o,
});

const mine = [
  camp({ id: 10, name: 'Mine A', clickers: 80, started_at: day(30) }),
  camp({ id: 11, name: 'Mine B', clickers: 90, started_at: day(20) }),
  camp({ id: 12, name: 'Mine C', clickers: 100, started_at: day(12) }),
  camp({ id: 13, name: 'Mine fresh', clickers: 300, started_at: day(1) }),
  camp({ id: 14, name: 'Mine untracked', tracking_off: true, clickers: 0, viewers: 0, started_at: day(15) }),
];
const other = [
  camp({ id: 20, name: 'Other A', subject: 'Other team subject', team_tags: ['팀:나'], own: false, lists: undefined, hard: 40, soft: 10, clickers: 40, started_at: day(25) }),
  camp({ id: 21, name: 'Other B', team_tags: ['팀:나'], own: false, lists: undefined, hard: 40, soft: 10, clickers: 50, started_at: day(18) }),
  camp({ id: 22, name: 'Other C', team_tags: ['팀:나'], own: false, lists: undefined, hard: 40, soft: 10, clickers: 45, started_at: day(9) }),
  camp({ id: 23, name: 'Small team', team_tags: ['팀:다'], own: false, lists: undefined, sent: 71, clickers: 8, hard: 3, soft: 0, complaint: 1, started_at: day(5) }),
  camp({ id: 24, name: 'Running now', status: 'running', team_tags: ['팀:가'], sent: 300, to_send: 900, started_at: day(0) }),
];

const answer = (campaigns) => ({
  data: {
    generated_at: new Date(NOW).toISOString(),
    my_team: '팀:가',
    teams: [{ name: '가', tag: '팀:가', lists: 2 }, { name: '나', tag: '팀:나', lists: 1 }, { name: '다', tag: '팀:다', lists: 1 }, { name: '라', tag: '팀:라', lists: 3 }],
    campaigns,
  },
});

const stub = ({ cur = [...mine, ...other], prev = [], recipientTracked = true, overlapTotals = [{ id: 0, team: '', recipients: 200, overlap30: 200, overlap7: 200 }] } = {}) => {
  cy.intercept('GET', '/api/stats/campaigns*', (req) => {
    const from = new Date(req.query.from).getTime();
    // The first call is the period, the second the period before it.
    if (req.query.overlap === 'true') {
      const perCampaign = cur.filter((c) => c.sent > 0 && c.status === 'finished').map((c) => ({
        id: c.id, ledger_rows: c.ledger_rows, overlap30: c.overlap30, overlap7: 10,
      }));
      req.reply({ data: [...perCampaign, ...overlapTotals] });
      return;
    }
    const previous = from < NOW - 100 * 86400000;
    req.reply(previous && prev === null ? { statusCode: 503 } : answer(previous ? prev : cur));
  }).as('stats');
  cy.intercept('GET', '/api/stats/recipients*', (req) => {
    const by = req.query.by;
    const groups = by === 'age'
      ? [{ key: 'new7', sent: 1500, recipients: 1500, opened: 300, clicked: 60, bounced: 60 }, { key: 'older', sent: 4000, recipients: 4000, opened: 1800, clicked: 400, bounced: 40 }]
      : [{ key: 'KR', sent: 4000, recipients: 4000, opened: 1800, clicked: 380, bounced: 50 }, { key: '__other__', sent: 20, recipients: 20, opened: 5, clicked: 1, bounced: 0 }];
    req.reply({ data: ['', '__none__'].flatMap((team) => groups.map((group) => ({
      team, ...group,
      tracked_sent: recipientTracked ? group.sent : 0,
      tracked_recipients: recipientTracked ? group.recipients : 0,
      opened: recipientTracked ? group.opened : 0,
      clicked: recipientTracked ? group.clicked : 0,
    }))) });
  });
};

// The login form redirects through a new document. Install the clock on the
// authenticated visit so the page creates its first requests with the fixed date.
const visitWithFixedClock = (url = '/admin') => {
  cy.loginAndVisit('/admin/lists');
  cy.clock(NOW, ['Date']);
  cy.visit(url);
  cy.window().then((win) => expect(win.Date.now()).to.equal(NOW));
};

describe('Statistics dashboard (fixed answers)', () => {
  it('shows the team table first, with the baselines, small samples and teams that sent nothing', () => {
    stub();
    visitWithFixedClock();
    cy.wait('@stats');

    cy.get('[data-cy=stats-teams]').should('contain', 'Team comparison');
    // The first block on the page is the team table.
    cy.get('[data-cy=stats-summary]').should('contain', '가 click rate');
    // Team 가: 3 campaigns count (fresh, untracked and running are left out of the rates).
    cy.get('[data-cy="team-row-팀:가"]').should('contain', 'My team').and('contain', '3 counted in rates')
      .and('contain', '1 still collecting').and('contain', '1 untracked');
    cy.get('[data-cy="team-row-팀:가"]').should('contain', '9.0%'); // 270 / 3000
    // Team 나: bounce 5.0% is over the 2% line, shown with the warning mark.
    cy.get('[data-cy="team-row-팀:나"]').find('.st-over').should('contain', '5.0%').and('contain', '⚠');
    // A team with too few messages is grey and says so; a team without sends is a "no sends" row.
    cy.get('[data-cy="team-row-팀:다"]').should('contain', 'Small sample');
    cy.get('[data-cy="team-row-팀:라"]').should('contain', 'No sends').and('contain', '3 lists');
    cy.get('[data-cy=team-row-all]').should('contain', 'All teams');
    // The old 30-day charts are gone.
    cy.contains('Campaign views').should('not.exist');
  });

  // LST-81: a long subject used to take the whole width, the last column shrank to one letter and the
  // Korean links broke after every letter. The link words are Korean here as on the production screen.
  it('keeps the row actions on one line next to a long campaign name and subject', () => {
    cy.intercept('GET', '/api/lang/*', (req) => req.continue((res) => {
      Object.assign(res.body.data, { 'stats.analyze': '분석', 'globals.buttons.clone': '복제', 'stats.followupAction': '후속 메일' });
    }));
    const long = camp({
      id: 15, name: `${'아주 긴 캠페인 이름 '.repeat(10)}끝`, subject: `${'A very long subject line '.repeat(8)}end`, started_at: day(11),
    });
    stub({ cur: [...mine, long, ...other] });
    cy.viewport(1680, 900);
    visitWithFixedClock();
    cy.wait('@stats');

    // Lines the text of an element takes.
    const lines = (el) => {
      const range = el.ownerDocument.createRange();
      range.selectNodeContents(el);
      return new Set([...range.getClientRects()].map((r) => Math.round(r.top))).size;
    };
    const check = (stacked) => {
      cy.get('[data-cy=camp-row-15] td').last().find('a').should('have.length', 3).then(($links) => {
        expect([...$links].map((a) => a.textContent.trim())).to.deep.equal(['분석', '복제', '후속 메일']);
        [...$links].forEach((a) => expect(lines(a), a.textContent).to.equal(1));
        const tops = new Set([...$links].map((a) => Math.round(a.getBoundingClientRect().top)));
        expect(tops.size).to.equal(stacked ? 3 : 1);
      });
      cy.get('[data-cy=stats-campaigns] tbody a').each(($a) => expect(lines($a[0]), $a.text()).to.equal(1));
      // The long name and subject wrap inside their own column; the figures next to them do not.
      cy.get('[data-cy=camp-row-15] td').first().then(($td) => {
        expect($td[0].getBoundingClientRect().width).to.be.at.least(240);
        expect($td[0].scrollWidth).to.be.at.most($td[0].clientWidth);
        expect(lines($td.find('[data-cy=campaign-subject]')[0])).to.be.greaterThan(1);
      });
      cy.get('[data-cy=camp-row-15] td').eq(1).then(($td) => expect(lines($td[0])).to.equal(1));
      // LST-85: an English header may wrap onto two or three lines. A word may not break in the middle.
      cy.get('[data-cy=stats-teams] thead .lab, [data-cy=stats-campaigns] thead .lab').each(($lab) => {
        expect(splitWords($lab[0]), $lab.text()).to.deep.equal([]);
      });
    };
    check(false);
    // A laptop and a narrow window: one link a line, still no link broken.
    cy.viewport(1280, 900);
    check(true);
    cy.viewport(900, 900);
    check(true);
  });

  it('opens the "?" bubble inside the screen, one item a line, above the "?" when there is room', () => {
    stub();
    cy.viewport(1280, 900);
    visitWithFixedClock();
    cy.wait('@stats');
    const inside = ($bubble) => {
      const box = $bubble[0].getBoundingClientRect();
      expect(box.left).to.be.at.least(0);
      expect(box.right).to.be.at.most($bubble[0].ownerDocument.documentElement.clientWidth);
      return box;
    };

    // The last column: a bubble centred on the "?" would leave the screen on the right.
    cy.get('[data-cy=stats-teams] thead th').last().find('[data-cy=help-complaint]').as('edge');
    cy.get('@edge').find('button').scrollIntoView({ offset: { top: -400, left: 0 } }).focus();
    cy.get('@edge').find('.tooltip-content').should('be.visible').then(($bubble) => {
      inside($bubble);
      expect($bubble.css('text-align')).to.match(/left|start/);
      expect($bubble.css('word-break')).to.equal('keep-all');
    });
    // Name, meaning, then a labelled line each for the formula, the comparison and the sample.
    cy.get('@edge').find('.st-help-name').should('have.text', 'Complaint rate');
    cy.get('@edge').find('.st-help-label').should('have.length', 3).then(($labels) => {
      expect([...$labels].map((l) => l.textContent)).to.deep.equal(['Formula', 'Compared with', 'Minimum sample']);
      const tops = new Set([...$labels].map((l) => Math.round(l.getBoundingClientRect().top)));
      expect(tops.size).to.equal(3);
    });

    // Above the "?" (the figures it explains are under it); below only when the top of the screen is too near.
    cy.get('[data-cy=card-age] [data-cy=help-click]').as('card');
    cy.get('@card').find('button').scrollIntoView({ offset: { top: -400, left: 0 } }).focus();
    cy.get('@card').find('.tooltip-content').should('be.visible').then(($bubble) => {
      const button = $bubble.closest('[data-cy=help-click]').find('button')[0].getBoundingClientRect();
      expect(inside($bubble).bottom).to.be.at.most(button.top);
    });
    cy.get('[data-cy=card-weekday] [data-cy=help-click]').as('top');
    cy.get('@top').find('button').scrollIntoView({ offset: { top: -70, left: 0 } }).focus();
    cy.get('@top').find('.tooltip-content').should('be.visible').then(($bubble) => {
      const button = $bubble.closest('[data-cy=help-click]').find('button')[0].getBoundingClientRect();
      expect(inside($bubble).top).to.be.at.least(button.bottom);
    });

    // A phone: the bubble is as wide as the screen allows.
    cy.viewport(390, 800);
    cy.get('[data-cy=card-length] [data-cy=help-click]').as('phone');
    cy.get('@phone').find('button').scrollIntoView({ offset: { top: -400, left: 0 } }).focus();
    cy.get('@phone').find('.tooltip-content').should('be.visible').then(($bubble) => {
      expect(inside($bubble).width).to.be.at.most(390 - 24);
    });
  });

  it('explains the figures with a "?" and folds the definitions', () => {
    stub();
    visitWithFixedClock();
    cy.wait('@stats');
    cy.get('[data-cy=help-click]').first().trigger('mouseenter', { force: true });
    cy.contains('Share of recipients who clicked a link at least once').should('exist');
    cy.get('[data-cy=defs-table]').should('not.exist');
    cy.get('[data-cy=defs-link]').click({ force: true });
    cy.get('[data-cy=defs-table]').should('contain', 'In one line').and('contain', 'Small sample');
    // Formula and minimum sample are in the opened row only.
    cy.get('[data-cy=defs-table]').should('not.contain', 'Minimum sample · 200 sends per campaign');
    cy.get('[data-cy=def-click]').click();
    cy.get('[data-cy=defs-table]').should('contain', 'Minimum sample · 200 sends per campaign');
  });

  it('filters the campaigns by the team row and keeps other teams closed', () => {
    stub();
    visitWithFixedClock();
    cy.wait('@stats');
    cy.get('[data-cy=camp-more]').click(); // six rows are shown at first
    // Other teams: name and numbers only, no button to open; own campaigns have the buttons.
    cy.get('[data-cy=camp-row-20]').should('contain', 'Other A').and('contain', 'Other team subject').and('contain', 'Cannot open or clone').and('have.attr', 'data-own', 'false');
    cy.get('[data-cy=camp-row-20] a').should('not.exist');
    cy.get('[data-cy=camp-row-12] a').should('have.length', 3).then(($links) => {
      expect([...$links].map((link) => link.dataset.cy)).to.deep.eq([
        'result-analytics', 'result-clone', 'result-followup',
      ]);
    });
    // The fresh one says it is collecting and is not compared; the running one is left out.
    cy.get('[data-cy=camp-row-13]').should('contain', 'Collecting').and('contain', 'Not compared');
    cy.get('[data-cy=camp-row-24]').should('contain', 'Running');
    cy.get('[data-cy=camp-row-14]').should('contain', 'Not tracked').and('contain', 'Not 0%');
    // Own campaign compared with the median of its team (3 campaigns).
    cy.get('[data-cy=camp-row-12]').should('contain', '가 median 9.0%').and('not.contain', 'All teams median');
    cy.get('[data-cy=camp-row-23] .st-over').should('not.exist');

    cy.get('[data-cy="team-row-팀:나"]').find('button[aria-pressed=false]').focus().should('be.focused').click();
    cy.get('[data-cy=team-filter]').should('contain', '나');
    cy.get('[data-cy=camp-row-20]').should('exist');
    cy.get('[data-cy=camp-row-12]').should('not.exist');
    cy.location('search').should('include', 'team=');
    cy.get('[data-cy=stats-insights]').should('contain', 'recalculated from 나 only');
    cy.get('[data-cy=team-filter] a').click();
    cy.get('[data-cy=camp-row-12]').should('exist');
  });

  it('shows disabled periods and one cumulative card for a user without analytics access', () => {
    cy.intercept('GET', '/api/profile', (request) => {
      request.continue(({ body }) => {
        body.data.user_role = { id: 9, permissions: ['lists:get_all'] };
      });
    });
    cy.intercept('GET', '/api/dashboard/counts', {
      data: {
        updated_at: day(0), lists: { total: 14 }, subscribers: { total: 3437 }, campaigns: { total: 13 }, messages: 48320,
      },
    });
    cy.loginAndVisit('/');
    cy.get('[data-cy=stats-noperm]').should('be.visible');
    cy.get('[data-cy=period] button').should('have.length', 4).and('be.disabled');
    cy.get('.dashboard header').should('contain', 'From listmonk records').and('contain', '09:05 KST')
      .and('contain', 'may differ from the Slack alerts');
    cy.get('[data-cy=defs-link]').should('contain', 'Metric definitions').and('have.attr', 'aria-disabled', 'true');
    cy.get('[data-cy=counts-summary]').should('have.length', 1).and('contain', 'All-time totals')
      .and('contain', '14').and('contain', '3,437').and('contain', '13').and('contain', '48,320');
    cy.get('.dashboard').find('[data-cy=counts-toggle], [data-cy=lists], [data-cy=stats-teams]').should('not.exist');
  });

  // A failed counts request is not "0 lists, 0 subscribers": the card says it failed.
  it('does not show zeros when the counts cannot be loaded', () => {
    cy.intercept('GET', '/api/profile', (request) => {
      request.continue(({ body }) => {
        body.data.user_role = { id: 9, permissions: ['lists:get_all'] };
      });
    });
    cy.intercept('GET', '/api/dashboard/counts', { statusCode: 503, body: { message: 'down' } });
    cy.loginAndVisit('/');
    cy.get('[data-cy=counts-failed]').should('be.visible').and('contain', 'could not be loaded');
    cy.get('[data-cy=counts-summary]').should('not.contain', 'Lists').and('not.contain', '0');
  });

  // LST-73: the counts are company-wide, so a role that reads nothing across lists, subscribers
  // or campaigns does not get them (the server answers 403 as well, see the API spec below).
  it('shows no counts and asks for none for a user who reads nothing company-wide', () => {
    cy.intercept('GET', '/api/profile', (request) => {
      request.continue(({ body }) => {
        body.data.user_role = { id: 9, permissions: ['campaigns:get', 'subscribers:get'] };
      });
    });
    cy.intercept('GET', '/api/dashboard/counts').as('counts');
    cy.loginAndVisit('/');
    cy.get('[data-cy=stats-noperm]').should('be.visible');
    cy.get('[data-cy=counts-summary]').should('not.exist');
    cy.get('@counts.all').should('have.length', 0);
  });

  it('next-send cards count the groups that are too small and hide other teams\' lists', () => {
    stub();
    visitWithFixedClock();
    cy.wait('@stats');
    cy.get('[data-cy=card-list]').should('contain', '내 리스트').and('contain', 'Lists outside your access').and('contain', 'Bounce 2.0%');
    cy.get('[data-cy=card-weekday] [data-cy=concl-weekday]').should('contain', '3 campaigns');
    cy.get('[data-cy=card-age]').should('contain', 'New (within 7 days of sending)');
    // Country groups under 30 recipients are merged by the server. That group is not listed, and the card says
    // why: it was merged (LST-82: it used to be counted as "fewer than 200 tracked recipients").
    cy.get('[data-cy=card-country] .st-br').should('have.length', 1).and('contain', 'KR');
    cy.get('[data-cy=small-country]').should('not.exist');
    cy.get('[data-cy=merged-country]').should('have.text', 'Groups below 30 recipients are merged and left out (20 people)');
    cy.get('[data-cy=merged-age]').should('not.exist');
    cy.get('[data-cy=small-list]').should('not.exist');
    cy.get('[data-cy=card-followup]').should('contain', 'No campaigns have a completed follow-up yet');
    cy.get('[data-cy=insight-followup-start]').should('have.attr', 'href', '/admin/campaigns/10');
    cy.get('[data-cy=concl-age]').should('contain', '30 days or older')
      .and('contain', 'click rate -6.0%p').and('contain', 'bounce rate +3.0%p');
    cy.get('[data-cy=card-overlap]').should('contain', 'previous 30 days').and('contain', 'Previous 7 days');
    cy.get('[data-cy=card-overlap]').should('contain', 'campaigns, combined').and('contain', 'send records');
    cy.get('[data-cy=card-country]').should('contain', 'Bounce 1.3%');
    // No weekday has three campaigns: none is listed with a rate, the card counts them instead.
    cy.get('[data-cy=card-weekday]').should('not.contain', 'Bounce').and('not.contain', 'Small sample');
    cy.get('[data-cy=small-weekday]').should('contain', 'left out for a small sample (fewer than 3 campaigns or 1,000 tracked sends)');
    cy.get('[data-cy=card-length]').should('contain', 'Bounce');
    cy.get('[data-cy=stats-insights]').should('not.contain', '@');
    cy.contains('[data-cy=stats-insights] button', 'Country').click();
    cy.get('[data-cy=card-list]').should('not.exist');
    cy.get('[data-cy=insight-all]').click();
    cy.get('[data-cy=card-list]').should('exist');
  });

  // LST-81: lists with 71 and 139 sends stood at the top of the ranking with full bars, greyed as "small
  // sample", while the sentence above and "Highest" pointed at a row further down.
  it('leaves small samples out of the next-send lists and says how many', () => {
    const cur = [
      camp({ id: 40, lists: [{ id: 1, name: 'Big A' }], clickers: 126, started_at: day(10) }),
      camp({ id: 41, lists: [{ id: 2, name: 'Big B' }], clickers: 63, started_at: day(11) }),
      camp({ id: 42, lists: [{ id: 3, name: 'Tiny top' }], sent: 71, clickers: 40, started_at: day(12) }),
      camp({ id: 43, lists: [{ id: 4, name: 'Tiny second' }], sent: 139, clickers: 73, started_at: day(13) }),
    ];
    stub({ cur });
    visitWithFixedClock();
    cy.wait('@stats');
    // The list, the sentence above it and "Highest" are about the same two lists.
    cy.get('[data-cy=card-list] .st-br').should('have.length', 2);
    cy.get('[data-cy=card-list] .st-br').first().should('contain', 'Big A').and('contain', 'Click 12.6%').and('contain', 'Highest');
    cy.get('[data-cy=concl-list]').should('contain', 'Big A has the highest click rate at 12.6%');
    cy.get('[data-cy=card-list]').should('not.contain', 'Tiny').and('not.contain', 'Small sample').and('not.contain', '56.3%');
    cy.get('[data-cy=small-list]').should('have.text', '2 left out for a small sample (fewer than 200 tracked sends)');
    // Bars are drawn against the highest rate in the list: 12.6% is the full bar, 6.3% half of it.
    cy.get('[data-cy=card-list] .st-br .fl').then(($bars) => {
      expect($bars[0].style.width).to.equal('100%');
      expect(parseFloat($bars[1].style.width)).to.be.closeTo(50, 0.5);
    });
    // "Highest" stays in one piece.
    cy.get('[data-cy=card-list] .st-best').should(($best) => expect($best[0].getClientRects().length).to.equal(1));
    // One campaign on each of four days: no day may be compared. Days without sends stay as "No sends".
    cy.get('[data-cy=card-weekday] .st-br').should('have.length', 3).each(($row) => expect($row.text()).to.contain('No sends'));
    cy.get('[data-cy=card-weekday]').should('not.contain', 'Small sample');
    cy.get('[data-cy=small-weekday]')
      .should('have.text', '4 left out for a small sample (fewer than 3 campaigns or 1,000 tracked sends)');
  });

  it('compares eligible weekday and subject-length groups by click-rate difference', () => {
    const camps = [
      ...[7, 14, 21].map((d) => camp({
        id: d, started_at: day(d), clickers: 100, subject: 'Short',
      })),
      ...[6, 13, 20].map((d) => camp({
        id: d, started_at: day(d).replace('T00:', 'T11:'), clickers: 50, subject: 'A medium length subject line',
      })),
      camp({
        id: 10, started_at: day(10).replace('T00:', 'T05:'), clickers: 900,
        subject: 'An exceptionally long subject to exercise the small-sample state',
      }),
    ];
    stub({ cur: camps });
    visitWithFixedClock();
    [
      ['weekday', ['Wed', 'Thu']],
      ['length', ['20', '21']],
    ].forEach(([key, labels]) => {
      cy.get(`[data-cy=concl-${key}]`).should('contain', labels[0]).and('contain', labels[1])
        .and('contain', '+5.0%p');
    });
  });

  // LST-82: the time-of-day card (KST six-hour bands) is gone. Recipients are in many time zones and for most
  // of them the zone is not known, so the bands compared nothing a sender could act on.
  it('has no time-of-day card, and an odd last card takes the whole row', () => {
    const widths = () => cy.get('[data-cy=stats-insights] .st-ic').then(($cards) => {
      const grid = $cards[0].parentElement.getBoundingClientRect().width;
      return [...$cards].map((card) => Math.round((card.getBoundingClientRect().width / grid) * 100));
    });
    stub();
    visitWithFixedClock();
    cy.wait('@stats');
    cy.get('[data-cy=card-overlap] .st-br').should('exist');
    cy.get('[data-cy=card-hour]').should('not.exist');
    cy.get('[data-cy=stats-insights] .st-chips button').should('have.length', 8)
      .each(($chip) => expect($chip.text()).not.to.match(/time of day|six-hour/i));
    // Seven cards in two columns: the seventh is as wide as the grid, the others are half of it.
    cy.get('[data-cy=stats-insights] .st-ic').should('have.length', 7).last().should('have.attr', 'data-cy', 'card-followup');
    widths().then((w) => {
      expect(w[6]).to.equal(100);
      w.slice(0, 6).forEach((x) => expect(x).to.be.lessThan(50));
    });
    // One card picked with a chip is alone in the grid.
    cy.contains('[data-cy=stats-insights] .st-chips button', 'Country').click();
    cy.get('[data-cy=stats-insights] .st-ic').should('have.length', 1);
    widths().should('deep.equal', [100]);
    // One column: nothing to span.
    cy.viewport(1000, 900);
    cy.get('[data-cy=insight-all]').click();
    cy.get('[data-cy=stats-insights] .st-ic').should('have.length', 7);
    widths().then((w) => w.forEach((x) => expect(x).to.equal(100)));

    // Without a country card there are six: every card is half the grid.
    cy.viewport(1400, 950);
    cy.intercept('GET', '/api/stats/recipients*', (req) => req.reply({
      data: req.query.by === 'age'
        ? [{ team: '', key: 'older', sent: 4000, recipients: 4000, tracked_sent: 4000, tracked_recipients: 4000, opened: 1800, clicked: 400, bounced: 40 }]
        : [],
    }));
    cy.visit('/admin');
    cy.get('[data-cy=card-overlap] .st-br').should('exist');
    cy.get('[data-cy=card-country]').should('not.exist');
    cy.get('[data-cy=stats-insights] .st-ic').should('have.length', 6);
    widths().then((w) => w.forEach((x) => expect(x).to.be.lessThan(50)));
  });

  // LST-82: the merged group can hold hundreds of people. It is still not listed, and it is not a small sample.
  it('says that the merged recipient group is left out because it is merged', () => {
    const big = { team: '', sent: 4000, recipients: 4000, tracked_sent: 4000, tracked_recipients: 4000, opened: 1800, clicked: 380, bounced: 50 };
    stub();
    cy.intercept('GET', '/api/stats/recipients*', (req) => req.reply({
      data: req.query.by === 'country'
        ? [{ ...big, key: 'KR' }, { ...big, key: 'US', clicked: 300 },
          { ...big, key: 'PL', sent: 160, recipients: 150, tracked_sent: 160, tracked_recipients: 150, clicked: 62 },
          { ...big, key: '__other__', sent: 900, recipients: 850, tracked_sent: 900, tracked_recipients: 850, clicked: 70 }]
        : [{ ...big, key: 'older' }, { ...big, key: 'new7', clicked: 200 },
          { ...big, key: '__other__', sent: 40, recipients: 25, tracked_sent: 40, tracked_recipients: 25, clicked: 3 }],
    }));
    visitWithFixedClock();
    cy.get('[data-cy=card-country] .st-br').should('have.length', 2);
    cy.get('[data-cy=card-country]').should('not.contain', 'PL').and('not.contain', 'Other');
    // PL (150 people) is the one small sample; the 850 merged people are named on their own line.
    cy.get('[data-cy=small-country]').should('have.text', '1 left out for a small sample (fewer than 200 tracked recipients)');
    cy.get('[data-cy=merged-country]').should('have.text', 'Groups below 30 recipients are merged and left out (850 people)');
    cy.get('[data-cy=concl-country]').should('contain', 'KR has the highest click rate at 9.5%');
    // The address-age card is built the same way.
    cy.get('[data-cy=card-age] .st-br').should('have.length', 2);
    cy.get('[data-cy=small-age]').should('not.exist');
    cy.get('[data-cy=merged-age]').should('have.text', 'Groups below 30 recipients are merged and left out (25 people)');
  });

  it('uses no-team groups and the actual follow-up audience and combined denominator', () => {
    const followup = camp({
      id: 80, team_tags: [], followup_of: 70, followup_parent_sent: 2000,
      followup_condition: { open: 'any', click: 'any' }, combined_clickers: 120, combined_viewers: 550,
    });
    stub({ cur: [...mine, followup] });
    visitWithFixedClock();
    cy.get('[data-cy=team-row-__none__] button[aria-pressed=false]').click();
    cy.get('[data-cy=team-filter]').should('contain', 'No team');
    cy.get('[data-cy=camp-row-80]').within(() => {
      cy.get('[data-cy=result-clone]').should('exist');
      cy.get('[data-cy=result-followup]').should('not.exist');
    });
    cy.get('[data-cy=card-age]').should('contain', 'Unique recipients 1,500');
    cy.get('[data-cy=card-country]').should('contain', 'Unique recipients 4,000');
    // The original (#70) started before the period: its number and send count are known, its own rates are not.
    cy.get('[data-cy=followup-80] [data-cy=followup-original]').should('contain', '#70')
      .and('contain', 'Sent before the selected period').and('contain', '2,000 sent');
    cy.get('[data-cy=followup-80] [data-cy=followup-child]').should('contain', '#80 Synthetic')
      .and('contain', 'Audience: everyone who received the original');
    cy.get('[data-cy=followup-80] [data-cy=followup-result]').should('contain', 'With follow-up 6.0%')
      .and('contain', '120 unique clickers').and('contain', 'Open rate (reference) 27.5%')
      .and('contain', 'Widen the period').and('not.contain', '→');
    cy.get('[data-cy=card-followup]').should('not.contain', 'not respond');
  });

  // LST-82: "#72 ← #71" and four runs of figures did not say which campaigns these are, who got the second
  // mail or what it added. The same row is shown for a campaign of another team (results are public).
  it('names the original and the follow-up and says what the follow-up added, for every team', () => {
    const cur = [
      ...mine, ...other,
      camp({
        id: 81, name: 'Mine A reminder', started_at: day(26), sent: 600, clickers: 30, viewers: 120,
        followup_of: 10, followup_parent_sent: 1000, followup_condition: { open: 'any', click: 'no' },
        combined_clickers: 110, combined_viewers: 460,
      }),
      camp({
        id: 82, name: 'Other A reminder', team_tags: ['팀:나'], own: false, lists: undefined, started_at: day(21), sent: 700,
        clickers: 21, viewers: 140, followup_of: 20, followup_parent_sent: 1000, followup_condition: { open: 'no', click: 'no' },
        combined_clickers: 61, combined_viewers: 480,
      }),
    ];
    stub({ cur });
    visitWithFixedClock();
    cy.wait('@stats');
    cy.get('[data-cy=about-followup]').should('contain', 'How much a follow-up');
    cy.get('[data-cy=card-followup] [data-cy=help-followup]').should('exist');
    cy.get('[data-cy=card-followup] .st-fu').should('have.length', 2);
    cy.get('[data-cy=card-followup]').should('not.contain', '←').and('not.contain', 'Combined');

    // My team's pair: both campaigns by name, the audience, the original alone against with the follow-up.
    cy.get('[data-cy=followup-81]').within(() => {
      cy.get('[data-cy=followup-original]').should('contain', '#10 Mine A').and('contain', 'My team').and('contain', '1,000 sent');
      cy.get('[data-cy=followup-child]').should('contain', '#81 Mine A reminder').and('contain', '600 sent')
        .and('contain', 'Audience: original · Did not click');
      cy.get('[data-cy=followup-result]').should('contain', 'Original alone 8.0% → with follow-up 11.0%').and('contain', '+3.0%p')
        .and('contain', 'Unique clickers 80 → 110').and('contain', 'Open rate (reference) 40.0% → 46.0%')
        .and('contain', 'Click rate of the follow-up itself 5.0%');
      // Grey for the original alone, blue for what was added (the scale is 12%).
      cy.get('.fl').first().should(($bar) => expect(parseFloat($bar[0].style.width)).to.be.closeTo(66.7, 0.1));
      cy.get('.fl.best').should(($bar) => expect(parseFloat($bar[0].style.width)).to.be.closeTo(25, 0.1));
    });
    // No value twice in a row.
    cy.get('[data-cy=followup-81]').then(($row) => {
      const text = $row.text();
      ['8.0%', '11.0%', '1,000', '600', '5.0%', '40.0%', '46.0%'].forEach((value) => {
        expect(text.split(value).length - 1, value).to.equal(1);
      });
    });
    // Another team's pair reads the same: names, audience and figures, with the team instead of "My team".
    cy.get('[data-cy=followup-82]').within(() => {
      cy.get('[data-cy=followup-original]').should('contain', '#20 Other A').and('contain', '나').and('not.contain', 'My team');
      cy.get('[data-cy=followup-child]').should('contain', '#82 Other A reminder')
        .and('contain', 'Audience: original · Did not open · Did not click');
      cy.get('[data-cy=followup-result]').should('contain', 'Original alone 4.0% → with follow-up 6.1%').and('contain', '+2.1%p');
    });
    cy.get('[data-cy=card-followup]').should('not.contain', '내 리스트').and('not.contain', '@');
    // Seven cards: the follow-up card has the whole row and puts the campaigns and the result side by side.
    cy.get('[data-cy=followup-81]').then(($row) => {
      const who = $row.find('.who')[0].getBoundingClientRect();
      const what = $row.find('.what')[0].getBoundingClientRect();
      expect(Math.abs(who.top - what.top)).to.be.lessThan(2);
      expect(what.left).to.be.greaterThan(who.right);
    });
    // With the team filter the original is still named (it is looked up among all campaigns).
    cy.get('[data-cy="team-row-팀:나"] button[aria-pressed=false]').click();
    cy.get('[data-cy=card-followup] .st-fu').should('have.length', 1);
    cy.get('[data-cy=followup-82] [data-cy=followup-original]').should('contain', '#20 Other A');
  });

  it('compares the same team across adjacent periods and explains the active numbers', () => {
    const prev = [
      ...mine.slice(0, 3).map((c) => ({ ...c, started_at: day(105), clickers: 10 })),
      ...other.slice(0, 3).map((c) => ({ ...c, started_at: day(105), clickers: 170 })),
    ];
    stub({ prev });
    visitWithFixedClock();
    cy.get('[data-cy=stats-summary]').should('contain', 'Previous period for the same team 1.0% (+8.0%p)');
    cy.get('[data-cy="team-row-팀:가"]').should('contain', '+8.0%p')
      .find('[data-cy=help-click]').trigger('mouseenter', { force: true });
    cy.get('[data-cy="team-row-팀:가"] [data-cy=help-click]')
      .should('contain', '270 ÷ 3,000 sent (3 campaigns)').and('contain', 'Vertical line').and('contain', 'Previous period · 1.0% → ▲ +8.0%p').and('contain', '±0.5%p');
  });

  it('shows an increase at an exact 0.5 percentage point change in the row and help', () => {
    const cur = mine.slice(0, 3).map((c) => ({ ...c, clickers: 9 }));
    const prev = cur.map((c) => ({ ...c, started_at: day(105), clickers: 4 }));
    stub({ cur, prev });
    visitWithFixedClock();
    const row = '[data-cy="team-row-팀:가"]';
    cy.get(row).should('contain', 'vs prev. ▲ +0.5%p');
    cy.get(`${row} [data-cy=help-click] button`).focus();
    cy.get(`${row} [data-cy=help-click] .tooltip-content`)
      .should('be.visible').and('contain', 'Previous period · 0.4% → ▲ +0.5%p');
  });

  it('distinguishes an unreadable previous period from absent sends and requests all time', () => {
    stub({ prev: null });
    visitWithFixedClock();
    cy.get('[data-cy=stats-summary]').should('contain', 'Previous period results could not be loaded').and('not.contain', 'No sends');
    cy.intercept('GET', '/api/stats/campaigns*', (req) => {
      if (req.query.from === 'all' && req.query.overlap !== 'true') {
        req.reply(answer([...mine, camp({ id: 900, name: 'Historic campaign', started_at: day(900) })]));
      }
    }).as('allStats');
    cy.get('[data-cy=period-all]').click();
    cy.wait('@allStats').its('request.query.from').should('eq', 'all');
    cy.get('[data-cy=camp-row-900]').should('contain', 'Historic campaign');
    // The row's center can be the "?" (it stops the click). The team name is the control that filters.
    cy.get('[data-cy="team-row-팀:가"] .st-team-select').click();
    cy.wait('@allStats').its('request.query.from').should('eq', 'all');
    cy.get('[data-cy=team-filter]').should('contain', '가');
    cy.get('[data-cy=camp-row-900]').should('exist');
  });

  it('shows the comparison requirement and distinguishes not tracked from zero percent', () => {
    const untracked = camp({ id: 30, team_tags: ['팀:라'], viewers: 0, clickers: 0 });
    stub({ cur: [...mine, untracked] });
    visitWithFixedClock();
    cy.get('[data-cy=team-comparison-start]').should('contain', '3 eligible campaigns and 1,000 sends');
    cy.get('[data-cy="team-row-팀:라"]').should('contain', 'Not tracked').and('not.contain', '0.0%');
    cy.get('[data-cy=camp-row-30]').should('contain', 'Not tracked');
  });

  it('shows tracking gaps in recipient cards while retaining bounce rates', () => {
    stub({ recipientTracked: false });
    visitWithFixedClock();
    cy.get('[data-cy=card-country]').should('contain', 'Not tracked').and('contain', 'Bounce 1.3%').and('not.contain', 'Click 0.0%');
    cy.get('[data-cy=card-age]').should('contain', 'Not tracked').and('contain', 'Bounce 4.0%').and('not.contain', 'Open 0.0%');
  });

  it('separates the tracked sample from the full audience in both recipient cards', () => {
    const sparse = { team: '', sent: 601, recipients: 200, tracked_sent: 1, tracked_recipients: 1, opened: 1, clicked: 1, bounced: 3 };
    const enough = { team: '', sent: 200, recipients: 200, tracked_sent: 200, tracked_recipients: 200, opened: 30, clicked: 10, bounced: 0 };
    stub();
    cy.intercept('GET', '/api/stats/recipients*', (req) => req.reply({
      data: req.query.by === 'country'
        ? [{ ...sparse, key: 'KR' }, { ...enough, key: 'JP' }, { ...enough, key: 'US', clicked: 8 },
          { ...enough, key: '(none)', clicked: 30 }]
        : [{ ...sparse, key: 'older' }],
    }));
    visitWithFixedClock();
    // One tracked person of 200 would read "100.0%": a group with too small a tracked sample is not listed.
    cy.get('[data-cy=card-country] .st-br').should('have.length', 3);
    cy.get('[data-cy=card-country]').should('not.contain', 'KR').and('not.contain', '100.0%');
    cy.get('[data-cy=small-country]').should('have.text', '1 left out for a small sample (fewer than 200 tracked recipients)');
    cy.get('[data-cy=card-age] .st-br').should('not.exist');
    cy.get('[data-cy=card-age]').should('not.contain', '100.0%');
    cy.get('[data-cy=small-age]').should('contain', '1 left out for a small sample');
    cy.get('[data-cy=concl-country]').should('contain', 'JP has the highest click rate at 5.0%');
    cy.contains('[data-cy=card-country] .st-br', 'Unknown').should('contain', 'Click 15.0%').and('not.contain', 'Small sample');
    cy.contains('[data-cy=card-country] .st-br', 'JP').should('contain', 'Tracked sample · Unique recipients 200 · Sends 200');
    cy.get('[data-cy=concl-age]').should('contain', '200 tracked recipients');
  });

  it('uses the scoped unique recipient count for period overlap', () => {
    const teams = [
      { id: 0, team: '', recipients: 300, overlap30: 200, overlap7: 200 },
      { id: 0, team: '팀:가', recipients: 200, overlap30: 200, overlap7: 200 },
    ];
    const repeated = mine.slice(0, 3).map((c, index) => ({
      ...c, sent: 200, ledger_rows: 200, overlap30: index ? 200 : 0,
    }));
    stub({ cur: [...repeated, camp({ id: 200, team_tags: ['팀:나'], sent: 100, ledger_rows: 100, overlap30: 0 })], overlapTotals: teams });
    visitWithFixedClock();
    cy.get('[data-cy=concl-overlap]').should('contain', '66.7% (200 of 300 unique recipients)');
    // The row's center can be the "?" (it stops the click). The team name is the control that filters.
    cy.get('[data-cy="team-row-팀:가"] .st-team-select').click();
    cy.get('[data-cy=concl-overlap]').should('contain', '100.0% (200 of 200 unique recipients)').and('not.contain', '400');
  });

  it('keeps company warnings muted below three campaigns', () => {
    stub({ cur: [camp({ hard: 30, soft: 0, complaint: 2 })] });
    visitWithFixedClock();
    cy.get('[data-cy=team-row-all]').should('contain', '3.0%').and('contain', '0.20%').find('.st-over').should('not.exist');
    cy.get('[data-cy="team-row-팀:가"] .st-over').should('not.exist');
  });

  it('shows campaign results while the overlap calculation is pending', () => {
    stub();
    cy.intercept({ method: 'GET', pathname: '/api/stats/campaigns', query: { overlap: 'true' } }, {
      delay: 1500,
      body: { data: [] },
    }).as('overlap');
    visitWithFixedClock();
    cy.get('[data-cy=stats-teams]').should('be.visible');
    cy.get('[data-cy=card-overlap]').should('contain', 'Calculating send overlap');
    cy.wait('@overlap');
    cy.get('[data-cy=card-overlap]').should('contain', 'at least 95%');
  });

  // LST-85: the sparkline stops at 12, English headers keep their words, and the tables stay inside 1280.
  it('caps the trend bars and keeps the English tables inside a 1280 window', () => {
    const trend = (team, n, id0) => Array.from({ length: n }, (_, i) => camp({
      id: id0 + i,
      name: `${team} trend ${i}`,
      team_tags: [team],
      started_at: day(40 - i),
      clickers: 40 + i,
      sent: 1000,
    }));
    stub({ cur: [
      ...trend('팀:가', 13, 100),
      camp({ id: 190, name: 'Still collecting', team_tags: ['팀:가'], started_at: day(1), sent: 1000, clickers: 50 }),
      ...trend('팀:나', 4, 200),
    ] });
    cy.viewport(1280, 900);
    visitWithFixedClock();
    cy.wait('@stats');
    cy.get('[data-cy="team-row-팀:가"] svg').should('have.attr', 'width', '120');
    cy.get('[data-cy="team-row-팀:가"] [data-cy=spark-caption]').should('have.text', 'Latest 12 of 13');
    cy.get('[data-cy="team-row-팀:가"] svg title').should('have.text', 'Latest 12, oldest first within them');
    cy.get('[data-cy="team-row-팀:나"] svg').should('have.attr', 'width', '40');
    cy.get('[data-cy="team-row-팀:나"]').should('not.contain', 'Latest');
    cy.get('[data-cy=stats-teams]').should('contain', 'Open rate (for reference)');
    cy.get('[data-cy=stats-campaigns]').should('contain', 'Click rate vs team median');
    cy.get('[data-cy=stats-teams] thead th').last().find('[data-cy=help-complaint]').should('exist');
    cy.document().then((doc) => {
      expect(doc.documentElement.scrollWidth).to.be.at.most(doc.documentElement.clientWidth + 1);
    });
    cy.get('[data-cy=stats-teams] table, [data-cy=stats-campaigns] table').each(($table) => {
      const doc = $table[0].ownerDocument.documentElement;
      expect($table[0].getBoundingClientRect().right).to.be.at.most(doc.clientWidth + 1);
    });
    cy.get('[data-cy=stats-teams] thead .lab, [data-cy=stats-campaigns] thead .lab').each(($lab) => {
      expect(splitWords($lab[0]), $lab.text()).to.deep.equal([]);
    });
  });

  // LST-85: Korean headers do not break inside a word. A label with no space (클릭률, 열람률(참고))
  // stays one line. A label with spaces may wrap at those spaces so the tables still fit at 1280.
  it('keeps Korean table headers from breaking inside a word', () => {
    cy.intercept('GET', '/api/config', (req) => req.continue((res) => {
      res.body.data.lang = 'ko';
    }));
    const long = camp({
      id: 15,
      name: `${'아주 긴 캠페인 이름 '.repeat(6)}끝`,
      subject: '2팀 11월 18일 폴란드 팔로업(젤리패드+트러블패드)',
      started_at: day(11),
    });
    stub({ cur: [...mine, long, ...other] });
    const check = () => {
      cy.get('[data-cy=stats-campaigns] thead').should('contain', '클릭률').and('contain', '열람률(참고)');
      cy.get('[data-cy=stats-teams] thead').should('contain', '캠페인별 클릭률');
      cy.get('[data-cy=stats-teams] thead .lab, [data-cy=stats-campaigns] thead .lab').each(($lab) => {
        const text = $lab.text();
        expect(splitWords($lab[0]), text).to.deep.equal([]);
        if (!/\s/.test(text)) expect(textLines($lab[0]), text).to.equal(1);
      });
      cy.document().then((doc) => {
        expect(doc.documentElement.scrollWidth).to.be.at.most(doc.documentElement.clientWidth + 1);
      });
    };
    cy.viewport(1680, 900);
    visitWithFixedClock();
    cy.wait('@stats');
    check();
    cy.viewport(1280, 900);
    check();
  });

  // LST-85: a weekday (and a subject-length band) with only a campaign inside the three-day window
  // is not "No sends". Running campaigns still are.
  it('says a weekday is collecting when its only campaign is not settled yet', () => {
    const monday = (id) => camp({ id, clickers: 100, started_at: day(9), sent: 1000, subject: 'Short' });
    const fresh = camp({
      id: 50, name: 'Fresh Wednesday', started_at: day(0), sent: 8272, clickers: 100,
      subject: 'x'.repeat(41),
    });
    const running = camp({
      id: 51, name: 'Running Thursday', status: 'running', started_at: day(6), sent: 500, subject: 'Short',
    });
    stub({ cur: [monday(1), monday(2), monday(3), fresh, running] });
    visitWithFixedClock();
    cy.contains('[data-cy=card-weekday] .st-br', 'Wed').should('contain', 'Collecting')
      .and('contain', '1 campaign').and('contain', '8,272 sent')
      .and('not.contain', 'No sends').and('not.contain', '%');
    cy.contains('[data-cy=card-weekday] .st-br', 'Thu').should('contain', 'No sends').and('not.contain', 'Collecting');
    cy.contains('[data-cy=card-weekday] .st-br', 'Tue').should('contain', 'No sends');
    cy.get('[data-cy=small-weekday]').should('not.exist');
    cy.get('[data-cy=card-weekday]').should('not.contain', 'Highest');
    cy.contains('[data-cy=card-length] .st-br', '20 or fewer').should('contain', '3 campaigns').and('not.contain', 'Collecting');
    cy.contains('[data-cy=card-length] .st-br', '41 or more').should('contain', 'Collecting').and('contain', '8,272 sent');
  });

  // LST-85: overlap rows show the whole campaign name, the send time, and a team mark only on the all-teams view.
  it('shows the full campaign name on a send-overlap row', () => {
    const name = 'Nov 16 US TikTok affiliates (round 2, existing people)';
    const otherName = 'December LUNA concealer palette, round 2';
    stub({ cur: [
      camp({ id: 58, name, started_at: day(12), overlap30: 400, ledger_rows: 1000 }),
      camp({
        id: 71, name: otherName, team_tags: ['팀:나'], own: false, lists: undefined,
        started_at: day(11), overlap30: 200, ledger_rows: 1000,
      }),
    ] });
    visitWithFixedClock();
    cy.contains('[data-cy=card-overlap] .st-br', name).within(() => {
      cy.get('.nm').should('have.attr', 'title', `#58 ${name}`);
      cy.get('.st-pill').should('contain', 'My team');
      cy.get('.when').should('contain', '11-13');
      cy.get('.nm').then(($nm) => expect($nm[0].scrollWidth).to.be.at.most($nm[0].clientWidth + 1));
    });
    cy.contains('[data-cy=card-overlap] .st-br', otherName).find('.st-tag').should('have.text', '나');
    cy.get('[data-cy="team-row-팀:가"] .st-team-select').click();
    cy.contains('[data-cy=card-overlap] .st-br', name).within(() => {
      cy.get('.st-pill').should('not.exist');
      cy.get('.st-tag').should('not.exist');
      cy.get('.when').should('exist');
    });
    cy.get('[data-cy=card-overlap]').should('not.contain', otherName);
  });

  // LST-85: names in one card share a column. A long name wraps inside 16em, and a full-width card may use 22em.
  it('gives every name in a card the same column and does not clip a long one', () => {
    const longList = '2팀 11월 18일 폴란드 팔로업(젤리패드+트러블패드)';
    stub({ cur: [
      camp({ id: 40, lists: [{ id: 1, name: longList }], clickers: 126, started_at: day(10) }),
      camp({ id: 41, lists: [{ id: 2, name: '짧은' }], clickers: 63, started_at: day(11) }),
    ] });
    cy.viewport(1280, 900);
    visitWithFixedClock();
    cy.get('[data-cy=card-list] .nm').should('have.length', 2).then(($nm) => {
      const widths = [...$nm].map((el) => Math.round(el.getBoundingClientRect().width));
      expect(widths[0]).to.equal(widths[1]);
      expect(widths[0]).to.be.at.least(110);
      expect(widths[0]).to.be.at.most(201);
      [...$nm].forEach((el) => expect(el.scrollWidth).to.be.at.most(el.clientWidth + 1));
    });
    cy.get('[data-cy=card-list]').should('contain', longList);
    cy.get('[data-cy=card-list] .nm').first().should('have.attr', 'title', longList);
    cy.get('[data-cy=card-list] .tr').then(($tr) => {
      const lefts = [...$tr].map((el) => Math.round(el.getBoundingClientRect().left));
      expect(new Set(lefts).size).to.equal(1);
    });
    cy.contains('[data-cy=stats-insights] .st-chips button', 'Lists and sources').click();
    cy.get('[data-cy=card-list] .nm').first().then(($nm) => {
      const width = $nm[0].getBoundingClientRect().width;
      expect(width).to.be.greaterThan(201);
      expect(width).to.be.at.most(276);
    });
  });

  it('shows the empty "no sends" rows when no campaign was sent', () => {
    stub({ cur: [] });
    visitWithFixedClock();
    cy.wait('@stats');
    cy.get('[data-cy="team-row-팀:가"]').should('contain', 'No sends');
    cy.get('[data-cy=stats-campaigns]').should('exist');
  });
});

describe('Result summary on the campaign and analytics screens (fixed answers)', () => {
  const finish = (res) => {
    res.body.data.status = 'finished';
    res.body.data.started_at = day(900);
    res.body.data.sent = 1000;
    res.body.data.to_send = 1000;
  };

  it('shows the result of a finished campaign on top of its screen', () => {
    stub();
    visitWithFixedClock('/admin/campaigns');
    cy.request('/api/campaigns?per_page=1').then((r) => {
      const real = r.body.data.results[0].id;
      // The campaign of the server stands in for #12 of the answer: finished 900 days ago.
      cy.request(`/api/campaigns/${real}`).then(({ body }) => {
        const data = { ...body.data, id: 12 };
        finish({ body: { data } });
        cy.intercept('GET', `/api/campaigns/${real}`, { data });
        cy.intercept('GET', '/api/campaigns/12', { data });
      });
      cy.intercept('GET', '/api/stats/campaigns*', (req) => req.reply(answer(
        mine.map((c) => ({ ...c, started_at: day(c.id === 12 ? 900 : 910) })),
      ))).as('stats2');
      cy.visit(`/admin/campaigns/${real}`);
      cy.get('[data-cy=result-summary]').should('contain', 'Result summary').and('contain', '10.0%');
      cy.get('[data-cy=result-compare]').should('contain', '가 median');
      cy.get('[data-cy=result-analytics]').should('exist');
      cy.get('[data-cy=result-clone]').click();
      cy.get('[data-cy=clone-form]').should('be.visible');
      cy.get('[data-cy=clone-close]').click();
      cy.get('[data-cy=result-followup]').click();
      cy.get('[data-cy=reaction-list]').should('be.visible');
    });
  });
  it('agrees with proof v1 when a sent campaign has no open or click records', () => {
    const zero = camp({ id: 52, viewers: 0, clickers: 0, hard: 2, soft: 1, complaint: 1 });
    stub({ cur: [zero] });
    cy.intercept('GET', '/api/campaigns/52', {
      data: {
        ...zero, created_at: day(11), uuid: '4d9b346a-2085-4d49-9257-fca74821f256', lists: [],
      },
    });
    cy.intercept('GET', '/api/campaigns/analytics/views*', { data: [] });
    cy.intercept('GET', '/api/campaigns/analytics/clicks*', { data: [] });
    cy.intercept('GET', '/api/campaigns/analytics/bounces*', { data: [{ campaign_id: 52, count: 4, timestamp: day(9) }] });
    cy.intercept('GET', '/api/campaigns/analytics/links*', { data: [] });
    cy.intercept('GET', '/api/stats/campaigns/52/flow*', { data: { state: 'ok', sent: 1000, group_n: 0, group: [], points: [] } });
    visitWithFixedClock('/admin/campaigns/analytics?id=52');
    cy.get('[data-cy=result-click]').should('contain', 'Not tracked');
    cy.get('[data-cy=btn-proof-summary]').click();
    cy.get('[data-cy=proof-summary-text]').invoke('val')
      .should('contain', '발송 1,000 · 열람 추적 없음 · 클릭 추적 없음 · 반송 4');
  });

  it('hides empty charts and queries from the actual start for a recent campaign', () => {
    const tracked = camp({ id: 91, name: 'Tracked', viewers: 431, clickers: 89, hard: 10, soft: 5 });
    const untracked = camp({ id: 92, name: 'Untracked', viewers: 0, clickers: 0 });
    stub({ cur: [tracked, untracked] });
    visitWithFixedClock('/admin/campaigns/analytics');
    cy.get('[data-cy=analytics-empty]').should('be.visible');
    cy.get('.charts').should('not.exist');
    cy.contains('[data-cy=analytics-empty] .st-card > div', 'Tracked')
      .should('contain', 'Click 8.9%').and('contain', 'Open 43.1%').and('contain', 'Bounce 1.5%');
    cy.contains('[data-cy=analytics-empty] .st-card > div', 'Untracked')
      .should('contain', 'Not tracked').and('contain', 'Bounce 2.0%').and('not.contain', 'Open 0.0%');
    cy.request('/api/campaigns?per_page=1').then(({ body }) => {
      const { id } = body.data.results[0];
      const started = new Date(NOW - 5 * 86400000 + 61000).toISOString();
      cy.intercept('GET', `/api/campaigns/${id}`, (req) => req.continue((res) => {
        finish(res);
        res.body.data.started_at = started;
      }));
      cy.intercept('GET', '/api/campaigns/analytics/links?*', { data: [] }).as('views');
      cy.visit(`/admin/campaigns/analytics?id=${id}`);
      // The chart of the hours counts from the send; the dates are for the links and the daily view.
      cy.wait('@views').then(({ request }) => {
        expect(new Date(request.query.from).getTime()).to.eq(new Date(started).getTime());
      });
      cy.get('.charts').should('be.visible');
    });
  });

  it('uses the selected start date for recent and older campaigns from autocomplete', () => {
    const choices = [
      camp({ id: 91, name: 'Recent synthetic', started_at: '2026-11-20T05:23:00.000Z' }),
      camp({ id: 92, name: 'Older synthetic', started_at: '2026-08-27T01:00:00.000Z' }),
    ];
    stub({ cur: choices });
    cy.intercept('GET', '/api/stats/campaigns*', answer(choices));
    cy.intercept({ method: 'GET', pathname: '/api/campaigns' }, { data: { results: choices } });
    cy.intercept('GET', '/api/campaigns/analytics/links?*', { data: [] }).as('autocompleteViews');
    visitWithFixedClock('/admin/campaigns/analytics');
    choices.forEach((choice, index) => {
      cy.intercept('GET', `/api/campaigns/${choice.id}`, { data: choice });
      if (index) cy.visit('/admin/campaigns/analytics');
      cy.get('[data-cy=from] input').should('have.value', '');
      cy.get('[data-cy=to] input').should('have.value', '');
      cy.get('.taginput input').type(choice.name);
      cy.contains('.dropdown-item', choice.name).click();
      cy.get('[data-cy=btn-search]').click();
      cy.wait('@autocompleteViews').then(({ request }) => {
        expect(request.query.from).to.eq(choice.started_at);
        expect(request.query.to).to.eq(new Date(NOW).toISOString());
      });
      cy.location('search').should('not.include', 'from=');
      cy.get('[data-cy=result-summary]').find('[data-cy=result-analytics], [data-cy=result-clone], [data-cy=result-followup]').should('have.length', 3);
    });
  });

  it('preserves explicit dates when picking a recent campaign and restores the picker when cleared', () => {
    const recent = camp({ id: 91, started_at: day(2) });
    const from = day(5);
    const to = day(4);
    const query = `from=${Date.parse(from) / 1000}&to=${Date.parse(to) / 1000}`;
    stub({ cur: [recent] });
    cy.intercept('GET', '/api/campaigns/91', { data: { ...recent, created_at: day(3) } });
    cy.intercept('GET', '/api/campaigns/analytics/links?*', { data: [] }).as('explicitViews');
    visitWithFixedClock('/admin/campaigns/analytics');
    cy.get('[data-cy=from] input').should('have.attr', 'placeholder', 'Blank = campaign start');
    cy.get('[data-cy=to] input').should('have.attr', 'placeholder', 'Blank = now');
    cy.get('[data-cy=proof-summary]').should('not.exist');
    cy.visit(`/admin/campaigns/analytics?${query}`);
    cy.get('[data-cy=pick-91]').click();
    cy.wait('@explicitViews').then(({ request }) => {
      expect(request.query.from).to.eq(from);
      expect(request.query.to).to.eq(to);
    });
    cy.location('search').should('include', query);
    cy.get('[data-cy=proof-summary]').should('be.visible');
    cy.get('.taginput .tag .delete').click();
    cy.get('[data-cy=pick-91]').should('be.visible');
    cy.get('[data-cy=proof-summary]').should('not.exist');
    cy.get('[data-cy=from] input').invoke('val').should('not.eq', '');
    cy.location('search').should('eq', `?${query}`);
    cy.get('[data-cy=pick-91]').click();
    cy.wait('@explicitViews').its('request.query.from').should('eq', from);
  });


});

// LST-88: the flow chart of the campaign analytics screen and its comparison group (fixed answers).
describe('Flow chart on the campaign analytics screen (fixed answers)', () => {
  const flowCampaign = (id) => ({
    id,
    uuid: '4d9b346a-2085-4d49-9257-fca74821f256',
    name: `Flow ${id}`,
    status: 'finished',
    content_type: 'richtext',
    messenger: 'email',
    created_at: day(12),
    started_at: day(5),
    sent: 1000,
    to_send: 1000,
    lists: [{ id: 1, name: '내 리스트' }],
    tags: [],
  });
  const points = (target = (h) => h * 0.55) => Array.from({ length: 73 }, (_, h) => ({
    h, p25: h * 0.3, p50: h * 0.4, p75: h * 0.5, target: target(h), target_n: target(h) === null ? null : Math.round(target(h) * 10),
  }));
  const flow = (o = {}) => ({
    data: {
      state: 'ok',
      team: '팀:가',
      sent: 1000,
      group_n: 8,
      group_sent: 8000,
      group_sent_min: 900,
      group_sent_max: 1200,
      group: [{ id: 5, name: 'Older A', sent: 1000, started_at: day(30) }, { id: 6, name: 'Older B', sent: 900, started_at: day(40) }],
      points: points(),
      ...o,
    },
  });
  const links = (n) => Array.from({ length: n }, (_, i) => ({ url: `https://example.test/link${i}`, count: 10 + i }));

  // answer: what the flow API says (a function of the request, or a fixed answer).
  const open = ({ answer = flow(), linkRows = links(2), ids = [52] } = {}) => {
    stub();
    ids.forEach((id) => cy.intercept('GET', `/api/campaigns/${id}`, { data: flowCampaign(id) }));
    cy.intercept('GET', '/api/campaigns/analytics/links*', { data: linkRows }).as('links');
    cy.intercept('GET', '/api/stats/campaigns/*/flow*', (req) => req.reply(typeof answer === 'function' ? answer(req) : answer)).as('flow');
    visitWithFixedClock(`/admin/campaigns/analytics?${ids.map((id) => `id=${id}`).join('&')}`);
  };

  it('draws one chart with three figures and the comparison group, and no donut', () => {
    open();
    cy.wait('@flow').its('request.query').should('deep.include', {
      type: 'views', team: '1', ratio: '0.5', months: '6', followups: '0',
    });
    cy.get('[data-cy=flow-tab-views]').should('have.class', 'is-primary');
    cy.get('[data-cy=flow-card-day]').should('contain', '24-hour open rate').and('contain', '13.2%').and('contain', 'Group median 9.6%');
    cy.get('[data-cy=flow-card-all]').should('contain', '72-hour open rate').and('contain', '39.6%').and('contain', 'Group median 28.8%');
    cy.get('[data-cy=flow-card-share]').should('contain', '33%');
    cy.get('[data-cy=flow-group-n]').should('contain', '8 campaigns').and('contain', 'sent 900~1,200');
    cy.get('[data-cy=flow-opt-team] option:selected').should('have.text', 'Same team · 가');
    cy.get('[data-cy=flow-canvas] canvas').should('exist');
    cy.get('.donut-container').should('not.exist');
    cy.get('[data-cy=flow-short]').should('not.exist');
    cy.get('.flow-legend').should('contain', 'Group median').and('contain', 'Group 25–75%');
    cy.get('[data-cy=flow-list-toggle]').click();
    cy.get('[data-cy=flow-list]').should('contain', '#5 Older A').and('contain', 'sent 900');
  });

  it('asks again when the group or the metric changes, and has no group for bounces', () => {
    open();
    cy.wait('@flow');
    cy.get('[data-cy=flow-opt-team]').select('All teams');
    cy.wait('@flow').its('request.query.team').should('eq', '0');
    cy.get('[data-cy=flow-opt-ratio]').select('Sent count ±30%');
    cy.wait('@flow').its('request.query.ratio').should('eq', '0.3');
    cy.get('[data-cy=flow-opt-months]').select('Last 12 months');
    cy.wait('@flow').its('request.query.months').should('eq', '12');
    cy.get('[data-cy=flow-opt-followups]').click({ force: true });
    cy.wait('@flow').its('request.query.followups').should('eq', '1');
    cy.get('[data-cy=flow-tab-clicks]').click();
    cy.wait('@flow').its('request.query.type').should('eq', 'clicks');
    cy.get('[data-cy=flow-card-day]').should('contain', '24-hour click rate');
    cy.get('[data-cy=flow-tab-bounces]').click();
    cy.wait('@flow').its('request.query.type').should('eq', 'bounces');
    cy.get('[data-cy=flow-group]').should('not.exist');
    cy.get('[data-cy=flow-card-day]').should('contain', '24-hour bounces so far').and('contain', '132');
    cy.get('[data-cy=flow-note]').should('contain', 'Bounces so far');
  });

  it('draws no baseline for a group below three campaigns or 1,000 messages, and only the middle line below five', () => {
    open({ answer: flow({ group_n: 2, group_sent: 1800 }) });
    cy.get('[data-cy=flow-short]').should('contain', 'Not enough campaigns to compare').and('contain', '2 fit');
    cy.get('[data-cy=flow-card-day]').should('contain', '13.2%').and('contain', 'No comparison group').and('not.contain', 'Group median');
    cy.get('.flow-legend').should('not.contain', 'Group median');
    cy.get('[data-cy=flow-canvas] canvas').should('exist');

    open({ answer: flow({ group_n: 3, group_sent: 900 }) });
    cy.get('[data-cy=flow-short]').should('exist');

    open({ answer: flow({ group_n: 4, group_sent: 4000 }) });
    cy.get('[data-cy=flow-line]').should('contain', 'only the middle line is drawn');
    cy.get('.flow-legend').should('contain', 'Group median').and('not.contain', 'Group 25–75%');

    open({ answer: flow({ group_n: 5, group_sent: 5000 }) });
    cy.get('[data-cy=flow-line]').should('not.exist');
    cy.get('.flow-legend').should('contain', 'Group 25–75%');
  });

  it('says why a campaign has no line: not tracked, not sent, too small', () => {
    [['untracked', 'no open tracking'], ['notSent', 'no flow yet'], ['small', 'Fewer than 200 messages']].forEach(([state, text]) => {
      open({ answer: flow({ state, points: [], group: [], group_n: 0 }) });
      cy.get('[data-cy=flow-state]').should('have.attr', 'data-state', state).and('contain', text);
      cy.get('[data-cy=flow-figures]').should('not.exist');
      cy.get('[data-cy=flow-canvas]').should('not.exist');
    });
  });

  it('shows days as bars from the picked dates and needs one campaign', () => {
    const daily = [{ day: '2026-11-20', count: 60 }, { day: '2026-11-21', count: 30 }, { day: '2026-11-22', count: 10 }];
    open({ answer: (req) => (req.query.view === 'daily' ? flow({ points: [], daily }) : flow()) });
    cy.wait('@flow');
    cy.get('[data-cy=flow-view-daily]').click();
    cy.wait('@flow').its('request.query').then((q) => {
      expect(q.view).to.eq('daily');
      expect(q.type).to.eq('views');
      expect(new Date(q.from).getTime()).to.eq(new Date(day(5)).getTime());
    });
    cy.get('[data-cy=flow-figures]').should('not.exist');
    cy.get('[data-cy=flow-note]').should('contain', 'Korea time');
    cy.get('[data-cy=flow-canvas] canvas').should('exist');
    cy.get('[data-cy=flow-view-elapsed]').click();
    cy.get('[data-cy=flow-figures]').should('exist');
  });

  it('lines up several campaigns without a group and turns the daily view off', () => {
    open({ ids: [52, 53] });
    cy.wait('@flow').its('request.query.group').should('eq', '0');
    cy.get('[data-cy=flow-multi]').should('exist');
    cy.get('[data-cy=flow-group]').should('not.exist');
    cy.get('[data-cy=flow-figures]').should('not.exist');
    cy.get('[data-cy=flow-view-daily]').should('be.disabled');
    cy.get('.flow-legend').should('contain', 'Flow 52').and('contain', 'Flow 53');
    cy.get('[data-cy=flow-multi-note]').should('not.exist');
    cy.get('[data-cy=flow-canvas] canvas').should('exist');
  });

  it('says why one of several campaigns has no line', () => {
    open({
      ids: [52, 53],
      answer: (req) => (req.url.includes('/53/') ? flow({ state: 'untracked', points: [], group_n: 0 }) : flow()),
    });
    cy.get('[data-cy=flow-multi-note]').should('have.length', 1).and('contain', 'Flow 53').and('contain', 'no open tracking');
    cy.get('[data-cy=flow-canvas] canvas').should('exist');
  });

  it('tells one or two links in lines and draws bars from three', () => {
    open({ linkRows: links(2) });
    cy.get('[data-cy=links-lines] li').should('have.length', 2).first().should('contain', 'example.test/link0').and('contain', '10 clicks');
    cy.get('[data-cy=links] canvas').should('not.exist');

    open({ linkRows: links(3) });
    cy.get('[data-cy=links] canvas').should('exist');
    cy.get('[data-cy=links-lines]').should('not.exist');

    open({ linkRows: [] });
    cy.get('[data-cy=links-none]').should('contain', 'No link was clicked');
  });
});

// Subscribers per country (LST-99). The numbers are synthetic and the answers fixed; the last test asks the server.
describe('Subscribers per country (fixed answers)', () => {
  const lists = [
    { id: 41, name: 'Teaser list', status: 'active', dynamic: false },
    { id: 39, name: 'Dormant US', status: 'active', dynamic: true },
    { id: 9, name: 'Old promo', status: 'archived', dynamic: false },
  ];
  const choices = { overall: true, lists };
  const answerFor = (id, over = {}) => {
    const sub = id === 0;
    const dynamic = id === 39;
    const cols = sub ? ['enabled', 'disabled', 'blocklisted'] : dynamic ? [] : ['confirmed', 'unconfirmed', 'unsubscribed'];
    const row = (key, total, by = [0, 0, 0]) => ({ key, total, by_status: Object.fromEntries(cols.map((c, i) => [c, by[i]])) });
    const total = { 0: 900000, 41: 495251, 39: 120000, 9: 4000 }[id] || 100;
    return {
      data: {
        list_id: id,
        list_name: id ? lists.find((l) => l.id === id).name : '',
        list_status: id ? lists.find((l) => l.id === id).status : '',
        dynamic,
        basis: sub ? 'subscriber_status' : dynamic ? 'dynamic_members' : 'subscription_status',
        computed_at: '2026-11-25T00:00:00Z',
        total,
        by_status: Object.fromEntries(cols.map((c, i) => [c, [total - 50, 30, 20][i]])),
        rows: [row('US', total - 300, [total - 400, 250, 150]), row('KR', 200, [150, 30, 20]), row('UK', 60, [50, 5, 5]), row('FI', 30, [28, 1, 1]), row('__invalid__', 10, [8, 1, 1]), row('', 5, [4, 1, 0])],
        ...over,
      },
    };
  };
  const open = () => {
    cy.get('[data-cy=countries-toggle]').click();
    cy.get('[data-cy=countries-card]').should('be.visible');
  };
  const setup = () => {
    stub();
    cy.intercept('GET', '/api/dashboard/countries/lists', { data: choices }).as('choices');
    cy.intercept('GET', /\/api\/dashboard\/countries(\?.*)?$/, (req) => req.reply(answerFor(Number(req.query.list_id || 0)))).as('countries');
  };

  it('asks for nothing until the card is opened, then once for the choices and once for the numbers', () => {
    setup();
    visitWithFixedClock();
    cy.wait('@stats');
    cy.get('[data-cy=countries-toggle]').should('be.visible');
    cy.get('[data-cy=countries-card]').should('not.exist');
    cy.get('@choices.all').should('have.length', 0);
    cy.get('@countries.all').should('have.length', 0);
    open();
    cy.wait('@choices');
    cy.wait('@countries');
    cy.get('@choices.all').should('have.length', 1);
    cy.get('@countries.all').should('have.length', 1);
  });

  it('counts all subscribers by subscriber status, codes by size, the special rows last', () => {
    setup();
    visitWithFixedClock();
    open();
    cy.get('[data-cy=countries-basis]').should('contain', 'all subscribers').and('contain', 'whatever their subscriber status')
      .and('contain', 'Same basis as the subscriber count under "Status"');
    cy.get('[data-cy=countries-table] thead th').then(($th) => {
      expect([...$th].map((th) => th.textContent.trim()).filter(Boolean)).to.deep.equal(['Country', 'Subscribers', 'Share', 'Enabled', 'Disabled', 'Blocklisted']);
    });
    cy.get('[data-cy=countries-table] tbody tr').then(($tr) => {
      const keys = [...$tr].map((tr) => tr.getAttribute('data-cy'));
      expect(keys).to.deep.equal(['country-US', 'country-KR', 'country-UK', 'country-FI', 'country-__invalid__', 'country-none', 'countries-sum']);
    });
    // Six-digit numbers with separators, the whole equal to the "Status" figure.
    cy.get('[data-cy=country-US]').should('contain', '899,700').and('contain', 'United States');
    cy.get('[data-cy=countries-sum]').should('contain', '900,000');
    cy.get('[data-cy=country-UK]').should('contain', 'Unlisted code');
    cy.get('[data-cy=country-__invalid__]').should('contain', 'Not a country code');
    cy.get('[data-cy=countries-asof]').should('contain', 'Counted');
    cy.get('[data-cy=countries-foot]').should('contain', 'up to 10 minutes old');
  });

  it('shows the figures of a list with its own words, an archived list in its own group, and no status for a dynamic list', () => {
    setup();
    visitWithFixedClock();
    open();
    cy.get('select[data-cy=countries-scope] optgroup').should('have.attr', 'label', 'Archived').find('option').should('have.length', 1);
    cy.get('select[data-cy=countries-scope] option').then(($o) => expect([...$o].map((o) => o.textContent.trim())).to.deep.equal(['All subscribers', 'Teaser list', 'Dormant US · dynamic', 'Old promo']));

    cy.get('select[data-cy=countries-scope]').select('41');
    cy.get('[data-cy=countries-basis]').should('contain', 'every subscription of this list').and('contain', 'unsubscribed');
    cy.get('[data-cy=countries-table] thead').should('contain', 'Confirmed').and('contain', 'Unconfirmed').and('contain', 'Unsubscribed');
    cy.get('[data-cy=countries-sum]').should('contain', '495,251');

    cy.get('select[data-cy=countries-scope]').select('9');
    cy.get('[data-cy=countries-sum]').should('contain', '4,000');

    cy.get('select[data-cy=countries-scope]').select('39');
    cy.get('[data-cy=countries-basis]').should('contain', 'current members').and('contain', 'Blocklisted subscribers');
    cy.get('[data-cy=countries-table] thead').should('not.contain', 'Confirmed').and('not.contain', 'Enabled');
    cy.get('[data-cy=countries-sum]').should('contain', '120,000');
  });

  // The slower answer of the list picked first must not replace the answer of the list picked last (also for failures).
  it('keeps the last pick when an earlier answer arrives later', () => {
    stub();
    cy.intercept('GET', '/api/dashboard/countries/lists', { data: choices });
    cy.intercept('GET', /\/api\/dashboard\/countries(\?.*)?$/, (req) => {
      const id = Number(req.query.list_id || 0);
      if (id === 41) req.reply({ delay: 1500, body: answerFor(41) });
      else if (id === 9) req.reply({ delay: 1200, statusCode: 500, body: { message: 'x' } });
      else req.reply(answerFor(id));
    }).as('countries');
    visitWithFixedClock();
    open();
    cy.get('[data-cy=countries-sum]').should('contain', '900,000');
    cy.get('select[data-cy=countries-scope]').select('41');
    cy.get('select[data-cy=countries-scope]').select('39'); // picked after, answered first
    cy.get('[data-cy=countries-sum]').should('contain', '120,000');
    cy.wait(2000); // the answer of 41 is in by now
    cy.get('[data-cy=countries-sum]').should('contain', '120,000').and('not.contain', '495,251');
    cy.get('[data-cy=countries-basis]').should('contain', 'current members');

    cy.get('select[data-cy=countries-scope]').select('9'); // fails late
    cy.get('select[data-cy=countries-scope]').select('39');
    cy.wait(1800);
    cy.get('[data-cy=countries-failed]').should('not.exist');
    cy.get('[data-cy=countries-sum]').should('contain', '120,000');
  });

  // The numbers of the list picked before must not stay under the name of the list picked now.
  it('shows nothing of the earlier list while the picked one is loading', () => {
    stub();
    cy.intercept('GET', '/api/dashboard/countries/lists', { data: choices });
    cy.intercept('GET', /\/api\/dashboard\/countries(\?.*)?$/, (req) => {
      const id = Number(req.query.list_id || 0);
      if (id === 9) req.reply({ delay: 2000, body: answerFor(9) });
      else req.reply(answerFor(id));
    }).as('countries');
    visitWithFixedClock();
    open();
    cy.get('[data-cy=countries-sum]').should('contain', '900,000');
    cy.get('select[data-cy=countries-scope]').select('9');
    cy.get('[data-cy=countries-loading]').should('be.visible');
    cy.get('[data-cy=countries-sum]').should('not.exist');
    cy.get('[data-cy=countries-total]').should('not.exist');
    cy.get('[data-cy=countries-basis]').should('not.exist');
    cy.get('[data-cy=countries-sum]').should('contain', '4,000');
  });

  // The list is deleted while the card is open: the answer says so, and nothing is asked in
  // its place (an empty scope would be everybody's numbers).
  it('keeps the deleted-list notice when the choices no longer hold the list', () => {
    stub();
    let choicesCalls = 0;
    cy.intercept('GET', '/api/dashboard/countries/lists', (req) => {
      choicesCalls += 1;
      req.reply({ data: choicesCalls === 1 ? choices : { overall: true, lists: lists.filter((l) => l.id !== 41) } });
    }).as('choices');
    const asked = [];
    cy.intercept('GET', /\/api\/dashboard\/countries(\?.*)?$/, (req) => {
      asked.push(req.url);
      if (req.query.list_id === '41') req.reply({ statusCode: 404, body: { message: 'gone' } });
      else req.reply(answerFor(Number(req.query.list_id || 0)));
    }).as('countries');
    visitWithFixedClock();
    open();
    cy.get('[data-cy=countries-sum]').should('contain', '900,000');
    cy.get('select[data-cy=countries-scope]').select('41');
    cy.get('[data-cy=countries-failed]').should('contain', 'no longer exists');
    cy.get('@choices.all').should('have.length', 2);
    cy.get('select[data-cy=countries-scope] option').should('not.contain', 'Teaser list');
    cy.wait(600).then(() => {
      expect(asked.filter((u) => !/list_id=\d+/.test(u)).length, 'asks without a list').to.eq(1); // the first load only
    });
    cy.get('[data-cy=countries-failed]').should('contain', 'no longer exists');
    cy.get('[data-cy=countries-sum]').should('not.exist');
    cy.get('select[data-cy=countries-scope]').select('9');
    cy.get('[data-cy=countries-sum]').should('contain', '4,000');
  });

  // The choices answer after a deleted list arrives late: a pick made meanwhile must stay.
  it('keeps the scope picked while the choices are refreshed after a deleted list', () => {
    stub();
    let choicesCalls = 0;
    cy.intercept('GET', '/api/dashboard/countries/lists', (req) => {
      choicesCalls += 1;
      if (choicesCalls === 1) req.reply({ data: choices });
      else req.reply({ delay: 1500, body: { data: { overall: true, lists: lists.filter((l) => l.id !== 41) } } });
    }).as('choices');
    cy.intercept('GET', /\/api\/dashboard\/countries(\?.*)?$/, (req) => {
      if (req.query.list_id === '41') req.reply({ statusCode: 404, body: { message: 'gone' } });
      else req.reply(answerFor(Number(req.query.list_id || 0)));
    }).as('countries');
    visitWithFixedClock();
    open();
    cy.get('[data-cy=countries-sum]').should('contain', '900,000');
    cy.get('select[data-cy=countries-scope]').select('41');
    cy.get('[data-cy=countries-failed]').should('contain', 'no longer exists');
    cy.get('select[data-cy=countries-scope]').select('all'); // before the refreshed choices are in
    cy.get('[data-cy=countries-sum]').should('contain', '900,000');
    cy.get('@choices.all').should('have.length', 2);
    cy.wait(2000);
    cy.get('select[data-cy=countries-scope]').should('have.value', 'all');
    cy.get('[data-cy=countries-sum]').should('contain', '900,000');
    cy.get('select[data-cy=countries-scope] option').should('not.contain', 'Teaser list');
  });

  it('says it failed, is busy or lost the list, and never shows zeros for that', () => {
    stub();
    let mode = 500;
    cy.intercept('GET', '/api/dashboard/countries/lists', { data: choices }).as('choices');
    cy.intercept('GET', /\/api\/dashboard\/countries(\?.*)?$/, (req) => {
      if (mode) req.reply({ statusCode: mode, body: { message: 'x' } });
      else req.reply(answerFor(Number(req.query.list_id || 0)));
    }).as('countries');
    visitWithFixedClock();
    open();
    cy.get('[data-cy=countries-failed]').should('contain', 'Could not load').and('contain', 'Try again');
    cy.get('[data-cy=countries-table]').should('not.exist');
    cy.get('[data-cy=countries-sum]').should('not.exist');

    cy.then(() => { mode = 503; });
    cy.get('[data-cy=countries-retry]').click();
    cy.get('[data-cy=countries-failed]').should('contain', 'Another count is running');

    cy.then(() => { mode = 0; });
    cy.get('[data-cy=countries-retry]').click();
    cy.get('[data-cy=countries-sum]').should('contain', '900,000');

    // A list that is gone: say so, ask for the choices again, no retry button.
    cy.then(() => { mode = 404; });
    cy.get('select[data-cy=countries-scope]').select('41');
    cy.get('[data-cy=countries-failed]').should('contain', 'no longer exists');
    cy.get('[data-cy=countries-retry]').should('not.exist');
    cy.get('@choices.all').should('have.length', 2);
  });

  it('offers only their own lists to a user of a list role, and nothing to a user without any', () => {
    stub();
    cy.intercept('GET', '/api/profile', (request) => {
      request.continue(({ body }) => {
        body.data.user_role = { id: 9, permissions: ['campaigns:get'] };
        body.data.list_role = { id: 5, name: 'Own', lists: [{ id: 41, name: 'Teaser list', permissions: ['list:get'] }] };
      });
    });
    cy.intercept('GET', '/api/dashboard/countries/lists', { data: { overall: false, lists: [lists[0]] } }).as('choices');
    cy.intercept('GET', /\/api\/dashboard\/countries(\?.*)?$/, (req) => req.reply(answerFor(Number(req.query.list_id || 0)))).as('countries');
    cy.loginAndVisit('/');
    open();
    cy.get('select[data-cy=countries-scope] option').should('have.length', 1).and('contain', 'Teaser list');
    cy.get('[data-cy=countries-sum]').should('contain', '495,251');
    cy.get('@countries.all').should('have.length', 1);
  });

  it('shows no card and asks for nothing when the user may count nothing', () => {
    stub();
    cy.intercept('GET', '/api/profile', (request) => {
      request.continue(({ body }) => {
        body.data.user_role = { id: 9, permissions: ['campaigns:get', 'subscribers:get'] };
        body.data.list_role = { id: 5, name: 'Manage only', lists: [{ id: 41, name: 'Teaser list', permissions: ['list:manage'] }] };
      });
    });
    cy.intercept('GET', '/api/dashboard/countries*').as('any');
    cy.loginAndVisit('/');
    cy.get('[data-cy=stats-noperm]').should('be.visible');
    cy.get('[data-cy=countries-toggle]').should('not.exist');
    cy.get('@any.all').should('have.length', 0);
  });
});

describe('Statistics against the server', () => {
  it('answers the statistics API for an administrator and keeps the dashboard counts', () => {
    cy.loginAndVisit('/');
    // The real queries read every campaign of the database the other specs filled: wait longer.
    cy.get('[data-cy=stats-teams]', { timeout: 30000 }).should('exist');
    cy.request('/api/stats/campaigns').its('body.data.campaigns').should('be.an', 'array');
    cy.request('/api/stats/recipients?by=country').its('body.data').should('be.an', 'array');
    cy.request('/api/dashboard/counts').its('body.data.updated_at').should('match', /^\d{4}-\d{2}-\d{2}T/);
    cy.request({ url: '/api/stats/recipients?by=x', failOnStatusCode: false }).its('status').should('eq', 400);
    // The folded counts stay in the page.
    cy.get('[data-cy=lists] .title').should('exist');
    cy.get('[data-cy=counts-toggle]').click();
    cy.get('[data-cy=lists]').should('be.visible');
  });

  // LST-99: the numbers come from the same counts as the other screens.
  it('counts subscribers per country the way the lists screen and the dashboard counts do', () => {
    cy.loginAndVisit('/');
    cy.request('/api/dashboard/countries').then(({ body: { data } }) => {
      expect(data.basis).to.eq('subscriber_status');
      expect(data.rows.reduce((n, r) => n + r.total, 0)).to.eq(data.total);
      cy.request('/api/dashboard/counts').its('body.data.subscribers.total').should('eq', data.total);
    });
    cy.request('/api/dashboard/countries/lists').then(({ body: { data } }) => {
      expect(data.overall).to.eq(true);
      const plain = data.lists.find((l) => !l.dynamic);
      expect(plain, 'a static list').to.exist;
      cy.request(`/api/dashboard/countries?list_id=${plain.id}`).then(({ body: { data: counted } }) => {
        expect(counted.list_id).to.eq(plain.id);
        expect(counted.rows.reduce((n, r) => n + r.total, 0)).to.eq(counted.total);
        cy.request(`/api/lists/${plain.id}`).its('body.data.subscriber_count').should('eq', counted.total);
      });
    });
    cy.request({ url: '/api/dashboard/countries?list_id=x', failOnStatusCode: false }).its('status').should('eq', 400);
    cy.request({ url: '/api/dashboard/countries?list_id=99999999', failOnStatusCode: false }).its('status').should('eq', 404);
  });
});
