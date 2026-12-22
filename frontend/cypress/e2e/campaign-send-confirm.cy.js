// The window that every start, resume and schedule goes through (LST-48). Synthetic data
// only: two lists with an overlap, a list nobody is on, campaigns made through the API.
const stamp = Date.now();
const win = '[data-cy=send-confirm]';
const ready = () => cy.get(`${win}[data-state=ready]`);
const preflight = '/api/campaigns/*/preflight';
const statusPath = '/api/campaigns/*/status';

let listX;
let listY;
let listEmpty;
const camp = {};

// A blocklisted person is added to the lists first and blocked after: a person who is blocklisted
// from the start gets no subscription rows at all (LST-112).
const person = (n, lists, status = 'enabled') => cy.request('POST', '/api/subscribers', {
  email: `send-${n}-${stamp}@example.invalid.example.net`, name: `Send ${n}`,
  status: status === 'blocklisted' ? 'enabled' : status, lists, preconfirm_subscriptions: true,
}).then(({ body }) => {
  if (status === 'blocklisted') cy.request('PUT', '/api/subscribers/blocklist', { ids: [body.data.id] });
});

const create = (key, data) => cy.request('POST', '/api/campaigns', {
  name: `Send ${key} ${stamp}`,
  subject: `Send ${key} subject`,
  type: 'regular',
  messenger: 'email',
  content_type: 'richtext',
  body: '<p>Hello <a href="{{ UnsubscribeURL }}">leave</a></p>',
  ...data,
}).then(({ body }) => {
  camp[key] = body.data.id;
  return body.data;
});

const row = (key) => cy.contains('tbody tr', `Send ${key} ${stamp}`);

