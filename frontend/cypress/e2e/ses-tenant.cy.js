// The SES tenant of a team's campaign mail (LST-108): the team's tenant name, the switch and the
// default on their own form, the tenant row of the pre-send window, and the header on the mail
// that arrives in the test inbox. Synthetic data only.
const stamp = Date.now();
const teamA = `테넌트A${stamp}`;
const teamB = `테넌트B${stamp}`;
const tenantA = `tenant-a-${stamp}`;
const tenantB = `tenant-b-${stamp}`;
const dflt = `default-${stamp}`;
const pass = 'member-pass-1234';
const win = '[data-cy=send-confirm]';
const inbox = Cypress.expose('mailpitUrl');

let roleId;
let teamAId;
let teamBId;
let listS1;
let listS2;
const users = {};
const camp = {};

const loginAs = (user, next) => {
  cy.visit(`/admin/login?next=${next}`);
  cy.get('input[name=username]').invoke('val', user);
  cy.get('input[name=password]').invoke('val', pass);
  cy.get('button[type=submit]').click();
  cy.location('pathname').should('eq', next);
  cy.request('/api/profile').its('body.data.username').should('eq', user);
};

const create = (key, data = {}) => cy.request('POST', '/api/campaigns', {
  name: `Tenant ${key} ${stamp}`,
  subject: `Tenant ${key} subject ${stamp}`,
  type: 'regular',
  messenger: 'email',
  from_email: 'Team <team@crevasse.ai>',
  content_type: 'richtext',
  body: '<p>Hello <a href="{{ UnsubscribeURL }}">leave</a></p>',
  lists: [listS1, listS2],
  ...data,
}).then(({ body }) => { camp[key] = body.data.id; });

// The headers of the mail with this subject in the test inbox, by lower-case name.
const mailHeaders = (subject, tries = 40) => cy.request(
  `${inbox}/api/v1/search?query=${encodeURIComponent(`subject:"${subject}"`)}&limit=5`,
).then(({ body }) => {
  if (!body.messages.length) {
    expect(tries, 'the mail arrived').to.be.greaterThan(0);
    cy.wait(1000);
    return mailHeaders(subject, tries - 1);
  }
  return cy.request(`${inbox}/api/v1/message/${body.messages[0].ID}/headers`).then(({ body: h }) => {
    const out = {};
    Object.keys(h).forEach((k) => { out[k.toLowerCase()] = h[k]; });
    return out;
  });
});

const finished = (id, tries = 40) => cy.request(`/api/campaigns/${id}`).then(({ body }) => {
  if (body.data.status !== 'finished' && tries > 0) {
    cy.wait(1000);
    return finished(id, tries - 1);
  }
  return body.data;
});

const startFromList = (key) => {
  cy.visit('/admin/campaigns');
  cy.contains('tbody tr', `Tenant ${key} ${stamp}`).find('[data-cy=btn-start]').click();
  cy.get(`${win}[data-state=ready]`);
};

const tenantSettings = (body, failOnStatusCode = true) => cy.request({
  method: 'PUT', url: '/api/settings-ses-tenant', body, failOnStatusCode,
});

