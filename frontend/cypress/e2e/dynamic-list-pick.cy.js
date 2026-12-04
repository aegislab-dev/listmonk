// A dynamic list with a people limit (LST-101): the pick is frozen when the list is saved, the
// save needs the check of who is picked, and a later save of the name keeps the people.
// Disposable synthetic data; no campaigns are sent.
const submit = () => cy.get('[data-cy=btn-save]');
let baseId;
let baseName;
let listName;
let listId;
let pickAt;
let otherId;

const people = (id) => cy.request({ url: '/api/subscribers', qs: { list_id: id, per_page: 'all' } })
  .then(({ body }) => body.data.results.map((s) => s.id).sort((a, b) => a - b));
const listRow = () => cy.request({ url: '/api/lists', qs: { query: listName } })
  .then(({ body }) => body.data.results.find((item) => item.name === listName));
// A list can sit below the fold of the form's scrolling window, where it counts as not visible.
const see = (sel) => cy.get(sel).scrollIntoView().should('be.visible');
const openList = (name) => {
  cy.visit('/admin/lists');
  cy.get('[data-cy=query]').clear().type(name);
  cy.get('[data-cy=btn-query]').click();
  cy.contains('a', name).click();
};

describe('dynamic list people limit', () => {
  before(() => {
    cy.loginAndVisit('/admin/lists');
    baseName = `Pick source ${Date.now()}`;
    cy.request('POST', '/api/lists', { name: baseName, type: 'private', optin: 'single', tags: [] }).then(({ body }) => {
      baseId = body.data.id;
      const adds = [];
      for (let i = 0; i < 8; i += 1) {
        adds.push(cy.request('POST', '/api/subscribers', {
          email: `pick-${baseId}-${i}@example.invalid.example.net`, name: `가상 뽑기 ${i}`, status: 'enabled',
          attribs: { plan: 'pro' }, lists: [baseId],
        }));
      }
      return Promise.all(adds);
    });
  });

  // The lists page shows 20 lists in id order: leave nothing behind that could push the lists of
  // the specs that follow off its first page.
  after(() => {
    [listId, otherId, baseId].filter(Boolean).forEach((id) => cy.request({ method: 'DELETE', url: `/api/lists/${id}`, failOnStatusCode: false }));
  });

  beforeEach(() => {
    cy.viewport(1440, 1000);
    cy.intercept('POST', '/api/lists').as('create');
    cy.intercept('PUT', '/api/lists/*').as('update');
    cy.loginAndVisit('/admin/lists');
    cy.location('pathname').should('eq', '/admin/lists');
  });

  it('needs the check before the first save, then freezes the picked people', () => {
    listName = `Pick list ${Date.now()}`;
    cy.get('[data-cy=btn-new]').click();
    cy.get('[data-cy=list-composition]').select('dynamic');
    cy.get('input[name=name]').type(listName);
    cy.get('[data-cy=dynamic-base]').select('lists');
    cy.get('[data-cy=dynamic-base-lists] input').type(baseName);
    cy.contains('[data-cy=dynamic-base-lists] .autocomplete a', baseName).click();
    cy.get('[data-cy=dynamic-key-0]').type('plan');
    cy.get('[data-cy=dynamic-op-0]').select('eq');
    cy.get('[data-cy=dynamic-value-0]').type('pro');

    // Off by default: nothing about a limit is needed to save, and the number is disabled.
    see('[data-cy=pick-box]');
    cy.get('[data-cy=pick-off]').should('be.checked');
    cy.get('[data-cy=pick-n]').should('be.disabled');
    cy.get('[data-cy=pick-keep]').should('not.exist');

    cy.get('[data-cy=pick-on]').check();
    see('[data-cy=pick-keep]');
    cy.get('[data-cy=pick-n]').should('not.be.disabled').clear().type('3');
    see('[data-cy=pick-need]');
    // Until the check is made the save button is off, and the usual help is replaced by the need.
    submit().should('be.disabled');
    cy.get('[data-cy=dynamic-count]').should('not.exist');
    cy.request({ url: '/api/lists', qs: { query: listName } }).its('body.data.results').should('have.length', 0);

    // A wrong number is refused by the check, and the button stays off.
    cy.get('[data-cy=pick-n]').clear().type('0');
    cy.get('[data-cy=dynamic-preview]').click();
    cy.get('[data-cy=dynamic-count]').should('not.exist');
    submit().should('be.disabled');
    cy.get('[data-cy=pick-n]').clear().type('3');

    cy.get('[data-cy=dynamic-preview]').click();
    cy.get('[data-cy=dynamic-count]').should('contain', '3').and('contain', '8');
    see('[data-cy=pick-redraw]');
    cy.get('[data-cy=dynamic-sample] tbody tr').should('have.length', 3);
    submit().should('not.be.disabled').click();
    cy.wait('@create').its('response.statusCode').should('eq', 200);

    listRow().then((list) => {
      listId = list.id;
      expect(list.axm_filter.pick).to.include({ n: 3, matched: 8, picked: 3 });
      expect(list.axm_filter.pick.seed).to.be.greaterThan(0);
      pickAt = list.axm_filter.pick.at;
      expect(list.subscriber_count).to.eq(3);
      // The rule holds numbers and a time, never who was picked.
      expect(JSON.stringify(list.axm_filter)).not.to.match(/"ids"|"subscribers"|@/);
    });
    cy.get('[data-cy=query]').type(listName);
    cy.get('[data-cy=btn-query]').click();
    cy.contains('tr', listName).should('contain', '3');
  });

  it('keeps the picked people when others start to match, and only takes people out', () => {
    // A new person who matches does not enter.
    cy.request('POST', '/api/subscribers', {
      email: `pick-${baseId}-late@example.invalid.example.net`, name: '가상 늦게 합류', status: 'enabled', attribs: { plan: 'pro' }, lists: [baseId],
    });
    people(listId).should('have.length', 3).then((ids) => {
      // A picked person who is blocklisted leaves, and nobody takes the place.
      cy.request('PUT', `/api/subscribers/${ids[0]}/blocklist`);
      people(listId).should('have.length', 2).and('not.include', ids[0]);
    });
    openList(listName);
    see('[data-cy=pick-box]');
    cy.get('[data-cy=pick-on]').should('be.checked');
    cy.get('[data-cy=pick-n]').should('have.value', '3');
    see('[data-cy=pick-state]');
    cy.get('[data-cy=pick-state-current]').should('have.text', '2');
    cy.get('[data-cy=dynamic-count]').should('contain', '2');
    cy.get('[data-cy=dynamic-excluded]').should('contain', '1');
  });

  it('keeps the people when only the name changes', () => {
    openList(listName);
    cy.get('input[name=name]').clear().type(`${listName} renamed`);
    // No check is needed: the rule and the number are those of the saved pick.
    submit().click();
    cy.wait('@update').its('response.statusCode').should('eq', 200);
    listName = `${listName} renamed`;
    listRow().then((list) => {
      expect(list.axm_filter.pick.at).to.eq(pickAt);
      expect(list.name).to.eq(listName);
    });
    people(listId).should('have.length', 2);
  });

  it('warns and needs a new check when the conditions change, then draws again', () => {
    openList(listName);
    cy.get('[data-cy=pick-redraw-warn]').should('not.exist');
    cy.get('[data-cy=dynamic-add]').click();
    cy.get('[data-cy=dynamic-key-1]').type('plan');
    cy.get('[data-cy=dynamic-op-1]').select('eq');
    cy.get('[data-cy=dynamic-value-1]').type('pro');
    see('[data-cy=pick-redraw-warn]');
    cy.get('[data-cy=pick-state]').should('not.exist');
    submit().should('be.disabled');
    cy.get('[data-cy=dynamic-preview]').click();
    // 8 people in the source + the late one, minus the blocklisted one: 8 of them match now.
    cy.get('[data-cy=dynamic-count]').should('contain', '3');
    submit().should('not.be.disabled').click();
    cy.wait('@update').its('response.statusCode').should('eq', 200);
    listRow().then((list) => {
      expect(list.axm_filter.pick.at).not.to.eq(pickAt);
      expect(list.axm_filter.pick).to.include({ n: 3, picked: 3 });
      expect(list.subscriber_count).to.eq(3);
      pickAt = list.axm_filter.pick.at;
    });
  });

  it('draws again on request, and no limit puts everyone back', () => {
    openList(listName);
    see('[data-cy=pick-state]');
    // While the new draw is on its way the save is off, so the earlier check cannot be saved.
    cy.intercept('POST', '/api/lists/dynamic/preview', (req) => { req.on('response', (res) => res.setDelay(1500)); }).as('slowDraw');
    cy.get('[data-cy=pick-redraw-state]').click();
    submit().should('be.disabled');
    cy.wait('@slowDraw');
    cy.get('[data-cy=dynamic-count]').should('contain', '3');
    see('[data-cy=pick-redraw-warn]');
    submit().should('not.be.disabled').click();
    cy.wait('@update').its('response.statusCode').should('eq', 200);
    listRow().then((list) => {
      expect(list.axm_filter.pick.at).not.to.eq(pickAt);
    });

    openList(listName);
    cy.get('[data-cy=pick-off]').check();
    see('[data-cy=pick-off-warn]');
    cy.get('[data-cy=pick-need]').should('not.exist');
    submit().click();
    cy.wait('@update').its('response.statusCode').should('eq', 200);
    listRow().then((list) => {
      expect(list.axm_filter.pick).to.be.undefined;
      // 8 matching people minus the blocklisted one, plus the one who joined later.
      expect(list.subscriber_count).to.eq(8);
    });
  });

  it('refuses a save when the matching people changed after the check, and checks again at once', () => {
    cy.get('[data-cy=btn-new]').click();
    cy.get('[data-cy=list-composition]').select('dynamic');
    cy.get('input[name=name]').type(`Pick refused ${Date.now()}`);
    cy.get('[data-cy=dynamic-base]').select('lists');
    cy.get('[data-cy=dynamic-base-lists] input').type(baseName);
    cy.contains('[data-cy=dynamic-base-lists] .autocomplete a', baseName).click();
    cy.get('[data-cy=dynamic-key-0]').type('plan');
    cy.get('[data-cy=dynamic-op-0]').select('eq');
    cy.get('[data-cy=dynamic-value-0]').type('pro');
    cy.get('[data-cy=pick-on]').check();
    cy.get('[data-cy=pick-n]').clear().type('2');
    cy.get('[data-cy=dynamic-preview]').click();
    cy.get('[data-cy=dynamic-count]').invoke('text').then((before) => {
      // Someone who matches joins after the check.
      cy.request('POST', '/api/subscribers', {
        email: `pick-${baseId}-refused@example.invalid.example.net`, name: '가상 확인 뒤 합류', status: 'enabled', attribs: { plan: 'pro' }, lists: [baseId],
      });
      submit().should('not.be.disabled').click();
      cy.wait('@create').its('response.statusCode').should('eq', 409);
      see('[data-cy=pick-changed]');
      // The screen checks again by itself: a new result and a save button that works, with the
      // reason in the form and no error toast.
      cy.get('[data-cy=dynamic-count]').should(($count) => expect($count.text()).not.to.eq(before));
      cy.get('[data-cy=pick-changed]').should('contain', '→');
      // The sample says it was checked again, and a pick shown whole has no hint under it.
      cy.get('[data-cy=dynamic-sample-title]').should('contain', 'newly checked');
      cy.get('[data-cy=dynamic-sample] .sample-more').should('not.exist');
      cy.get('.notices .toast').should('not.exist');
      submit().should('not.be.disabled');
    });
    cy.request({ url: '/api/lists', qs: { query: 'Pick refused' } }).its('body.data.results').should('have.length', 0);
  });

  it('shows a new draw after a 409 when another editor saved the same limit first', () => {
    const rule = (n) => ({
      version: 1, base: { type: 'lists', lists: [baseId] }, match: 'all', conditions: [{ key: 'plan', op: 'eq', value: 'pro' }], pick: { n },
    });
    const name = `Pick shared ${Date.now()}`;
    cy.request('POST', '/api/lists/dynamic/preview', { filter: rule(2) }).its('body.data').then((p) => cy.request('POST', '/api/lists', {
      name, type: 'private', optin: 'single', tags: [], no_team: true, axm_filter: rule(2), pick_seed: p.seed, pick_fingerprint: p.fingerprint,
    })).then(({ body }) => { otherId = body.data.id; });

    // Editor B opens the list and asks for 3 people.
    openList(name);
    cy.get('[data-cy=pick-n]').clear().type('3');
    cy.get('[data-cy=dynamic-preview]').click();
    cy.get('[data-cy=dynamic-count]').invoke('text').then((before) => {
      // Editor A saves the same limit first, and then someone who matches joins.
      cy.request('POST', '/api/lists/dynamic/preview', { filter: rule(3), list_id: otherId }).its('body.data').then((p) => cy.request('PUT', `/api/lists/${otherId}`, {
        name, type: 'private', optin: 'single', tags: [], axm_filter: rule(3), pick_seed: p.seed, pick_fingerprint: p.fingerprint,
      }));
      cy.request('POST', '/api/subscribers', {
        email: `pick-${baseId}-shared@example.invalid.example.net`, name: '가상 동시 편집 합류', status: 'enabled', attribs: { plan: 'pro' }, lists: [baseId],
      });
      submit().should('not.be.disabled').click();
      cy.wait('@update').its('response.statusCode').should('eq', 409);
      // The check is made again with a new draw (not the other editor's saved people), so there is
      // a check to save and a way to draw once more.
      see('[data-cy=pick-changed]').should('contain', '→');
      cy.get('[data-cy=pick-redraw]').should('exist');
      cy.get('[data-cy=pick-state]').should('not.exist');
      cy.get('[data-cy=dynamic-count]').should(($count) => expect($count.text()).not.to.eq(before));
      cy.get('.notices .toast').should('not.exist');
      submit().should('not.be.disabled').click();
      cy.wait('@update').its('response.statusCode').should('eq', 200);
    });
    // B's save stored B's new draw, not A's people.
    cy.request({ url: '/api/lists', qs: { query: name } }).its('body.data.results.0').should((list) => {
      expect(list.axm_filter.pick).to.include({ n: 3, picked: 3 });
    });
  });
});