describe('Pre-send confirmation window', () => {
  before(() => {
    cy.loginAndVisit('/admin/campaigns');
    ['X', 'Y', 'Empty'].forEach((n) => {
      cy.request('POST', '/api/lists', {
        name: `Send ${n} ${stamp}`, type: 'private', optin: 'single', no_team: true,
      }).then(({ body }) => {
        if (n === 'X') listX = body.data.id;
        if (n === 'Y') listY = body.data.id;
        if (n === 'Empty') listEmpty = body.data.id;
      });
    });
    cy.then(() => {
      // X has 3 people, Y has 2, one is on both: 4 people in all.
      person(1, [listX]);
      person(2, [listX]);
      person(3, [listX, listY]);
      person(4, [listY]);
      // Blocked: on a list but never sent to, and said so in the window.
      person(5, [listX], 'blocklisted');
      create('page', { lists: [listX] });
      create('list', { lists: [listX, listY] });
      create('empty', { lists: [listEmpty] });
      create('later', { lists: [listX], send_at: new Date(Date.now() + 86400000 * 20).toISOString() });
      create('rule', { lists: [listX], from_email: 'Team <team@crevasse.ai>' });
      create('stale', { lists: [listX] });
      create('unsched', { lists: [listX], send_at: new Date(Date.now() + 86400000 * 25).toISOString() });
      create('resume', { lists: [listX] });
      create('plain', { lists: [listX], content_type: 'plain', body: 'Plain text with no links {{ UnsubscribeURL }}' });
    });
    cy.then(() => {
      cy.request('PUT', `/api/campaigns/${camp.rule}/recent-exclude`, {
        enabled: true, days: 14, scope: 'campaigns', campaign_ids: [camp.empty],
      });
    });
  });

  it('shows the lists as edited, not as saved, and sends to what it showed', () => {
    cy.visit(`/admin/campaigns/${camp.page}`);
    cy.get('.list-selector input').click().type(`Send Y ${stamp}`);
    cy.get('.list-selector .autocomplete a').contains(`Send Y ${stamp}`).click();
    cy.intercept('PUT', statusPath).as('status');
    cy.get('[data-cy=btn-start]').click();

    ready();
    cy.get('[data-cy=send-title]').should('contain', 'Send to 4 people now');
    cy.get('[data-cy=send-campaign]').should('contain', `Send page ${stamp}`);
    cy.get('[data-cy=send-subject]').should('contain', 'Send page subject');
    cy.get('[data-cy=send-from]').should('not.be.empty');
    cy.get(`[data-cy=send-list-${listX}]`).should('contain', `Send X ${stamp}`).and('contain', '3');
    cy.get(`[data-cy=send-list-${listY}]`).should('contain', `Send Y ${stamp}`).and('contain', '2');
    // 3 + 2 on the lists, one person is on both: counted once.
    cy.get('[data-cy=send-recipients]').should('contain', '1 on more than one list counted once, 4 in all')
      .and('contain', '1 blocked, unsubscribed or unconfirmed already left out');
    cy.get('[data-cy=send-check-unsubscribe\\.missing]').should('have.attr', 'data-level', 'ok');
    cy.get('[data-cy=send-ok]').should('contain', 'Send to 4 people').and('not.be.disabled');

    // Saved before the window opened: the campaign already has both lists.
    cy.request(`/api/campaigns/${camp.page}`).its('body.data.lists').should('have.length', 2);

    cy.get('[data-cy=send-ok]').click();
    cy.wait('@status').then(({ request }) => {
      expect(request.body.status).to.equal('running');
      // The time the window read, as the server gave it.
      expect(request.body.updated_at).to.be.a('string').and.match(/^\d{4}-\d{2}-\d{2}T/);
    });
    cy.location('pathname').should('match', /\/admin\/campaigns$/);
    cy.request(`/api/campaigns/${camp.page}`).then(({ body }) => {
      expect(body.data.lists.map((l) => l.id).sort()).to.deep.equal([listX, listY].sort());
    });

    // It really went to the 4 people the window counted, once each, and to nobody else
    // (the blocked person is left out): read the test inbox.
    const want = [1, 2, 3, 4].map((n) => `send-${n}-${stamp}@example.invalid.example.net`).sort();
    const inbox = Cypress.expose('mailpitUrl');
    expect(inbox, 'CYPRESS_mailpitUrl (the test inbox)').to.be.a('string').and.not.be.empty;
    const received = (tries = 30) => cy.request(`${inbox}/api/v1/search?query=${encodeURIComponent('subject:"Send page subject"')}&limit=50`)
      .then(({ body }) => {
        const to = body.messages.flatMap((m) => m.To.map((a) => a.Address)).sort();
        if (to.length < want.length && tries > 0) {
          cy.wait(1000);
          return received(tries - 1);
        }
        return to;
      });
    received().should('deep.equal', want);
    const finished = (tries = 30) => cy.request(`/api/campaigns/${camp.page}`).then(({ body }) => {
      if (body.data.status !== 'finished' && tries > 0) {
        cy.wait(1000);
        return finished(tries - 1);
      }
      return body.data;
    });
    finished().then((c) => {
      expect(c.status).to.equal('finished');
      expect(c.sent).to.equal(4);
    });
  });

  it('opens the same window from the list and leaves the campaign alone when cancelled', () => {
    cy.visit('/admin/campaigns');
    cy.intercept('PUT', statusPath).as('status');
    row('list').find('[data-cy=btn-start]').click();
    ready();
    cy.get('[data-cy=send-campaign]').should('contain', `Send list ${stamp}`);
    cy.get('[data-cy=send-title]').should('contain', 'Send to 4 people now');
    cy.get('[data-cy=send-recipients]').should('contain', '4 in all');
    cy.get('[data-cy=send-cancel]').click();
    cy.get(win).should('not.exist');
    cy.get('@status.all').should('have.length', 0);
    cy.request(`/api/campaigns/${camp.list}`).its('body.data.status').should('eq', 'draft');
  });

  it('cannot be confirmed when nobody would get the mail', () => {
    cy.visit('/admin/campaigns');
    row('empty').find('[data-cy=btn-start]').click();
    ready();
    cy.get('[data-cy=send-title]').should('contain', 'There is nobody to send to');
    cy.get('[data-cy="send-check-recipients.zero"]').should('have.attr', 'data-level', 'block');
    cy.get('[data-cy=send-ok]').should('be.disabled');
    // The summary says it, and the reason is the only line of the checks.
    cy.get('[data-cy=send-zero]').should('contain', 'Nobody can receive it');
    cy.get('[data-cy=send-checks] li').should('have.length', 1);
    cy.get('[data-cy=send-cancel]').click();
    cy.request(`/api/campaigns/${camp.empty}`).its('body.data.status').should('eq', 'draft');
  });

  it('shows the schedule with its time zone', () => {
    cy.visit('/admin/campaigns');
    row('later').find('[data-cy=btn-schedule]').click();
    ready();
    cy.get(`${win}[data-mode=schedule]`).should('exist');
    cy.get('[data-cy=send-title]').should('contain', 'Send to 3 people on');
    cy.get('[data-cy=send-schedule-time]').invoke('text').should('match', /^\d{4}-\d{2}-\d{2} \(.+\) \d{2}:\d{2}$/);
    // No zone stored: Korean time, as the picker (LST-50), whatever this browser's zone is.
    cy.get('[data-cy=send-schedule-zone]').should('contain', 'Asia/Seoul · UTC+9 · the time zone chosen for the schedule');
    cy.get('[data-cy=send-schedule-other]').should('not.exist');
    cy.get('[data-cy=send-schedule-until]').should('contain', 'in about');
    cy.get('[data-cy=send-ok]').should('contain', 'Schedule for 3 people');
    cy.get('[data-cy=send-cancel]').click();
  });

  it('shows the schedule in the time zone it was chosen in, with Korean time beside it', () => {
    // 2027-01-15 14:30 in New York is 2027-01-16 04:30 in Korea.
    cy.then(() => create('nytime', {
      lists: [listX], send_at: '2027-01-15T19:30:00Z', attribs: { axm_send_tz: 'America/New_York' },
    }));
    cy.visit('/admin/campaigns');
    row('nytime').find('[data-cy=btn-schedule]').click();
    ready();
    cy.get('[data-cy=send-schedule-time]').should('contain', '2027-01-15').and('contain', '14:30');
    cy.get('[data-cy=send-schedule-zone]').should('contain', 'America/New_York · UTC-5');
    cy.get('[data-cy=send-schedule-other]').should('contain', '2027-01-16').and('contain', '04:30');
    cy.get('[data-cy=send-cancel]').click();
  });

  it('keeps the schedule when another session schedules the campaign after the list loads', () => {
    cy.then(() => create('scheduled-elsewhere', {
      lists: [listX], send_at: new Date(Date.now() + 86400000).toISOString(),
    }));
    cy.visit('/admin/campaigns');
    row('scheduled-elsewhere').find('[data-cy=btn-schedule]').should('exist');
    cy.then(() => cy.request('PUT', `/api/campaigns/${camp['scheduled-elsewhere']}/status`, { status: 'scheduled' }))
      .its('body.data.status').should('eq', 'scheduled');

    cy.intercept('PUT', statusPath).as('status');
    row('scheduled-elsewhere').find('[data-cy=btn-schedule]').click();
    ready();
    cy.get('[data-cy=send-ok]').should('contain', 'keep the schedule').click();
    cy.get(win).should('not.exist');
    row('scheduled-elsewhere').find('[data-cy=btn-schedule]').should('not.exist');
    cy.get('@status.all').should('have.length', 0);
  });

  it('keeps a newer exclusion rule when an older editor saves only the title', () => {
    let sourceID;
    let targetID;
    let sourceList;
    let targetList;
    const path = (id, suffix = '') => `/api/campaigns/${id}${suffix}`;
    const sourceFinished = (tries = 30) => cy.request(path(sourceID)).then(({ body: { data } }) => {
      if (data.status !== 'finished' && tries > 0) {
        cy.wait(1000);
        return sourceFinished(tries - 1);
      }
      return data;
    });

    cy.request('POST', '/api/lists', {
      name: `Send two-tab target ${stamp}`, type: 'private', optin: 'single', no_team: true,
    }).then(({ body }) => { targetList = body.data.id; });
    cy.request('POST', '/api/lists', {
      name: `Send two-tab source ${stamp}`, type: 'private', optin: 'single', no_team: true,
    }).then(({ body }) => { sourceList = body.data.id; });
    cy.then(() => {
      person('two-tab-shared', [targetList, sourceList]);
      person('two-tab-target-a', [targetList]);
      person('two-tab-target-b', [targetList]);
      person('two-tab-source-only', [sourceList]);
    }).then(() => create('two-tab-source', { lists: [sourceList] }))
      .then(({ id }) => {
        sourceID = id;
        return create('two-tab-target', {
          lists: [targetList], send_at: new Date(Date.now() + 86400000).toISOString(),
        });
      })
      .then(({ id }) => {
        targetID = id;
        return cy.request('PUT', path(id, '/status'), { status: 'scheduled' });
      })
      .then(() => cy.request('PUT', path(sourceID, '/status'), { status: 'running' }))
      .then(() => sourceFinished())
      .its('status').should('eq', 'finished')
      .then(() => cy.visit(`/admin/campaigns/${targetID}`))
      // This API write represents the other tab saving after the first editor loaded its rule.
      .then(() => cy.request('PUT', path(targetID, '/recent-exclude'), {
        enabled: true, days: 14, scope: 'all',
      }))
      .then(() => {
        cy.get('[name=subject]').clear().type(`Send two-tab changed ${stamp}`);
        cy.intercept('PUT', path(targetID)).as('staleEditorSave');
        cy.get('[data-cy=btn-save]').click();
        cy.wait('@staleEditorSave').then(({ request, response }) => {
          expect(request.body).not.to.have.property('recent_rule');
          expect(response.statusCode).to.equal(200);
        });
        cy.get('[data-cy=recent-enabled] input').should('be.checked');
        cy.request(path(targetID, '/recent-exclude')).its('body.data.enabled').should('eq', true);
        cy.request(path(targetID, '/preflight')).its('body.data.will_send').should('eq', 2);
      });
  });

  it('blocks scheduling when recent sends leave nobody and matches the preflight', () => {
    let scheduledSourceID;
    cy.then(() => create('scheduled-zero-source', { lists: [listY] }))
      .then(({ id }) => {
        scheduledSourceID = id;
        return create('scheduled-zero', {
          lists: [listY], send_at: new Date(Date.now() + 86400000).toISOString(),
        });
      })
      .then(({ id }) => cy.wrap(id).as('scheduledZeroID'));
    const path = (id, suffix = '') => `/api/campaigns/${id}${suffix}`;
    const withHistory = (id, tries = 30) => cy.request(path(id, '/preflight')).then(({ body: { data } }) => {
      if (data.will_send > 0 && tries > 0) {
        cy.wait(1000);
        return withHistory(id, tries - 1);
      }
      return data;
    });
    cy.get('@scheduledZeroID').then((id) => {
      cy.request('PUT', path(id, '/recent-exclude'), {
        enabled: true, days: 14, scope: 'campaigns', campaign_ids: [scheduledSourceID],
      });
      cy.request('PUT', `/api/campaigns/${scheduledSourceID}/status`, { status: 'running' });
      return withHistory(id);
    }).its('will_send').should('equal', 0);

    cy.visit('/admin/campaigns');
    row('scheduled-zero').find('[data-cy=btn-schedule]').should('exist');
    cy.get('@scheduledZeroID').then((id) => {
      cy.intercept('GET', path(id, '/preflight')).as('scheduledZeroCheck');
      cy.request({ method: 'PUT', url: path(id, '/status'), body: { status: 'scheduled' }, failOnStatusCode: false })
        .its('status').should('equal', 400);
    });
    row('scheduled-zero').find('[data-cy=btn-schedule]').click();
    cy.wait('@scheduledZeroCheck').its('response.body.data').should((data) => {
      expect(data).to.include({
        mode: 'schedule', recipients: 2, will_send: 0,
      });
      expect(data.recent.excluded).to.equal(2);
    });
    cy.get(`${win}[data-state=ready][data-mode=schedule]`).should('exist');
    cy.get('[data-cy="send-check-recent.all"]').should('have.attr', 'data-level', 'block');
    cy.get('[data-cy=send-ok]').should('be.disabled');
    cy.get('[data-cy=send-cancel]').click();
    cy.get(win).should('not.exist');
    cy.get('@scheduledZeroID').then((id) => cy.request(path(id)))
      .its('body.data.status').should('equal', 'draft');
  });

  it('keeps a dirty recent rule when another editor schedules or unschedules the campaign', () => {
    let sourceList;
    let targetList;
    let sourceID;
    let draftTargetID;
    let scheduledTargetID;
    const path = (id, suffix = '') => `/api/campaigns/${id}${suffix}`;
    const sourceFinished = (id, tries = 30) => cy.request(path(id)).then(({ body: { data } }) => {
      if (data.status !== 'finished' && tries > 0) {
        cy.wait(1000);
        return sourceFinished(id, tries - 1);
      }
      return data;
    });

    cy.request('POST', '/api/lists', {
      name: `Rule race source ${stamp}`, type: 'private', optin: 'single', no_team: true,
    }).then(({ body }) => { sourceList = body.data.id; });
    cy.request('POST', '/api/lists', {
      name: `Rule race target ${stamp}`, type: 'private', optin: 'single', no_team: true,
    }).then(({ body }) => { targetList = body.data.id; });
    cy.then(() => {
      person(`rule-race-shared-${stamp}`, [sourceList, targetList]);
      person(`rule-race-target-a-${stamp}`, [targetList]);
      person(`rule-race-target-b-${stamp}`, [targetList]);
      return create('rule-race-source', { lists: [sourceList] });
    }).then(({ id }) => {
      sourceID = id;
      return cy.request('PUT', path(sourceID, '/status'), { status: 'running' });
    }).then(() => sourceFinished(sourceID)).its('status').should('equal', 'finished')
      .then(() => create('rule-race-draft-target', {
        lists: [targetList], send_at: new Date(Date.now() + 86400000).toISOString(),
      }))
      .then(({ id }) => {
        draftTargetID = id;
        return cy.visit(`/admin/campaigns/${id}`);
      })
      .then(() => {
        cy.get('[data-cy=recent-enabled] .check').click();
        cy.get('[name=subject]').clear().type(`Draft race saved ${stamp}`);
        // A second editor schedules after this editor loaded the draft.
        cy.request('PUT', path(draftTargetID, '/status'), { status: 'scheduled' });
        cy.intercept('PUT', path(draftTargetID)).as('draftRaceSave');
        cy.get('[data-cy=btn-save]').click();
        cy.wait('@draftRaceSave').then(({ request, response }) => {
          expect(request.body.recent_rule).to.include({ enabled: true });
          expect(response.statusCode).to.equal(200);
          expect(response.body.data.status).to.equal('scheduled');
        });
        cy.get(`${win}[data-state=ready][data-mode=scheduled]`);
        cy.get('[data-cy=send-ok]').click();
        cy.get(win).should('not.exist');
        cy.request(path(draftTargetID, '/recent-exclude')).its('body.data.enabled').should('equal', true);
        cy.request(path(draftTargetID, '/preflight')).its('body.data.will_send').should('equal', 2);
      })
      .then(() => create('rule-race-scheduled-target', {
        lists: [targetList], send_at: new Date(Date.now() + 86400000).toISOString(),
      }))
      .then(({ id }) => {
        scheduledTargetID = id;
        return cy.request('PUT', path(id, '/status'), { status: 'scheduled' })
          .then(() => cy.visit(`/admin/campaigns/${id}`));
      })
      .then(() => {
        cy.get('[data-cy=recent-enabled] .check').click();
        // A second editor unschedules after this editor loaded the scheduled campaign.
        cy.request('PUT', path(scheduledTargetID, '/status'), { status: 'draft' });
        cy.intercept('PUT', path(scheduledTargetID)).as('scheduledRaceSave');
        cy.get('[data-cy=btn-save]').click();
        cy.wait('@scheduledRaceSave').then(({ request, response }) => {
          expect(request.body.recent_rule).to.include({ enabled: true });
          expect(response.statusCode).to.equal(200);
          expect(response.body.data.status).to.equal('draft');
        });
        cy.get('[data-cy=recent-enabled] input').should('be.checked');
        cy.request(path(scheduledTargetID, '/recent-exclude')).its('body.data.enabled').should('equal', true);
        cy.request('PUT', path(scheduledTargetID, '/status'), { status: 'scheduled' });
        cy.request(path(scheduledTargetID, '/preflight')).its('body.data.will_send').should('equal', 2);
      });
  });

  it('says in the window that a saved exclusion rule is applied and what goes out, from the list too', () => {
    cy.visit('/admin/campaigns');
    row('rule').find('[data-cy=btn-start]').click();
    ready();
    cy.get('[data-cy="send-check-recent.notApplied"]').should('not.exist');
    cy.get('[data-cy="send-check-recent.applied"]').should('have.attr', 'data-level', 'info').and('contain', 'last 14 days');
    // Information, not a warning: the button does not turn into "anyway".
    cy.get('[data-cy=send-sub]').should('not.contain', 'warning');
    cy.get('[data-cy=send-ok]').should('contain', 'Send to 3 people').and('not.contain', 'anyway').and('not.be.disabled');
    cy.get('[data-cy=send-cancel]').click();
  });

  it('reads the campaign again when it changed while the window was open', () => {
    cy.visit('/admin/campaigns');
    cy.intercept('PUT', statusPath).as('status');
    row('stale').find('[data-cy=btn-start]').click();
    ready();
    cy.get('[data-cy=send-title]').should('contain', 'Send to 3 people now');

    // Somebody changes the campaign: another list, another subject.
    cy.request('PUT', `/api/campaigns/${camp.stale}`, {
      name: `Send stale ${stamp}`, subject: 'Send stale changed', type: 'regular', messenger: 'email', lists: [listX, listY],
      content_type: 'richtext', body: '<p>Hello <a href="{{ UnsubscribeURL }}">leave</a></p>',
    });
    cy.get('[data-cy=send-ok]').click();
    // Read again before anything is sent: the change is shown first.
    ready();
    cy.get('[data-cy=send-title]').should('have.text', 'The campaign changed in the meantime');
    cy.get('@status.all').should('have.length', 0);
    // The title says that it changed (approved design A7); the counts say what changed, in place.
    cy.get('[data-cy=send-title]').should('have.text', 'The campaign changed in the meantime');
    cy.get('[data-cy=send-sub]').should('contain', 'loaded again');
    cy.get(`${win} .notification`).should('not.exist');
    cy.get('[data-cy=send-recipients]').should('contain', '4 in all');
    cy.get('[data-cy=send-recipients-was]').should('have.text', 'before: 3');
    cy.get('[data-cy=send-subject]').should('contain', 'Send stale changed');
    cy.get('[data-cy=send-ok]').should('contain', 'Send to 4 people');
    cy.request(`/api/campaigns/${camp.stale}`).its('body.data.status').should('eq', 'draft');

    // Confirming what is now shown goes through.
    cy.get('[data-cy=send-ok]').click();
    cy.wait('@status').its('response.statusCode').should('eq', 200);
    cy.get(win).should('not.exist');
  });

  it('is refused by the server (409) when only the change time of the campaign moved, and reads again', () => {
    cy.then(() => create('touch', { lists: [listX] }));
    cy.visit('/admin/campaigns');
    cy.intercept('PUT', statusPath).as('status');
    row('touch').find('[data-cy=btn-start]').click();
    ready();
    // Saved again as it is: nothing the window shows changes, but the campaign's updated_at does.
    cy.then(() => cy.request(`/api/campaigns/${camp.touch}`).then(({ body }) => {
      const c = body.data;
      cy.request('PUT', `/api/campaigns/${camp.touch}`, {
        name: c.name, subject: c.subject, type: 'regular', messenger: 'email', lists: [listX], content_type: c.content_type, body: c.body,
      });
    }));
    cy.get('[data-cy=send-ok]').click();
    cy.wait('@status').its('response.statusCode').should('eq', 409);
    ready();
    cy.get('[data-cy=send-title]').should('have.text', 'The campaign changed in the meantime');
    cy.get('[data-cy=send-ok]').click();
    cy.wait('@status').its('response.statusCode').should('eq', 200);
    cy.get(win).should('not.exist');
  });

  it('shows again when the checks came out otherwise, though the campaign did not change', () => {
    // A template of its own, with the pixel; it loses it while the window is open.
    let tpl;
    cy.request('POST', '/api/templates', {
      name: `Send shared ${stamp}`, type: 'campaign',
      body: '<html><body>{{ template "content" . }}<a href="{{ UnsubscribeURL }}">leave</a>{{ TrackView }}</body></html>',
    }).then(({ body }) => { tpl = body.data.id; });
    cy.then(() => create('shared', { lists: [listX], content_type: 'html', body: '<p>Hi</p>', template_id: tpl }));
    cy.visit('/admin/campaigns');
    cy.intercept('PUT', statusPath).as('status');
    row('shared').find('[data-cy=btn-start]').click();
    ready();
    cy.get('[data-cy=send-check-tracking]').should('have.attr', 'data-level', 'ok');
    cy.then(() => cy.request('PUT', `/api/templates/${tpl}`, {
      name: `Send shared ${stamp}`, type: 'campaign',
      body: '<html><body>{{ template "content" . }}<a href="{{ UnsubscribeURL }}">leave</a></body></html>',
    }));
    cy.get('[data-cy=send-ok]').click();
    ready();
    cy.get('[data-cy=send-sub]').should('contain', 'The checks came out otherwise');
    cy.get('[data-cy=send-checks]').should('contain', 'There is no view tracking');
    cy.get('@status.all').should('have.length', 0);
    cy.get('[data-cy=send-cancel]').click();
  });

  it('asks for what the campaign is now when the schedule was taken off under the window', () => {
    cy.visit('/admin/campaigns');
    cy.intercept('PUT', statusPath).as('status');
    row('unsched').find('[data-cy=btn-schedule]').click();
    ready();
    cy.get(`${win}[data-mode=schedule]`).should('exist');
    cy.request('PUT', `/api/campaigns/${camp.unsched}`, {
      name: `Send unsched ${stamp}`, subject: 'Send unsched subject', type: 'regular', messenger: 'email', lists: [listX],
      content_type: 'richtext', body: '<p>Hello <a href="{{ UnsubscribeURL }}">leave</a></p>', send_at: null,
    });
    cy.get('[data-cy=send-ok]').click();
    // Read again before anything is sent: the change is shown first.
    ready();
    cy.get('[data-cy=send-title]').should('have.text', 'The campaign changed in the meantime');
    cy.get('@status.all').should('have.length', 0);
    cy.get(`${win}[data-mode=start]`).should('exist');
    // The title says that it changed (A7); the time row and the button say what it does now.
    cy.get('[data-cy=send-title]').should('have.text', 'The campaign changed in the meantime');
    cy.get('[data-cy=send-when]').should('contain', 'right away');
    cy.get('[data-cy=send-ok]').should('contain', 'Send to');
    // The second confirmation is a start, not the schedule that no longer exists.
    cy.get('[data-cy=send-ok]').click();
    cy.wait('@status').then(({ request, response }) => {
      expect(request.body.status).to.equal('running');
      expect(response.statusCode).to.equal(200);
    });
    cy.get(win).should('not.exist');
  });

  it('shows a resumed campaign with who is left', () => {
    cy.visit('/admin/campaigns');
    // A paused campaign is not made here: the answer of the server is changed to one.
    cy.intercept('GET', preflight, (req) => {
      req.continue((res) => {
        const d = res.body.data;
        Object.assign(d, { mode: 'resume', status: 'paused', remaining: 12, sent: 180, to_send: 300 });
      });
    }).as('pf');
    row('resume').find('[data-cy=btn-start]').click();
    cy.wait('@pf');
    ready();
    cy.get(`${win}[data-mode=resume]`).should('exist');
    cy.get('[data-cy=send-title]').should('contain', 'Resume sending to about 12 remaining people');
    cy.get('[data-cy=send-progress]').should('contain', '180 sent of 300');
    cy.get('[data-cy=send-ok]').should('contain', 'Resume for about 12 people');
    cy.get('[data-cy=send-cancel]').click();
  });

  it('explains held recipients when their source campaign no longer exists', () => {
    cy.visit('/admin/campaigns');
    cy.intercept('GET', preflight, (req) => {
      req.continue((res) => {
        const d = res.body.data;
        Object.assign(d, {
          mode: 'scheduled', status: 'scheduled', resumed: true,
          recipients: 2, remaining: 0, will_send: 0,
          recent: { enabled: false, days: 0, scope: '', excluded: 2, held: 2 },
        });
        d.checks = [{ key: 'recent.heldAll', level: 'block', params: { held: 2 } }];
      });
    }).as('missingRecentSource');
    row('later').find('[data-cy=btn-schedule]').click();
    cy.wait('@missingRecentSource');
    ready();
    cy.get('[data-cy="send-check-recent.heldAll"]').should('have.attr', 'data-level', 'block')
      .and('contain', '2 people already left out')
      .and('contain', 'cannot be changed after sending starts')
      .and('contain', 'Create a new campaign')
      .and('not.contain', 'last 0 days')
      .and('not.contain', 'Turn the rule off');
    cy.get('[data-cy=send-cancel]').click();
  });

  it('rejects enabling an all-excluding rule while editing a scheduled campaign', () => {
    let sourceID;
    cy.then(() => create('edit-zero-source', { lists: [listY] }))
      .then(({ id }) => {
        sourceID = id;
        return create('edit-zero-target', {
          lists: [listY], send_at: new Date(Date.now() + 86400000).toISOString(),
        });
      })
      .then(({ id }) => {
        camp['edit-zero-target'] = id;
        return cy.request('PUT', `/api/campaigns/${id}/status`, { status: 'scheduled' });
      })
      .then(() => cy.request('PUT', `/api/campaigns/${sourceID}/status`, { status: 'running' }))
      .then(() => sourceFinished())
      .its('status').should('eq', 'finished')
      .then(() => {
        cy.visit(`/admin/campaigns/${camp['edit-zero-target']}`);
      })
      .then(() => {
        cy.get('[data-cy=recent-enabled] .check').click();
        cy.intercept('PUT', `/api/campaigns/${camp['edit-zero-target']}`).as('editZero');
        cy.get('[data-cy=btn-save]').click();
        cy.wait('@editZero').then(({ request, response }) => {
          expect(request.body.recent_rule).to.include({ enabled: true, days: 14, scope: 'all' });
          expect(response.statusCode).to.equal(400);
        });
        cy.get('.toast.is-danger').should('contain', '0 recipients');
        cy.request(`/api/campaigns/${camp['edit-zero-target']}`).its('body.data.status').should('eq', 'scheduled');
        cy.request(`/api/campaigns/${camp['edit-zero-target']}/recent-exclude`)
          .its('body.data.enabled').should('eq', false);
      });

    function sourceFinished(tries = 30) {
      return cy.request(`/api/campaigns/${sourceID}`).then(({ body: { data } }) => {
        if (data.status !== 'finished' && tries > 0) {
          cy.wait(1000);
          return sourceFinished(tries - 1);
        }
        return data;
      });
    }
  });

  it('blocks the start when the recent rule excludes every eligible recipient', () => {
    cy.visit('/admin/campaigns');
    cy.intercept('GET', preflight, (req) => {
      req.continue((res) => {
        const d = res.body.data;
        d.will_send = 0;
        d.recent.excluded = d.recipients;
        d.checks = d.checks.filter((check) => check.key !== 'recent.applied');
        d.checks.unshift({ key: 'recent.all', level: 'block', params: { days: d.recent.days } });
      });
    }).as('pf');
    row('rule').find('[data-cy=btn-start]').click();
    cy.wait('@pf');
    ready();
    cy.get('[data-cy="send-check-recent.all"]').should('have.attr', 'data-level', 'block');
    cy.get('[data-cy="send-check-recent.applied"]').should('not.exist');
    cy.get('[data-cy=send-ok]').should('be.disabled');
    cy.get('[data-cy=send-cancel]').click();
  });

  it('shows remaining recipients and the exclusion history when resuming with the rule', () => {
    cy.visit('/admin/campaigns');
    cy.intercept('GET', preflight, (req) => {
      req.continue((res) => {
        const d = res.body.data;
        Object.assign(d, {
          mode: 'resume', status: 'paused', remaining: 12, sent: 180, to_send: 300,
          recent: { enabled: true, days: 14, scope: 'all', excluded: 7, held: 5 },
        });
        d.checks.push({
          key: 'recent.applied', level: 'info', params: { days: 14, held: 5, fresh: 2 },
        });
      });
    }).as('pf');
    row('resume').find('[data-cy=btn-start]').click();
    cy.wait('@pf');
    ready();
    cy.get('[data-cy=send-title]').should('contain', 'Resume sending to about 12 remaining people');
    cy.get('[data-cy=send-recipients]').should('contain', '12');
    cy.get('[data-cy=send-progress]').should('not.exist');
    cy.get('[data-cy="send-check-recent.applied"]').should('contain', '5').and('contain', '2');
    cy.get('[data-cy=send-cancel]').click();
  });

  it('offers a retry and a way on when the checks cannot be read', () => {
    cy.visit('/admin/campaigns');
    cy.intercept('GET', preflight, { statusCode: 500, body: { message: 'boom' } }).as('pf');
    cy.intercept('PUT', statusPath, { statusCode: 200, body: { data: { status: 'running' } } }).as('status');
    row('resume').find('[data-cy=btn-start]').click();
    cy.wait('@pf');
    cy.get(`${win}[data-state=error]`).should('exist');
    // Which campaign it would go on for is still said.
    cy.get('[data-cy=send-error] [data-cy=send-campaign]').should('contain', `Send resume ${stamp}`);
    // No subject without a reading: a Subject header (the campaign's or the SMTP server's) may
    // replace it. The row says so (approved design A6 has the row).
    cy.get('[data-cy=send-error] [data-cy=send-subject-unknown]').should('contain', 'Cannot be confirmed');
    // The box keeps its heading (approved design A6), with the reason and a retry button.
    cy.get('[data-cy=send-error] [data-cy=send-checks] .send-checks-head').should('have.text', 'Checks before sending');
    cy.get('[data-cy=send-error] [data-cy=send-checks]').should('contain', 'Could not get the number of recipients');
    cy.get('[data-cy=send-error-reason]').should('have.text', 'boom');
    cy.get('[data-cy=send-retry]').should('match', 'button');
    cy.get('[data-cy=send-ok]').should('contain', 'Go on without the count').click();
    // Without what was read, nothing is compared.
    cy.wait('@status').its('request.body').should('deep.equal', { status: 'running' });
  });

  it('reads the checks again with the retry button', () => {
    cy.visit('/admin/campaigns');
    cy.intercept('GET', preflight, { statusCode: 503, body: { message: 'Service unavailable' } }).as('pfDown');
    row('resume').find('[data-cy=btn-start]').click();
    cy.wait('@pfDown');
    cy.get(`${win}[data-state=error]`).should('exist');
    cy.intercept('GET', preflight, (req) => { req.continue(); }).as('pfUp');
    cy.get('[data-cy=send-retry]').click();
    cy.wait('@pfUp');
    ready();
    cy.get('[data-cy=send-title]').should('contain', 'people now');
    cy.get('[data-cy=send-ok]').should('not.be.disabled');
    cy.get('[data-cy=send-cancel]').click();
    cy.get(win).should('not.exist');
  });

  it('says which campaign it is while it reads, and does not call a plain text mail tracked', () => {
    cy.visit('/admin/campaigns');
    cy.intercept('GET', preflight, (req) => { req.on('response', (res) => { res.setDelay(1500); }); }).as('slowPf');
    row('plain').find('[data-cy=btn-start]').click();
    cy.get('[data-cy=send-loading] [data-cy=send-campaign]').should('contain', `Send plain ${stamp}`);
    cy.get('[data-cy=send-ok]').should('be.disabled');
    ready();
    cy.get('[data-cy=send-check-tracking]').should('have.length', 1).and('have.attr', 'data-level', 'info')
      .and('contain', 'plain text e-mail records no views');
    cy.get('[data-cy=send-checks]').should('not.contain', 'are tracked');
    cy.get('[data-cy=send-cancel]').click();
  });

  it('says that the send time passed while the window was open, and does not send then', () => {
    cy.intercept('PUT', statusPath).as('status');
    cy.then(() => create('soon', { lists: [listX], send_at: new Date(Date.now() + 8000).toISOString() }));
    cy.visit('/admin/campaigns');
    row('soon').find('[data-cy=btn-schedule]').click();
    ready();
    cy.get('[data-cy="send-check-schedule.past"]').should('not.exist');
    cy.get('[data-cy=send-schedule-until]').should('be.visible');
    // The time comes while the window is open: the same warning as a fresh read gives.
    cy.get('[data-cy="send-check-schedule.past"]', { timeout: 15000 }).should('have.attr', 'data-level', 'warn');
    cy.get('[data-cy=send-schedule-until]').should('not.exist');
    cy.get('[data-cy=send-ok]').should('contain', 'anyway');
    cy.then(() => cy.request(`/api/campaigns/${camp.soon}/preflight`)).its('body.data.checks')
      .should((checks) => { expect(checks.map((c) => `${c.key}=${c.level}`)).to.include('schedule.past=warn'); });
    cy.get('@status.all').should('have.length', 0);
    cy.get('[data-cy=send-cancel]').click();
    cy.get(win).should('not.exist');
  });

  it('shows a templated subject or Subject header as the mail has it', () => {
    let listS;
    cy.request('POST', '/api/lists', {
      name: `Send S ${stamp}`, type: 'private', optin: 'single', no_team: true,
    }).then(({ body }) => { listS = body.data.id; });
    cy.then(() => {
      person('s1', [listS]);
      create('subjuuid', { lists: [listS], subject: 'Send uuid {{ .Campaign.UUID }}' });
      create('subjhead', { lists: [listS], subject: 'Send plain field', headers: [{ Subject: 'Send head {{ .Campaign.Name }}' }] });
    });
    const inbox = Cypress.expose('mailpitUrl');
    expect(inbox, 'CYPRESS_mailpitUrl (the test inbox)').to.be.a('string').and.not.be.empty;
    const to = `send-s1-${stamp}@example.invalid.example.net`;
    const received = (subject, tries = 30) => cy.request(`${inbox}/api/v1/search?query=${encodeURIComponent(`to:"${to}" subject:"${subject}"`)}`)
      .then(({ body }) => {
        if (!body.messages.length && tries > 0) {
          cy.wait(1000);
          return received(subject, tries - 1);
        }
        return body.messages.map((m) => m.Subject);
      });
    ['subjuuid', 'subjhead'].forEach((key) => {
      cy.visit('/admin/campaigns');
      row(key).find('[data-cy=btn-start]').click();
      ready();
      cy.get('[data-cy=send-subject-rendered]').should('be.visible');
      cy.get('[data-cy=send-subject-text]').invoke('text').then((text) => {
        const shown = text.trim();
        expect(shown).to.match(/^Send (uuid|head) /);
        expect(shown).to.not.contain('{{').and.not.contain('00000000-0000');
        cy.get('[data-cy=send-ok]').click();
        cy.get(win).should('not.exist');
        received(shown).should('deep.equal', [shown]);
      });
    });
  });

  it('says that a Cc header sends every mail to one more address, as the inbox shows', () => {
    let listC2;
    const desk = `desk-${stamp}@example.invalid.example.net`;
    cy.request('POST', '/api/lists', {
      name: `Send CC ${stamp}`, type: 'private', optin: 'single', no_team: true,
    }).then(({ body }) => { listC2 = body.data.id; });
    cy.then(() => {
      person('cc1', [listC2]);
      person('cc2', [listC2]);
      create('cc', { lists: [listC2], subject: 'Send cc subject', headers: [{ Cc: desk }] });
    });
    cy.visit('/admin/campaigns');
    row('cc').find('[data-cy=btn-start]').click();
    ready();
    cy.get('[data-cy=send-title]').should('contain', 'Send to 2 people now');
    // Said once, in the checks (approved design: no box of its own under the recipients).
    cy.get('[data-cy=send-copies]').should('not.exist');
    cy.get('[data-cy="send-check-mail.copies"]').should('have.attr', 'data-level', 'warn')
      .and('contain', desk).and('contain', '2 more mails');
    cy.get('[data-cy=send-ok]').click();
    cy.get(win).should('not.exist');
    const inbox = Cypress.expose('mailpitUrl');
    const received = (tries = 30) => cy.request(`${inbox}/api/v1/search?query=${encodeURIComponent('subject:"Send cc subject"')}`)
      .then(({ body }) => {
        if (body.messages.length < 2 && tries > 0) {
          cy.wait(1000);
          return received(tries - 1);
        }
        return body.messages;
      });
    received().then((messages) => {
      expect(messages).to.have.length(2);
      messages.forEach((m) => expect(m.Cc.map((a) => a.Address)).to.deep.equal([desk]));
    });
  });

  it('shows a schedule moved to another zone at the same wall time as a change', () => {
    cy.then(() => create('tzmove', {
      lists: [listX], send_at: '2027-01-15T19:30:00Z', attribs: { axm_send_tz: 'America/New_York' },
    }));
    cy.visit('/admin/campaigns');
    cy.intercept('PUT', statusPath).as('status');
    row('tzmove').find('[data-cy=btn-schedule]').click();
    ready();
    // 14:30 in Los Angeles: the same wall time, three hours later.
    cy.then(() => cy.request(`/api/campaigns/${camp.tzmove}`).then(({ body }) => {
      const c = body.data;
      cy.request('PUT', `/api/campaigns/${camp.tzmove}`, {
        name: c.name, subject: c.subject, type: 'regular', messenger: 'email', lists: [listX], content_type: c.content_type,
        body: c.body, send_at: '2027-01-15T22:30:00Z', attribs: { axm_send_tz: 'America/Los_Angeles' },
      });
    }));
    cy.get('[data-cy=send-ok]').click();
    ready();
    cy.get('[data-cy=send-title]').should('have.text', 'The campaign changed in the meantime');
    cy.get('[data-cy=send-schedule-zone]').should('contain', 'America/Los_Angeles');
    cy.get('[data-cy=send-when-was]').should('contain', 'America/New_York');
    cy.get('@status.all').should('have.length', 0);
    cy.get('[data-cy=send-cancel]').click();
  });

  it('sends at once a subject with the change time, which is rendered anew at each reading', () => {
    cy.then(() => create('stamped', { lists: [listX], subject: 'Issue {{ .Campaign.UpdatedAt }}' }));
    cy.visit('/admin/campaigns');
    cy.intercept('PUT', statusPath, { statusCode: 200, body: { data: { status: 'running' } } }).as('status');
    row('stamped').find('[data-cy=btn-start]').click();
    ready();
    cy.get('[data-cy=send-subject-rendered]').should('have.attr', 'data-note', 'varies');
    cy.get('[data-cy=send-ok]').click();
    // The reading before sending renders another subject, but that is not a change.
    cy.wait('@status').its('request.body.status').should('eq', 'running');
    cy.get(win).should('not.exist');
  });

  it('shows the From row again when it comes to be taken from each subscriber', () => {
    cy.then(() => create('fromsub', { lists: [listX], headers: [{ From: 'Desk <desk@crevasse.ai>' }] }));
    cy.visit('/admin/campaigns');
    cy.intercept('PUT', statusPath).as('status');
    row('fromsub').find('[data-cy=btn-start]').click();
    ready();
    cy.get('[data-cy=send-from-per-subscriber]').should('not.exist');
    // The same address for the example subscriber, but each person's owner for the others.
    cy.then(() => cy.request(`/api/campaigns/${camp.fromsub}`).then(({ body }) => {
      const c = body.data;
      cy.request('PUT', `/api/campaigns/${camp.fromsub}`, {
        name: c.name, subject: c.subject, type: 'regular', messenger: 'email', lists: [listX], content_type: c.content_type, body: c.body,
        headers: [{ From: '{{ with .Subscriber.Attribs.owner }}{{ . }}{{ else }}Desk <desk@crevasse.ai>{{ end }}' }],
      });
    }));
    cy.get('[data-cy=send-ok]').click();
    ready();
    cy.get('[data-cy=send-title]').should('have.text', 'The campaign changed in the meantime');
    cy.get('[data-cy=send-from]').should('be.visible');
    cy.get('[data-cy=send-from-per-subscriber]').should('be.visible');
    cy.get('@status.all').should('have.length', 0);
    cy.get('[data-cy=send-cancel]').click();
  });

  it('does not send when the checks cannot be read again before sending', () => {
    cy.then(() => create('reread', { lists: [listX] }));
    cy.visit('/admin/campaigns');
    cy.intercept('PUT', statusPath).as('status');
    row('reread').find('[data-cy=btn-start]').click();
    ready();
    cy.intercept('GET', preflight, { statusCode: 503, body: { message: 'Service unavailable' } }).as('pfDown');
    cy.get('[data-cy=send-ok]').click();
    cy.wait('@pfDown');
    // As when the checks cannot be loaded (A6): try again, or go on knowingly without them.
    cy.get(`${win}[data-state=error]`).should('exist');
    cy.get('[data-cy=send-retry]').should('be.visible');
    cy.get('[data-cy=send-ok]').should('contain', 'Go on without the count');
    cy.get('@status.all').should('have.length', 0);
    cy.get('[data-cy=send-cancel]').click();
  });

  it('still compares a fixed Bcc beside a subject with the change time', () => {
    cy.then(() => create('stampbcc', { lists: [listX], subject: 'Issue {{ .Campaign.UpdatedAt }}', headers: [{ Bcc: 'archive@crevasse.ai' }] }));
    cy.visit('/admin/campaigns');
    cy.intercept('PUT', statusPath).as('status');
    row('stampbcc').find('[data-cy=btn-start]').click();
    ready();
    cy.get('[data-cy="send-check-mail.copies"]').should('contain', 'archive@crevasse.ai');
    // Another Bcc while the window is open. The reading before sending must see it: no status
    // request goes out (the old comparison skipped the Bcc and left it to a 409).
    cy.then(() => cy.request(`/api/campaigns/${camp.stampbcc}`).then(({ body }) => {
      const c = body.data;
      cy.request('PUT', `/api/campaigns/${camp.stampbcc}`, {
        name: c.name, subject: c.subject, type: 'regular', messenger: 'email', lists: [listX], content_type: c.content_type, body: c.body,
        headers: [{ Bcc: 'partner@crevasse.ai' }],
      });
    }));
    cy.get('[data-cy=send-ok]').click();
    ready();
    cy.get('[data-cy=send-title]').should('have.text', 'The campaign changed in the meantime');
    cy.get('[data-cy="send-check-mail.copies"]').should('contain', 'partner@crevasse.ai');
    cy.get('@status.all').should('have.length', 0);
    cy.get('[data-cy=send-cancel]').click();
  });

  it('shows the subject the mail goes out with when the checks cannot be read again', () => {
    cy.then(() => create('hdrsubj', { lists: [listX], subject: 'Internal review only', headers: [{ Subject: 'Weekend issue for subscribers' }] }));
    cy.visit('/admin/campaigns');
    cy.intercept('PUT', statusPath).as('status');
    row('hdrsubj').find('[data-cy=btn-start]').click();
    ready();
    cy.get('[data-cy=send-subject-text]').should('have.text', 'Weekend issue for subscribers');
    cy.intercept('GET', preflight, { statusCode: 503, body: { message: 'Service unavailable' } }).as('pfDown');
    cy.get('[data-cy=send-ok]').click();
    cy.wait('@pfDown');
    cy.get(`${win}[data-state=error]`).should('exist');
    cy.get('[data-cy=send-error] [data-cy=send-subject]').should('contain', 'Weekend issue for subscribers')
      .and('not.contain', 'Internal review only');
    cy.get('[data-cy=send-cancel]').click();
    // Not read at all: the subject field is not shown as the subject, a header replaces it.
    row('hdrsubj').find('[data-cy=btn-start]').click();
    cy.wait('@pfDown');
    cy.get(`${win}[data-state=error]`).should('exist');
    cy.get('[data-cy=send-error] [data-cy=send-subject-unknown]').should('be.visible');
    cy.get('@status.all').should('have.length', 0);
    cy.get('[data-cy=send-cancel]').click();
  });

  it('compares a fixed Bcc beside a Cc that varies, and a Subject header beside a Date subject', () => {
    cy.then(() => create('ccvar', {
      lists: [listX], subject: 'On {{ Date "2006-01-02" }}',
      headers: [{ Cc: 'desk-{{ .Campaign.UpdatedAt.Time.Format "0405" }}@crevasse.ai', Bcc: 'archive@crevasse.ai', Subject: 'Delivery - Standard' }],
    }));
    cy.visit('/admin/campaigns');
    cy.intercept('PUT', statusPath).as('status');
    row('ccvar').find('[data-cy=btn-start]').click();
    ready();
    cy.get('[data-cy=send-subject-text]').should('have.text', 'Delivery - Standard');
    cy.then(() => cy.request(`/api/campaigns/${camp.ccvar}`).then(({ body }) => {
      const c = body.data;
      cy.request('PUT', `/api/campaigns/${camp.ccvar}`, {
        name: c.name, subject: c.subject, type: 'regular', messenger: 'email', lists: [listX], content_type: c.content_type, body: c.body,
        headers: [{ Cc: c.headers[0].Cc, Bcc: 'partner@crevasse.ai', Subject: 'Delivery - Express' }],
      });
    }));
    cy.get('[data-cy=send-ok]').click();
    ready();
    // Both changes are shown before anything is sent.
    cy.get('[data-cy=send-title]').should('have.text', 'The campaign changed in the meantime');
    cy.get('[data-cy=send-subject-text]').should('have.text', 'Delivery - Express');
    cy.get('[data-cy="send-check-mail.copies"]').should('contain', 'partner@crevasse.ai');
    cy.get('@status.all').should('have.length', 0);
    cy.get('[data-cy=send-cancel]').click();
  });

  it('sends at once a header that prints a subject with the time to the second', () => {
    cy.then(() => create('subjhdrtime', { lists: [listX], subject: 'Issue {{ Date "15:04:05" }}', headers: [{ Subject: '[News] {{ .Subject }}' }] }));
    cy.visit('/admin/campaigns');
    cy.intercept('PUT', statusPath, { statusCode: 200, body: { data: { status: 'running' } } }).as('status');
    row('subjhdrtime').find('[data-cy=btn-start]').click();
    ready();
    cy.get('[data-cy=send-subject-rendered]').should('have.attr', 'data-note', 'varies');
    cy.wait(1300);
    cy.get('[data-cy=send-ok]').click();
    cy.wait('@status').its('request.body.status').should('eq', 'running');
    cy.get(win).should('not.exist');
  });

  it('compares a fixed Bcc that shares an address with a Cc that varies', () => {
    cy.then(() => create('ccbccshare', {
      lists: [listX], subject: 'Fixed',
      headers: [{ Cc: '{{ if .Campaign.StartedAt.Valid }}desk@crevasse.ai{{ else }}support@crevasse.ai{{ end }}', Bcc: 'desk@crevasse.ai, archive@crevasse.ai' }],
    }));
    cy.visit('/admin/campaigns');
    cy.intercept('PUT', statusPath).as('status');
    row('ccbccshare').find('[data-cy=btn-start]').click();
    ready();
    cy.then(() => cy.request(`/api/campaigns/${camp.ccbccshare}`).then(({ body }) => {
      const c = body.data;
      cy.request('PUT', `/api/campaigns/${camp.ccbccshare}`, {
        name: c.name, subject: c.subject, type: 'regular', messenger: 'email', lists: [listX], content_type: c.content_type, body: c.body,
        headers: [{ Cc: c.headers[0].Cc, Bcc: 'desk@crevasse.ai, partner@crevasse.ai' }],
      });
    }));
    cy.get('[data-cy=send-ok]').click();
    ready();
    cy.get('[data-cy=send-title]').should('have.text', 'The campaign changed in the meantime');
    cy.get('[data-cy="send-check-mail.copies"]').should('contain', 'partner@crevasse.ai');
    cy.get('@status.all').should('have.length', 0);
    cy.get('[data-cy=send-cancel]').click();
  });

  it('shows a list renamed while the window is open before sending', () => {
    let listR;
    cy.request('POST', '/api/lists', {
      name: `Send R ${stamp}`, type: 'private', optin: 'single', no_team: true,
    }).then(({ body }) => { listR = body.data.id; });
    cy.then(() => {
      person('r1', [listR]);
      create('renamed', { lists: [listR] });
    });
    cy.visit('/admin/campaigns');
    cy.intercept('PUT', statusPath).as('status');
    row('renamed').find('[data-cy=btn-start]').click();
    ready();
    cy.get('[data-cy=send-lists]').should('contain', `Send R ${stamp}`);
    cy.then(() => cy.request('PUT', `/api/lists/${listR}`, { name: `Event guests ${stamp}`, type: 'private', optin: 'single' }));
    cy.get('[data-cy=send-ok]').click();
    ready();
    cy.get('[data-cy=send-lists]').should('contain', `Event guests ${stamp}`);
    cy.get('@status.all').should('have.length', 0);
    cy.get('[data-cy=send-cancel]').click();
  });

  it('keeps time by the server clock when the browser clock is behind', () => {
    // The server says it is 2 minutes later than this browser thinks: its send time 60 s
    // from the browser's now has passed already.
    cy.intercept('GET', preflight, (req) => {
      req.continue((res) => { res.body.data.now = new Date(Date.now() + 120000).toISOString(); });
    }).as('pfAhead');
    cy.intercept('PUT', statusPath, { statusCode: 200, body: { data: { status: 'scheduled' } } }).as('status');
    cy.then(() => create('skew', { lists: [listX], send_at: new Date(Date.now() + 60000).toISOString() }));
    cy.visit('/admin/campaigns');
    row('skew').find('[data-cy=btn-schedule]').click();
    ready();
    cy.get('[data-cy="send-check-schedule.past"]').should('have.attr', 'data-level', 'warn');
    cy.get('[data-cy=send-schedule-until]').should('not.exist');
    cy.get('[data-cy=send-ok]').should('contain', 'anyway').click();
    // What the window showed goes with the request.
    cy.wait('@status').its('request.body.send_at_passed').should('eq', true);
  });

  it('reads again when the server refuses a passed send time the window did not show', () => {
    // The server's clock reads 2 minutes early here: the window believes there is time left.
    cy.intercept('GET', preflight, (req) => {
      req.continue((res) => { res.body.data.now = new Date(Date.now() - 120000).toISOString(); });
    }).as('pfBehind');
    cy.intercept('PUT', statusPath).as('status');
    cy.then(() => create('late', { lists: [listX], send_at: new Date(Date.now() + 4000).toISOString() }));
    cy.visit('/admin/campaigns');
    row('late').find('[data-cy=btn-schedule]').click();
    ready();
    cy.get('[data-cy=send-schedule-until]').should('be.visible');
    cy.wait(5000);
    cy.get('[data-cy=send-ok]').click();
    cy.wait('@status').its('response.statusCode').should('eq', 412);
    ready();
    // Read again: the server's own check says the time has passed; nothing was sent.
    cy.get('[data-cy="send-check-schedule.past"]').should('have.attr', 'data-level', 'warn');
    cy.then(() => cy.request(`/api/campaigns/${camp.late}`)).its('body.data.status').should('eq', 'draft');
    cy.get('[data-cy=send-ok]').should('contain', 'anyway').click();
    cy.wait('@status').then(({ request, response }) => {
      expect(request.body.send_at_passed).to.equal(true);
      expect(response.statusCode).to.equal(200);
    });
    cy.get(win).should('not.exist');
  });

  it('keeps the window while the status change is on its way, then follows it', () => {
    cy.then(() => create('busy', { lists: [listX], send_at: new Date(Date.now() + 86400000 * 30).toISOString() }));
    cy.then(() => cy.visit(`/admin/campaigns/${camp.busy}`));
    cy.get('[data-cy=btn-schedule]').click();
    ready();
    cy.intercept('PUT', statusPath, (req) => { req.on('response', (res) => { res.setDelay(6000); }); }).as('slowStatus');
    cy.get('[data-cy=send-ok]').click();
    // Esc, the cancel button and a click outside do not close it.
    cy.get('body').type('{esc}');
    cy.get('[data-cy=send-cancel]').should('be.disabled');
    cy.get('.modal.is-active .modal-background').click({ force: true });
    // Still open (the page's loading cover is over it while the request is on its way).
    cy.get(win).should('exist');
    cy.get('[data-cy=send-ok]').should('have.class', 'is-loading');
    cy.wait('@slowStatus').its('response.statusCode').should('eq', 200);
    // The answer arrives: the page goes to the list, as after any start.
    cy.location('pathname').should('eq', '/admin/campaigns');
    cy.then(() => cy.request(`/api/campaigns/${camp.busy}`)).its('body.data.status').should('eq', 'scheduled');
  });

  it('shows the previous list size and the previous actual send count when both change', () => {
    let reads = 0;
    cy.intercept('GET', `/api/campaigns/${camp.rule}/preflight`, (req) => {
      req.continue((res) => {
        const data = res.body.data;
        const count = reads++ === 0 ? 40 : 39;
        data.lists[0].count = count;
        data.recipients = count;
        data.recent.excluded = 12;
        data.will_send = count - 12;
      });
    });
    cy.visit('/admin/campaigns');
    cy.get('input[name=query]').clear().type(`Send rule ${stamp}{enter}`);
    row('rule').find('[data-cy=btn-start]').click();
    ready();
    cy.get('[data-cy=send-title]').should('contain', 'Send to 28 people now');
    cy.get('[data-cy=send-ok]').click();
    cy.get('[data-cy=send-title]').should('have.text', 'The campaign changed in the meantime');
    cy.get('[data-cy=send-list-was]').should('contain', 'before: 40');
    cy.get('[data-cy=send-recipients-was]').should('contain', 'before: 28');
    cy.get('[data-cy=send-ok]').should('contain', 'Send to 27 people');
    cy.get('[data-cy=send-cancel]').click();
  });

  it('shows only the campaign and its recipients when only the count changed', () => {
    let listC;
    cy.request('POST', '/api/lists', {
      name: `Send C ${stamp}`, type: 'private', optin: 'single', no_team: true,
    }).then(({ body }) => { listC = body.data.id; });
    cy.then(() => {
      person('c1', [listC]);
      create('count', { lists: [listC] });
    });
    cy.visit('/admin/campaigns');
    cy.intercept('PUT', statusPath).as('status');
    row('count').find('[data-cy=btn-start]').click();
    ready();
    cy.get('[data-cy=send-title]').should('contain', 'Send to 1 people now');
    // Somebody joins the list and the campaign is saved again as it was.
    cy.then(() => {
      person('c2', [listC]);
      cy.request(`/api/campaigns/${camp.count}`).then(({ body }) => {
        const c = body.data;
        cy.request('PUT', `/api/campaigns/${camp.count}`, {
          name: c.name, subject: c.subject, type: 'regular', messenger: 'email', lists: [listC], content_type: c.content_type, body: c.body,
        });
      });
    });
    cy.get('[data-cy=send-ok]').click();
    // Read again before anything is sent: the change is shown first.
    ready();
    cy.get('[data-cy=send-title]').should('have.text', 'The campaign changed in the meantime');
    cy.get('@status.all').should('have.length', 0);
    cy.get('[data-cy=send-title]').should('have.text', 'The campaign changed in the meantime');
    cy.get('[data-cy=send-campaign]').should('be.visible');
    cy.get('[data-cy=send-list-was]').should('contain', 'before: 1');
    cy.get('[data-cy=send-subject]').should('not.exist');
    cy.get('[data-cy=send-from]').should('not.exist');
    cy.get('[data-cy=send-when]').should('not.exist');
    cy.get('[data-cy=send-ok]').should('contain', 'Send to 2 people');
    cy.get('[data-cy=send-cancel]').click();
  });
});