describe('SES tenant of a team', () => {
  before(() => {
    cy.loginAndVisit('/admin/users/teams');
    cy.request('POST', '/api/roles/users', {
      name: `테넌트 팀원 ${stamp}`,
      permissions: ['subscribers:get', 'campaigns:get', 'campaigns:manage', 'campaigns:send'],
    }).then(({ body }) => { roleId = body.data.id; });
  });

  beforeEach(() => {
    cy.viewport(1440, 1000);
  });

  after(() => {
    cy.loginAndVisit('/admin/lists');
    // The switch goes back off for the other specs.
    cy.request('/api/settings-ses-tenant').then(({ body }) => {
      cy.request('PUT', '/api/settings-ses-tenant', { enabled: false, default: '', revision: body.data.revision });
    });
    [teamAId, teamBId].forEach((id) => cy.request('PUT', `/api/teams/${id}/members`, { user_ids: [] }));
    Object.values(users).forEach((id) => cy.request('DELETE', `/api/users/${id}`));
    Object.values(camp).forEach((id) => cy.request({ method: 'DELETE', url: `/api/campaigns/${id}`, failOnStatusCode: false }));
    [listS1, listS2].forEach((id) => cy.request('DELETE', `/api/lists/${id}`));
    [teamAId, teamBId].forEach((id) => cy.request('DELETE', `/api/teams/${id}`));
    cy.request('DELETE', `/api/roles/${roleId}`);
  });

  it('keeps the tenant name on the team form and shows it in the table', () => {
    cy.loginAndVisit('/admin/users/teams');
    cy.get('[data-cy=btn-new]').click();
    cy.get('[data-cy=team-name-input]').type(teamA);
    cy.get('[data-cy=team-user-role]').select(`테넌트 팀원 ${stamp}`);
    // A name that cannot be an SES tenant is refused on the form.
    cy.get('[data-cy=team-ses-tenant]').type('not a tenant');
    cy.get('[data-cy=team-form] [data-cy=btn-save]').click();
    cy.get('[data-cy=team-form] .help.is-danger').should('contain', 'SES tenant name');
    cy.get('[data-cy=team-ses-tenant]').clear().type(tenantA);
    cy.get('[data-cy=team-form] [data-cy=btn-save]').click();
    cy.contains('tr', teamA).find('[data-cy=team-ses-tenant-cell]').should('contain', tenantA);

    cy.request('POST', '/api/teams', { name: teamB, user_role_id: roleId, ses_tenant: tenantB })
      .then(({ body }) => { teamBId = body.data.id; });
    cy.request('/api/teams').then(({ body }) => {
      const a = body.data.find((t) => t.name === teamA);
      teamAId = a.id;
      expect(a.ses_tenant).to.equal(tenantA);
    });
    // A rename or a save without the field keeps it; an over-long name is refused by the server.
    cy.then(() => cy.request('PUT', `/api/teams/${teamAId}`, { name: teamA, user_role_id: roleId }))
      .its('body.data.ses_tenant').should('eq', tenantA);
    cy.then(() => cy.request({
      method: 'PUT', url: `/api/teams/${teamAId}`, body: { name: teamA, user_role_id: roleId, ses_tenant: 'x'.repeat(65) }, failOnStatusCode: false,
    })).its('status').should('eq', 400);
  });

  it('saves the switch and the default tenant on their own block, outside the settings form', () => {
    cy.loginAndVisit('/admin/settings');
    cy.get('.b-tabs nav a').eq(5).click();
    cy.get('[data-cy=ses-tenant-settings]').should('be.visible');
    cy.get('[data-cy=ses-tenant-save]').should('be.disabled');
    cy.get('[data-cy=ses-tenant-enabled]').click({ force: true });
    cy.get('[data-cy=ses-tenant-default]').type(dflt);
    cy.get('[data-cy=ses-tenant-save]').click();
    cy.get('[data-cy=ses-tenant-off]').should('be.visible');
    cy.request('/api/settings-ses-tenant').its('body.data').should((d) => {
      expect(d.enabled).to.equal(true);
      expect(d.default).to.equal(dflt);
    });
    // The general settings do not carry them, and cannot write them.
    cy.request('/api/settings').its('body.data').should((d) => {
      expect(d).to.not.have.property('axm.ses_tenant_enabled');
    });
    cy.request({ method: 'PUT', url: '/api/settings/axm.ses_tenant_enabled', body: false, failOnStatusCode: false })
      .its('status').should('eq', 400);
    // An old revision cannot turn it on or change the default, and the off needs none.
    tenantSettings({ enabled: true, default: 'other', revision: '2000-01-01T00:00:00.000000Z' }, false).its('status').should('eq', 409);
    // A server header cannot set the tenant.
    cy.request('/api/settings').then(({ body }) => {
      const set = body.data;
      set.smtp[0].email_headers = [{ 'X-SES-TENANT': 'x' }];
      cy.request({ method: 'PUT', url: '/api/settings', body: set, failOnStatusCode: false }).its('status').should('eq', 400);
    });
  });

  it('refuses a campaign header that sets the tenant', () => {
    cy.loginAndVisit('/admin/campaigns');
    cy.request('POST', '/api/lists', {
      name: `Tenant S1 ${stamp}`, type: 'private', optin: 'single', tags: [`팀:${teamA}`, `팀:${teamB}`],
    }).then(({ body }) => { listS1 = body.data.id; });
    cy.request('POST', '/api/lists', {
      name: `Tenant S2 ${stamp}`, type: 'private', optin: 'single', tags: [`팀:${teamA}`, `팀:${teamB}`],
    }).then(({ body }) => { listS2 = body.data.id; });
    cy.then(() => {
      cy.request('POST', '/api/subscribers', {
        email: `tenant-${stamp}@example.invalid.example.net`, name: 'Tenant', status: 'enabled', lists: [listS1], preconfirm_subscriptions: true,
      });
      ['b', 'a', 'stale', 'off', 'header'].forEach((k) => create(k));
    });
    cy.then(() => {
      [{ 'X-SES-TENANT': 'tenant-x' }, { 'x-ses-configuration-set': 'evil' }, { 'X-SES-TENANT ': 'x' }].forEach((h) => {
        cy.request({ method: 'PUT', url: `/api/campaigns/${camp.header}`, body: {
          name: `Tenant header ${stamp}`, subject: 's', lists: [listS1], type: 'regular', content_type: 'richtext', messenger: 'email',
          from_email: 'Team <team@crevasse.ai>', body: '<p>x <a href="{{ UnsubscribeURL }}">u</a></p>', headers: [h],
        }, failOnStatusCode: false }).its('status').should('eq', 400);
      });
    });
  });

  it('sends a campaign of two shared lists with the tenant of whoever starts it', () => {
    const makeUser = (key, teamId) => cy.request('POST', '/api/users', {
      username: `${key}${stamp}`, email: `${key}${stamp}@example.invalid.example.net`, name: `팀원 ${key}`, type: 'user', status: 'enabled',
      password_login: true, password: pass, password2: pass, user_role_id: roleId,
    }).then(({ body }) => {
      users[key] = body.data.id;
      return cy.request('PUT', `/api/teams/${teamId}/members`, { user_ids: [body.data.id] });
    });
    cy.loginAndVisit('/admin/users/teams');
    makeUser('ua', teamAId);
    makeUser('ub', teamBId);

    // Team 나's member starts the first one: the window and the mail say tenant B.
    cy.then(() => loginAs(`ub${stamp}`, '/admin/campaigns'));
    startFromList('b');
    cy.get('[data-cy=send-tenant]').should('contain', tenantB).and('have.attr', 'data-source', 'team');
    cy.get('[data-cy=send-tenant-why]').should('contain', teamB);
    cy.intercept('PUT', '/api/campaigns/*/status').as('status');
    cy.get('[data-cy=send-ok]').click();
    cy.wait('@status').its('request.body.ses_tenant').should('eq', tenantB);
    cy.then(() => finished(camp.b));
    cy.then(() => mailHeaders(`Tenant b subject ${stamp}`)).then((h) => {
      expect(h['x-ses-tenant']).to.deep.equal([tenantB]);
    });

    // Team 가's member starts the second one on the same two lists: tenant A.
    cy.then(() => loginAs(`ua${stamp}`, '/admin/campaigns'));
    startFromList('a');
    cy.get('[data-cy=send-tenant]').should('contain', tenantA);
    cy.get('[data-cy=send-ok]').click();
    cy.then(() => finished(camp.a));
    cy.then(() => mailHeaders(`Tenant a subject ${stamp}`)).then((h) => {
      expect(h['x-ses-tenant']).to.deep.equal([tenantA]);
    });
  });

  it('shows what changed when the default tenant changes under the open window', () => {
    // The admin is in no team: the default tenant.
    cy.loginAndVisit('/admin/campaigns');
    startFromList('stale');
    cy.get('[data-cy=send-tenant]').should('contain', dflt).and('have.attr', 'data-source', 'default_no_team');
    cy.request('/api/settings-ses-tenant').then(({ body }) => tenantSettings({
      enabled: true, default: `${dflt}-2`, revision: body.data.revision,
    }));
    cy.get('[data-cy=send-ok]').click();
    // Not started: the window reads again and shows the new tenant.
    cy.get('[data-cy=send-tenant]').should('contain', `${dflt}-2`);
    cy.request(`/api/campaigns/${camp.stale}`).its('body.data.status').should('eq', 'draft');
    cy.get('[data-cy=send-cancel]').click();
  });

  it('sends without a tenant when the switch is off', () => {
    cy.loginAndVisit('/admin/campaigns');
    cy.request('/api/settings-ses-tenant').then(({ body }) => tenantSettings({ enabled: false, revision: body.data.revision }));
    startFromList('off');
    cy.get('[data-cy=send-tenant]').should('not.exist');
    cy.get('[data-cy=send-ok]').click();
    cy.then(() => finished(camp.off));
    cy.then(() => mailHeaders(`Tenant off subject ${stamp}`)).then((h) => {
      expect(h).to.not.have.property('x-ses-tenant');
    });
  });
});