// LST-123: Cairn tags the campaigns it sends ("발송:cairn") and keeps them paused here. They are not
// started, resumed or scheduled from listmonk, and why is written out on the list, on the campaign
// page and in the window. A save leaves the tags out unless the page changed them.
describe('Campaigns that the Cairn sender sends', () => {
  const T = '발송:cairn';
  let list;
  const mk = (key, tags) => create(key, { lists: [list], tags });
  // Another session saves the campaign (as Cairn or a colleague would): the whole campaign, so the
  // lists stay, with tags when given.
  const saveElsewhere = (key, more = {}) => cy.request(`/api/campaigns/${camp[key]}`).then(({ body }) => {
    const c = body.data;
    return cy.request('PUT', `/api/campaigns/${c.id}`, {
      name: c.name, subject: c.subject, lists: c.lists.map((l) => l.id), type: c.type, content_type: c.content_type,
      body: c.body, messenger: c.messenger, ...more,
    });
  });
  const tagsOf = (key) => cy.request(`/api/campaigns/${camp[key]}`).its('body.data.tags');

  before(() => {
    cy.loginAndVisit('/admin/campaigns');
    cy.request('POST', '/api/lists', {
      name: `Cairn ${stamp}`, type: 'private', optin: 'single', no_team: true,
    }).then(({ body }) => { list = body.data.id; });
    cy.then(() => {
      person('cairn-1', [list]);
      mk('cairn', ['team', T]);
      mk('cairn-paused', [T]);
      mk('cairn-edit', [T]);
      mk('cairn-stale', [T]);
      mk('cairn-late', []);
      mk('cairn-refused', []);
      mk('cairn-plain', ['발송:Cairn']);
      create('cairn-unsched', { lists: [list], tags: ['original'], send_at: new Date(Date.now() + 86400000 * 2).toISOString() })
        .then((c) => cy.request('PUT', `/api/campaigns/${c.id}/status`, { status: 'scheduled' }));
    });
  });

  it('keeps start, resume and schedule off on the list, with the reason written out', () => {
    cy.intercept('PUT', statusPath).as('status');
    // Cairn keeps the campaign it sends paused here: show one so.
    cy.intercept({ method: 'GET', pathname: '/api/campaigns' }, (req) => {
      req.continue((res) => {
        (res.body.data.results || []).forEach((c) => {
          if (c.id === camp['cairn-paused']) Object.assign(c, { status: 'paused', started_at: new Date().toISOString() });
        });
      });
    });
    cy.visit('/admin/campaigns');
    row('cairn').within(() => {
      cy.get('[data-cy=btn-start]').should('not.exist');
      cy.get('[data-cy=btn-start-cairn]').should('exist');
      cy.get('[data-cy=cairn-note]').should('be.visible').and('contain', 'Sent by Cairn');
    });
    row('cairn-paused').within(() => {
      cy.get('[data-cy=btn-resume]').should('not.exist');
      cy.get('[data-cy=btn-cancel]').should('exist');
      cy.get('[data-cy=cairn-note]').should('be.visible');
    });
    // Not the exact tag: as before.
    row('cairn-plain').within(() => {
      cy.get('[data-cy=btn-start]').should('exist');
      cy.get('[data-cy=cairn-note]').should('not.exist');
    });
    // The dimmed rocket takes no click; even a forced one opens nothing.
    row('cairn').find('[data-cy=btn-start-cairn]').should('have.attr', 'aria-disabled', 'true')
      .and('have.css', 'pointer-events', 'none')
      .click({ force: true });
    cy.get(win).should('not.exist');
    cy.get('@status.all').should('have.length', 0);
  });

  it('keeps the start off on the campaign page and says why', () => {
    cy.intercept('PUT', statusPath).as('status');
    cy.visit(`/admin/campaigns/${camp.cairn}`);
    cy.get('[data-cy=btn-start]').should('be.disabled');
    cy.get('[data-cy=cairn-blocked]').should('be.visible').and('contain', 'cannot be started, resumed or scheduled here');
    cy.get('@status.all').should('have.length', 0);
  });

  it('leaves unchanged tags out of a save and shows a tag Cairn put on meanwhile', () => {
    cy.intercept('PUT', `/api/campaigns/${camp['cairn-late']}`).as('save');
    cy.visit(`/admin/campaigns/${camp['cairn-late']}`);
    cy.get('[data-cy=btn-start]').should('not.be.disabled');
    cy.get('[data-cy=cairn-blocked]').should('not.exist');
    // Cairn takes the campaign up after the page read it.
    saveElsewhere('cairn-late', { tags: [T] });
    cy.get('input[name=subject]').clear().type('Cairn late subject');
    cy.get('[data-cy=btn-save]').click();
    cy.wait('@save').then(({ request, response }) => {
      expect(request.body).not.to.have.property('tags');
      expect(response.body.data.tags).to.deep.equal([T]);
    });
    tagsOf('cairn-late').should('deep.equal', [T]);
    // The page shows what the server has now, and the start is off.
    cy.get('.taginput .tag').should('contain', T);
    cy.get('[data-cy=cairn-blocked]').should('be.visible');
    cy.get('[data-cy=btn-start]').should('be.disabled');

    // A tag the page changes is sent, and the Cairn tag goes with it.
    cy.get('input[name=tags]').type('news{enter}');
    cy.get('[data-cy=btn-save]').click();
    cy.wait('@save').then(({ request }) => {
      expect(request.body.tags).to.deep.equal([T, 'news']);
      expect(request.body).not.to.have.property('updated_at');
    });
    tagsOf('cairn-late').should('deep.equal', [T, 'news']);
  });

  it('takes the Cairn tag off only with the save button and the version the page saw', () => {
    cy.intercept('GET', `/api/campaigns/${camp['cairn-edit']}`).as('load');
    cy.intercept('PUT', `/api/campaigns/${camp['cairn-edit']}`).as('save');
    cy.visit(`/admin/campaigns/${camp['cairn-edit']}`);
    cy.wait('@load').its('response.body.data.updated_at').as('version');
    cy.get('.taginput .tag').should('contain', T);
    cy.get('input[name=tags]').type('{backspace}');
    cy.get('.taginput .tag').should('not.exist');
    cy.get('[data-cy=cairn-remove-pending]').should('be.visible').and('contain', 'Save changes');
    // The saved campaign still has it: still no start.
    cy.get('[data-cy=btn-start]').should('be.disabled');
    cy.get('[data-cy=btn-save]').click();
    cy.get('@version').then((version) => {
      cy.wait('@save').then(({ request, response }) => {
        expect(request.body.tags).to.deep.equal([]);
        expect(request.body.updated_at).to.equal(version);
        expect(response.statusCode).to.equal(200);
      });
    });
    tagsOf('cairn-edit').should('be.empty');
    cy.get('[data-cy=cairn-remove-pending]').should('not.exist');
    cy.get('[data-cy=cairn-blocked]').should('not.exist');
    cy.get('[data-cy=btn-start]').should('not.be.disabled');
  });

  it('refuses the removal when the campaign changed since the page read it, and keeps the edit', () => {
    cy.intercept('PUT', `/api/campaigns/${camp['cairn-stale']}`).as('save');
    cy.visit(`/admin/campaigns/${camp['cairn-stale']}`);
    cy.get('.taginput .tag').should('contain', T);
    cy.get('input[name=tags]').type('{backspace}');
    // Another session saves it meanwhile: a newer version.
    saveElsewhere('cairn-stale');
    cy.get('input[name=subject]').clear().type('Stale subject');
    cy.get('[data-cy=btn-save]').click();
    cy.wait('@save').its('response.statusCode').should('eq', 409);
    cy.get('[data-cy=cairn-tag-conflict]').should('be.visible').and('contain', 'Not saved');
    cy.get('input[name=subject]').should('have.value', 'Stale subject');
    cy.request(`/api/campaigns/${camp['cairn-stale']}`).its('body.data').should((c) => {
      expect(c.tags).to.deep.equal([T]);
      expect(c.subject).not.to.equal('Stale subject');
    });
  });

  it('keeps tags edited and not saved yet when the campaign is unscheduled (review)', () => {
    cy.intercept('PUT', statusPath).as('status');
    cy.intercept('PUT', `/api/campaigns/${camp['cairn-unsched']}`).as('save');
    cy.visit(`/admin/campaigns/${camp['cairn-unsched']}`);
    cy.get('[data-cy=btn-unschedule]').should('exist');
    cy.get('input[name=subject]').clear().type('Unscheduled subject');
    cy.get('input[name=tags]').type(`new-tag{enter}${T}{enter}`);
    cy.get('[data-cy=btn-unschedule]').click();
    cy.get('.modal button.is-primary:eq(0)').click();
    cy.wait('@status').its('response.statusCode').should('eq', 200);
    // The edits stay on the page, and so does what the new tag means.
    cy.get('.taginput .tag').should('have.length', 3).and('contain', 'new-tag').and('contain', T);
    cy.get('[data-cy=cairn-blocked]').should('be.visible');
    // It keeps its send time, so the page offers to schedule it: off.
    cy.get('[data-cy=btn-schedule]').should('be.disabled');
    cy.get('input[name=subject]').should('have.value', 'Unscheduled subject');
    cy.get('[data-cy=btn-save]').click();
    cy.wait('@save').its('request.body.tags').should('deep.equal', ['original', 'new-tag', T]);
    cy.request(`/api/campaigns/${camp['cairn-unsched']}`).its('body.data').should((c) => {
      expect(c.status).to.equal('draft');
      expect(c.tags).to.deep.equal(['original', 'new-tag', T]);
      expect(c.subject).to.equal('Unscheduled subject');
    });
  });

  it('says why in the window when the server refuses a start the window could not check', () => {
    cy.intercept({ method: 'GET', url: preflight, times: 1 }, { statusCode: 500, body: { message: 'boom' } }).as('pfDown');
    cy.intercept('PUT', statusPath).as('status');
    cy.visit('/admin/campaigns');
    row('cairn-refused').find('[data-cy=btn-start]').click();
    cy.wait('@pfDown');
    cy.get(`${win}[data-state=error]`).should('exist');
    // Cairn takes it up while the window is open.
    saveElsewhere('cairn-refused', { tags: [T] });
    cy.get('[data-cy=send-ok]').click();
    cy.wait('@status').its('response.statusCode').should('eq', 400);
    cy.get('[data-cy=send-refused]').should('be.visible').and('contain', 'Not sent: Cairn took this campaign up');
    // The checks read again say the same, alone, and nothing can be confirmed.
    ready();
    cy.get('[data-cy=send-title]').should('contain', 'Cairn sends this campaign');
    cy.get('[data-cy="send-check-cairn.sending"]').should('have.attr', 'data-level', 'block');
    cy.get('[data-cy=send-checks] li').should('have.length', 1);
    cy.get('[data-cy=send-zero]').should('not.exist');
    cy.get('[data-cy=send-ok]').should('be.disabled');
    cy.get('[data-cy=send-cancel]').click();
    cy.request(`/api/campaigns/${camp['cairn-refused']}`).its('body.data.status').should('eq', 'draft');
  });
});

// LST-126: the size of the mail with its files. The test image cannot store uploads (POST /api/media
// answers 500 there), so a mail over the limit is the server's answer changed to one; the Go tests
// check the sizes and the refusals themselves.
describe('The size of the mail with its files', () => {
  const sizeText = 'The estimated mail size with attachments is 40.2MB, over the limit of 38.0MB. Use fewer or smaller attachments.';
  const over = {
    applies: true, estimated_bytes: 40231596, limit_bytes: 38000000, exceeded: true, message: sizeText,
  };
  let sizeCamp;

  before(() => {
    cy.loginAndVisit('/admin/campaigns');
    cy.request('POST', '/api/lists', {
      name: `Size ${stamp}`, type: 'private', optin: 'single', no_team: true,
    }).then(({ body }) => {
      cy.request('POST', '/api/subscribers', {
        email: `size-${stamp}@example.invalid.example.net`, name: 'Size', status: 'enabled', lists: [body.data.id], preconfirm_subscriptions: true,
      });
      cy.request('POST', '/api/campaigns', {
        name: `Size check ${stamp}`, subject: 'Size', type: 'regular', messenger: 'email', content_type: 'richtext',
        lists: [body.data.id], body: '<p>Hi <a href="{{ UnsubscribeURL }}">leave</a></p>',
      }).then(({ body: c }) => { sizeCamp = c.data.id; });
    });
  });

  it('checks the page as it is and says nothing while the mail is within the limit', () => {
    cy.intercept('POST', '/api/campaigns/*/message-size').as('size');
    cy.visit(`/admin/campaigns/${sizeCamp}`);
    cy.wait('@size').then(({ request, response }) => {
      // The page's files go with the check; the sizes are the server's.
      expect(request.body.media).to.deep.equal([]);
      expect(response.statusCode).to.equal(200);
      expect(response.body.data).to.include({ applies: true, exceeded: false, limit_bytes: 38000000 });
    });
    cy.get('[data-cy=size-notice][data-state=ok]').should('exist');
    cy.get('[data-cy=size-exceeded]').should('not.exist');
    cy.get('[data-cy=size-last-block]').should('not.exist');
    // No files: nothing to say.
    cy.get('[data-cy=size-ok]').should('not.exist');
  });

  it('says under the title and beside the files when the mail is too large, and the window refuses it', () => {
    cy.intercept('POST', '/api/campaigns/*/message-size', { body: { data: over } }).as('size');
    cy.intercept('GET', preflight, (req) => {
      req.continue((res) => {
        const d = res.body.data;
        d.checks.push({ key: 'size.exceeded', level: 'block', params: { size: '40.2MB', limit: '38.0MB', size_bytes: 40231596, limit_bytes: 38000000 } });
        d.current_size = over;
      });
    }).as('pf');
    cy.visit(`/admin/campaigns/${sizeCamp}`);
    cy.wait('@size');
    cy.get('[data-cy=size-notice][data-state=exceeded]').within(() => {
      cy.get('[data-cy=size-value]').should('have.text', '40.2MB / limit 38.0MB')
        .and('have.attr', 'title', '40,231,596 / 38,000,000 bytes');
      cy.get('[data-cy=size-message]').should('have.text', sizeText);
    });
    cy.get('[data-cy=size-attach-note]').should('contain.text', sizeText);

    cy.intercept('PUT', statusPath).as('status');
    cy.get('[data-cy=btn-start]').click();
    cy.wait('@pf');
    ready();
    cy.get('[data-cy=send-title]').should('contain', 'The mail is too large to send');
    cy.get('[data-cy=send-check-size\\.exceeded]').should('have.attr', 'data-level', 'block').and('contain', sizeText);
    cy.get('[data-cy=send-ok]').should('be.disabled');
    cy.get('[data-cy=send-cancel]').click();
    cy.get('@status.all').should('have.length', 0);
    cy.request(`/api/campaigns/${sizeCamp}`).its('body.data.status').should('eq', 'draft');
  });

  it('sends the tags as a save does: unchanged ones left out, the last one taken off as none (review)', () => {
    cy.request('GET', `/api/campaigns/${sizeCamp}`).then(({ body }) => {
      cy.request('POST', '/api/campaigns', {
        name: `Size tags ${stamp}`, subject: 'Size', type: 'regular', messenger: 'email', content_type: 'richtext',
        lists: body.data.lists.map((l) => l.id), tags: ['large'], body: '<p>Hi <a href="{{ UnsubscribeURL }}">leave</a></p>',
      }).then(({ body: c }) => {
        cy.intercept('POST', '/api/campaigns/*/message-size').as('size');
        cy.visit(`/admin/campaigns/${c.data.id}`);
        cy.wait('@size').its('request.body').should('not.have.property', 'tags');
        cy.get('input[name=tags]').type('{backspace}');
        cy.wait('@size').its('request.body.tags').should('deep.equal', []);
      });
    });
  });

  it('does not show a failed check as passed, and checks again on request', () => {
    cy.intercept('POST', '/api/campaigns/*/message-size', { statusCode: 400, body: { message: 'Could not check the mail size: no file' } }).as('size');
    cy.visit(`/admin/campaigns/${sizeCamp}`);
    cy.wait('@size');
    cy.get('[data-cy=size-notice][data-state=failed] [data-cy=size-error]').should('contain', 'no file');
    cy.intercept('POST', '/api/campaigns/*/message-size', { body: { data: over } }).as('again');
    cy.get('[data-cy=size-retry]').click();
    cy.wait('@again');
    cy.get('[data-cy=size-notice][data-state=exceeded]').should('exist');
  });

  it('shows the last size block apart from the size now, on the page and in the resume window of the list', () => {
    const last = {
      blocked_at: '2026-12-16T01:02:00Z', phase: 'after_personalization', estimated_bytes: 40231596, limit_bytes: 38000000, message: sizeText,
    };
    const now = {
      applies: true, estimated_bytes: 33526330, limit_bytes: 38000000, exceeded: false,
    };
    cy.intercept('GET', `/api/campaigns/${sizeCamp}`, (req) => {
      req.continue((res) => { res.body.data.last_size_block = last; });
    });
    cy.visit(`/admin/campaigns/${sizeCamp}`);
    cy.get('[data-cy=size-last-block]').within(() => {
      cy.get('[data-cy=size-last-block-message]').should('have.text', sizeText);
      cy.get('[data-cy=size-last-block-when]').should('contain', 'stopped during the send');
    });
    cy.get('[data-cy=size-notice][data-state=ok] [data-cy=size-ok]').should('exist');
    cy.get('[data-cy=size-exceeded]').should('not.exist');

    cy.intercept('GET', preflight, (req) => {
      req.continue((res) => {
        Object.assign(res.body.data, {
          mode: 'resume', status: 'paused', remaining: 1, sent: 0, to_send: 1, last_size_block: last, current_size: now,
        });
      });
    }).as('pf');
    cy.visit('/admin/campaigns');
    cy.contains('tbody tr', `Size check ${stamp}`).find('[data-cy=btn-start]').click();
    cy.wait('@pf');
    ready();
    cy.get('[data-cy=send-size][data-now=ok]').within(() => {
      cy.get('[data-cy=send-size-last-message]').should('have.text', sizeText);
      cy.get('[data-cy=send-size-value]').should('have.text', '33.5MB / limit 38.0MB');
    });
    // The past does not block: the checks of now decide.
    cy.get('[data-cy=send-check-size\\.exceeded]').should('not.exist');
    cy.get('[data-cy=send-ok]').should('not.be.disabled');
    cy.get('[data-cy=send-cancel]').click();
  });
});

// LST-127: the attributes the mail reads, a mail that cannot be made, the quota line, and the
// people the send skipped, on the campaign page after a real send.
describe('Pre-send checks of attributes, skipped people and the quota', () => {
  const s127 = Date.now();
  let attrList;
  let attrCamp;
  const attrPerson = (n, attribs) => cy.request('POST', '/api/subscribers', {
    email: `attr-${n}-${s127}@example.invalid.example.net`, name: `Attr ${n}`, status: 'enabled', lists: [attrList], attribs, preconfirm_subscriptions: true,
  });

  before(() => {
    cy.loginAndVisit('/admin/campaigns');
    cy.request('POST', '/api/lists', {
      name: `Attr ${s127}`, type: 'private', optin: 'single', no_team: true,
    }).then(({ body }) => { attrList = body.data.id; });
    cy.then(() => {
      // One with both, one with neither, one with an empty company.
      attrPerson('a', { company: 'Acme', follower: 1500 });
      attrPerson('b', {});
      attrPerson('c', { company: '', follower: 20 });
      cy.request('POST', '/api/campaigns', {
        name: `Attr ${s127}`,
        subject: '{{ .Subscriber.Attribs.company }} news',
        type: 'regular',
        messenger: 'email',
        content_type: 'html',
        lists: [attrList],
        body: '<p>{{ if gt .Subscriber.Attribs.follower 1000.0 }}VIP{{ end }} <a href="{{ UnsubscribeURL }}">leave</a></p>',
      }).then(({ body }) => { attrCamp = body.data.id; });
      cy.request('POST', '/api/campaigns', {
        name: `Attr plain ${s127}`, subject: 'Plain', type: 'regular', messenger: 'email', content_type: 'html',
        lists: [attrList], body: '<p>Hi <a href="{{ UnsubscribeURL }}">leave</a></p>',
      });
    });
  });

  it('warns about empty attributes, <no value> and a mail that cannot be made, without blocking', () => {
    cy.visit(`/admin/campaigns/${attrCamp}`);
    cy.get('[data-cy=btn-start]').click();
    ready();
    cy.get('[data-cy=send-check-attribs\\.missing]').should('have.attr', 'data-level', 'warn')
      .and('contain', 'Recipients with nothing in attributes the campaign reads: 2.')
      .and('contain', 'company(Company) 2')
      .and('contain', 'follower(Followers) 1');
    cy.get('[data-cy=send-check-subject\\.novalue]').should('have.attr', 'data-level', 'warn')
      .and('contain', '<no value> news');
    cy.get('[data-cy=send-check-render\\.skip]').should('have.attr', 'data-level', 'warn')
      .and('contain', 'the body, line 1')
      .and('contain', 'follower');
    // No quota is set in the test app: the usage only, as information.
    cy.get('[data-cy=send-check-quota\\.unknown]').should('have.attr', 'data-level', 'info')
      .and('contain', 'No sending quota is set');
    cy.get('[data-cy=send-ok]').should('not.be.disabled');

    // It goes out: the person whose mail cannot be made is skipped, and the page says so.
    cy.get('[data-cy=send-ok]').click();
    cy.location('pathname').should('match', /\/admin\/campaigns$/);
    const finished = (tries = 30) => cy.request(`/api/campaigns/${attrCamp}`).then(({ body }) => {
      if ((body.data.status !== 'finished' || !body.data.send_skips) && tries > 0) {
        cy.wait(1000);
        return finished(tries - 1);
      }
      return body.data;
    });
    finished().then((c) => {
      expect(c.status).to.equal('finished');
      expect(c.sent).to.equal(2);
      expect(c.send_skips.render).to.equal(1);
      expect(c.send_skips.total).to.equal(1);
      expect(c.send_skips.minimum).to.equal(false);
      expect(JSON.stringify(c.send_skips)).not.to.contain('attr-b');
    });
    cy.visit(`/admin/campaigns/${attrCamp}`);
    cy.get('[data-cy=send-skips]').within(() => {
      cy.get('[data-cy=send-skips-title]').should('have.text', 'Skipped while sending: 1');
      cy.get('[data-cy=send-skips-row]').should('have.length', 1).first()
        .should('contain', 'Mail not made: 1').and('contain', 'gt').and('contain', 'the body, line 1');
    });
  });

  it('shows a running count on the page of a paused campaign, and the skipped line in the window', () => {
    const skips = {
      render: 0, send: 212, total: 212, minimum: true, last_at: '2026-12-18T04:20:00Z',
      reasons: [{ kind: 'send', code: 454, text: 'Daily message quota exceeded', n: 212 }],
    };
    cy.intercept('GET', `/api/campaigns/${attrCamp}`, (req) => {
      req.continue((res) => { res.body.data.status = 'paused'; res.body.data.send_skips = skips; });
    });
    cy.visit(`/admin/campaigns/${attrCamp}`);
    cy.get('[data-cy=send-skips]').should('contain', 'Skipped while sending: at least 212')
      .and('contain', 'confirmed so far')
      .and('contain', 'Refused by the mail server: 212')
      .and('contain', '454 Daily message quota exceeded')
      .and('contain', 'A run left no record');

    // The resume window's line, as the server gives it for a paused campaign.
    cy.intercept('GET', preflight, (req) => {
      req.continue((res) => {
        res.body.data.checks.push({
          key: 'skips.recorded', level: 'info', params: { n: 1212, render: 1000, send: 212, minimum: false },
        });
      });
    }).as('pf');
    cy.visit('/admin/campaigns');
    cy.contains('tbody tr', `Attr plain ${s127}`).find('[data-cy=btn-start]').click();
    cy.wait('@pf');
    ready();
    cy.get('[data-cy=send-check-skips\\.recorded]').should('have.attr', 'data-level', 'info')
      .and('contain', 'So far this campaign skipped 1,212 recipients')
      .and('contain', 'Mail not made: 1,000, Refused by the mail server: 212');
    cy.get('[data-cy=send-cancel]').click();
  });
});
