// All data is synthetic. These tests use an already running disposable server;
// never call resetDB (its legacy helper kills processes and installs a new DB).
const storageKey = 'listmonk.axm.importMapping.v2';
const submit = () => cy.get('button[type=submit]');
const fileInput = () => cy.get('input[type=file]');
let listId;
let listName;

function chooseFile(fixture) {
  fileInput().selectFile(`cypress/fixtures/${fixture}`, { force: true });
}
function inlineFile(contents, name = 'synthetic.csv') {
  fileInput().selectFile({ contents: Cypress.Buffer.from(contents), fileName: name, mimeType: 'text/csv' }, { force: true });
}
function ready(count, wait = 30000) {
  cy.get('[data-cy=map-busy]', { timeout: wait }).should('not.exist');
  cy.get('[data-cy=map-summary]').should('contain', `${count}`);
  submit().should('not.be.disabled');
}
function setKey(index, value) {
  cy.get('[data-cy=map-busy]', { timeout: 30000 }).should('not.exist');
  // Forced: a conversion started by the step before may still take the focus off the input.
  cy.get(`[data-cy=map-key-${index}]`).clear({ force: true });
  cy.get(`[data-cy=map-key-${index}]`).focus().type(value, { force: true });
}
// A late list of names makes the Worker suggest again, and the reply changes the columns that are
// still left out. Nothing on the screen shows that reply, and "not busy" is also true just before
// it comes, so the page's Workers are wrapped once to count the replies.
function watchSuggestions() {
  cy.window().then((win) => {
    if (win.axmSuggested !== undefined) return;
    win.axmSuggested = 0;
    const Original = win.Worker;
    win.Worker = class extends Original {
      constructor(...args) {
        super(...args);
        // Registered before the page's own handler, so a count seen by the test is a reply the page has used.
        this.addEventListener('message', ({ data }) => { if (data && data.type === 'suggest') win.axmSuggested += 1; });
      }
    };
  });
}
function suggestionsApplied(count) {
  cy.window().should((win) => expect(win.axmSuggested, 'suggestion replies').to.be.at.least(count));
  settled();
}
function settled() {
  cy.get('[data-cy=map-busy]', { timeout: 30000 }).should('not.exist');
}
// A change starts a new conversion and the screen is re-rendered, which takes the focus off the
// list. The next select would then not be focused when Cypress checks it and fail as "disabled",
// so a select that follows another change is forced (its change events still fire).
function pick(index, role) {
  cy.get(`[data-cy=map-role-${index}]`).select(role, { force: true });
  settled();
}
// Only the email column starts on (LST-92). This turns the other columns on the way the old
// default did: the recognized ones as suggested, the rest as attributes. skip lists the columns
// to leave out (memo columns).
function turnOnAll(skip = []) {
  settled();
  cy.get('body').then(($body) => {
    if ($body.find('[data-cy=map-enable-recognized]').length) cy.get('[data-cy=map-enable-recognized]').click();
    settled();
  });
  cy.get('[data-cy=map-list] .map-row').each(($row, index) => {
    const select = $row.find('select');
    if (skip.includes(index) || select.val() !== 'discard') return;
    cy.wrap(select).select('attribute', { force: true });
    settled();
  });
}
// Waits for the import itself, not for a fixed time: it passes when the server says "finished",
// fails at once when the server says it failed or stopped, and gives up only when the progress
// has not moved for `stall` ms (a busy machine slows the rows down, it does not stop them).
function importFinished(stall = 60000) {
  const poll = (lastImported, since) => cy.request({ url: '/api/import/subscribers', log: false }).then(({ body }) => {
    const { status, imported } = body.data;
    if (status === 'finished') return;
    if (['failed', 'stopped'].includes(status)) throw new Error(`The import ended as "${status}" after ${imported} rows`);
    const moved = imported !== lastImported;
    if (!moved && Date.now() - since > stall) throw new Error(`The import (${status}) has not moved for ${stall} ms at ${imported} rows`);
    cy.wait(500, { log: false });
    poll(imported, moved ? Date.now() : since);
  });
  poll(-1, Date.now());
  // The screen follows the server by its own polling.
  cy.get('.status .has-text-success', { timeout: 30000 }).should('contain', 'finished');
}
function importRows(count, mapped = true) {
  if (mapped) ready(count);
  submit().click();
  importFinished();
  cy.request('/api/import/subscribers').its('body.data.imported').should('eq', count);
}
// Back to the upload form. The button is clicked itself, not at the spot Cypress measured: the
// used-lists table and the address check fill in above and below it after the import ends, which
// moves the button once the click is on its way.
function backToForm() {
  cy.get('[data-cy=import-done]').should('be.visible').and('not.have.class', 'is-loading').then(($button) => $button[0].click());
  cy.get('form.box', { timeout: 15000 }).should('be.visible');
}
function subscriber(email) {
  return cy.request({ url: '/api/subscribers', qs: { query: `email = '${email}'`, per_page: 1 } })
    .then(({ body }) => { expect(body.data.results).to.have.length(1); return body.data.results[0]; });
}

describe('CSV column mapping with the real Worker and import API', () => {
  before(() => {
    cy.loginAndVisit('/admin/subscribers/import');
    cy.location('pathname').should('eq', '/admin/subscribers/import');
    listName = `CSV synthetic ${Date.now()}`;
    cy.request('POST', '/api/lists', { name: listName, type: 'private', optin: 'single', tags: [] }).then(({ body }) => {
      listId = body.data.id;
      cy.request('POST', '/api/subscribers', {
        email: `key-sample-${listId}@example.invalid.example.net`, name: '가상 키 샘플', status: 'enabled', lists: [listId],
        attribs: { 'company-name': '가상 값', 회사명: '가상 값', company_name: '가상 값' },
      });
    });
  });

  beforeEach(() => {
    cy.viewport(1440, 1000);
    // The address check (address-check.cy.js) would look these synthetic *.invalid domains up
    // in real DNS and leave their rows out. Here it finds nothing.
    cy.intercept('POST', '/api/subscribers/address-check', (req) => req.reply({
      data: {
        total: req.body.emails.length, risky: 0, confirmed: 0, warning: 0, unknown: 0, pending: 0, classes: {}, issues: {},
      },
    }));
    cy.loginAndVisit('/admin/subscribers/import');
    cy.location('pathname').should('eq', '/admin/subscribers/import');
    cy.request('DELETE', '/api/import/subscribers');
    cy.clearLocalStorage();
    cy.visit('/admin/subscribers/import');
    cy.get('form.box').should('be.visible');
    cy.get('.list-selector input').type(listName);
    cy.contains('.list-selector .autocomplete a', listName).click();
    cy.get('.list-selector .tag').should('contain', listName);
  });

  it('decodes CP949 extension Hangul, reviews exclusions, imports arrays/strings, and remembers only the mapping', () => {
    cy.viewport(390, 844);
    cy.intercept('GET', '/api/subscribers?*list_id=*').as('keys');
    chooseFile('import-map-cp949.csv');
    cy.wait('@keys').then(({ request }) => {
      expect(request.query.per_page).to.eq('50');
      expect(request.query.order_by).to.eq('id');
    });
    cy.get('[data-cy=map-panel]').should('contain', 'CP949').and('contain', '똠 가상 하나');
    cy.get('[data-cy=map-list] .map-row').should('have.length', 6);
    cy.get('[data-cy=map-mode-raw] input').should('be.disabled');
    // Only the email column is on until the user turns the others on.
    cy.get('[data-cy=map-count-ok]').should('contain', '1');
    cy.get('[data-cy=map-key-4]').should('not.exist');
    turnOnAll([5]);
    // A known Korean label gets its attribute name without any input.
    cy.get('[data-cy=map-key-4]').should('have.value', 'member_no');
    ready(2);
    setKey(4, 'member_code');
    ready(2);
    cy.get('.map-counts > div strong').then(($counts) => expect([...$counts].map((el) => el.textContent)).to.deep.eq(['2', '4', '1']));
    cy.get('.map-issues p strong').should('have.length', 4).each(($item) => expect($item.text()).to.include('1'));
    cy.get('.map-issues p > span').each(($item, index) => expect($item.text()).to.include(String([6, 5, 4, 7][index])));
    // Left-out rows are a note on the email row, not a blocking error.
    cy.get('[data-cy=map-row-0]').should('have.class', 'is-warning');
    cy.get('[data-cy=map-state-0]').should('contain', '2');
    cy.get('[data-cy=map-count-error]').should('not.exist');
    // Samples, issue examples and the preview show the real values.
    cy.get('[data-cy=map-row-0] .map-sample').should('have.length', 3).first().should('have.text', 'CSV-CP949-FIRST@EXAMPLE.INVALID.example.net');
    cy.get('[data-cy=map-summary]').should('contain', 'wrong@example.');
    cy.get('[data-cy=map-preview]').should('contain', 'csv-cp949-first@example.invalid.example.net').and('contain', 'member_code').and('not.contain', '{"');
    importRows(2);
    subscriber('csv-cp949-first@example.invalid.example.net').then((sub) => {
      expect(sub.name).to.eq('똠 가상 하나');
      expect(sub.attribs).to.deep.eq({ company: '가상 회사', tags: ['개발', 'AI', '마케팅'], member_code: '00123' });
    });
    cy.window().then((win) => {
      const stored = win.localStorage.getItem(storageKey);
      expect(JSON.parse(stored).columns['회원 번호']).to.deep.eq({ role: 'attribute', key: 'member_code' });
      ['example.invalid', '가상 하나', '가상 회사', '00123'].forEach((cell) => expect(stored).not.to.include(cell));
    });
    backToForm();
    cy.get('form.box').should('be.visible');
    chooseFile('import-map-cp949.csv');
    cy.get('[data-cy=map-key-4]').should('have.value', 'member_code');
    ready(2);
    cy.window().then((win) => expect(win.document.documentElement.scrollWidth).to.eq(win.document.documentElement.clientWidth));
  });

  it('converts UTF-8 BOM to a comma CSV with the exact existing multipart API contract', () => {
    chooseFile('import-map-utf8-bom.csv');
    turnOnAll([5]);
    setKey(4, 'member_code');
    cy.intercept('POST', '/api/import/subscribers', (req) => {
      const body = typeof req.body === 'string' ? req.body : new TextDecoder().decode(req.body);
      expect(body).to.include('email,name,attributes\r\n');
      expect(body).to.include('"delim":","');
      expect(body).to.include(`"lists":[${listId}]`);
      expect(body).to.include('"overwrite_userinfo":false');
      expect(body).to.include('"overwrite_subscription_status":false');
      expect(body).not.to.include('메일 주소,성함');
      expect(body).to.include('""member_code"":""00123""');
    }).as('upload');
    importRows(2);
    cy.wait('@upload');
    subscriber('csv-utf8-first@example.invalid.example.net').its('attribs.tags').should('deep.eq', ['개발', 'AI']);
  });

  it('allows existing non-English/hyphen keys, and gracefully handles denied sample reads', () => {
    chooseFile('import-map-utf8-bom.csv');
    turnOnAll([5]);
    setKey(4, 'company-name');
    ready(2);
    cy.get('[data-cy=map-key-4]').clear();
    cy.get('[data-cy=map-key-4]').blur().focus();
    // The names in use follow the five standard names in the list.
    cy.contains('[data-cy=map-row-4] .dropdown-item', 'company-name').scrollIntoView().should('be.visible').click();
    cy.get('[data-cy=map-key-4]').should('have.value', 'company-name');
    cy.get('[data-cy=map-key-4]').focus().type('{selectall}new_key');
    cy.get('[data-cy=map-key-4]').should('have.value', 'new_key');
    ready(2);
    // The 회사명 column already has the standard name company.
    setKey(4, 'company');
    cy.get('[data-cy=map-row-4]').should('have.class', 'is-error');
    cy.get('[data-cy=map-state-4]').should('contain', 'Another column uses this name');
    cy.get('[data-cy=map-fix-4]').should('not.exist');
    submit().should('be.disabled');
    setKey(4, '회사명');
    ready(2);
    cy.intercept('GET', '/api/subscribers?*list_id=*', { statusCode: 403, body: { message: 'synthetic denied sample' } });
    cy.contains('.tags .tag', 'import-map-utf8-bom.csv').find('.delete').click();
    chooseFile('import-map-utf8-bom.csv');
    turnOnAll([5]);
    setKey(4, 'new_key');
    ready(2);
    cy.get('.toast').should('not.exist');
    importRows(2);
  });

  it('imports with a real import-only role despite subscriber sample reads returning 403', () => {
    const username = `csv-import-${listId}`;
    let roleId;
    cy.request('POST', '/api/roles/users', { name: username, permissions: ['subscribers:import'] }).then(({ body }) => { roleId = body.data.id; });
    cy.request('POST', '/api/roles/lists', { name: username, lists: [{ id: listId, permissions: ['list:get', 'list:manage'] }] }).then(({ body }) => {
      cy.request('POST', '/api/users', {
        username, password: 'csv-synthetic-only', password_login: true, email: `${username}@example.invalid.example.net`,
        name: '가상 가져오기 사용자', type: 'user', status: 'enabled', user_role_id: roleId, list_role_id: body.data.id,
      });
    });
    cy.visit('/admin/login?next=/admin/subscribers/import');
    cy.get('input[name=username]').type(username);
    cy.get('input[name=password]').type('csv-synthetic-only');
    cy.get('button[type=submit]').click();
    cy.get('form.box').should('be.visible');
    cy.get('.list-selector input').type(listName);
    cy.contains('.list-selector .autocomplete a', listName).click();
    cy.intercept('GET', '/api/subscribers?*list_id=*').as('deniedSample');
    inlineFile(`이메일,이름,추가 정보\nlimited-${listId}@example.invalid.example.net,가상 권한,00123`);
    cy.wait('@deniedSample').its('response.statusCode').should('eq', 403);
    turnOnAll();
    setKey(2, 'custom_key');
    importRows(1);
    cy.loginAndVisit('/admin/subscribers/import');
    cy.location('pathname').should('eq', '/admin/subscribers/import');
    subscriber(`limited-${listId}@example.invalid.example.net`).its('attribs.custom_key').should('eq', '00123');
  });

  it('rejects truncated multibyte bytes, NUL and oversize input before upload', () => {
    chooseFile('import-map-broken.csv');
    cy.get('[data-cy=map-error]').should('be.visible');
    submit().should('be.disabled');
    inlineFile('email,name\na@example.invalid.example.net,\0');
    cy.get('[data-cy=map-error]').should('be.visible');
    submit().should('be.disabled');
    cy.window().then((win) => cy.spy(win.File.prototype, 'arrayBuffer').as('readFile'));
    inlineFile(Cypress.Buffer.alloc(10 * 1024 * 1024 + 1, 65));
    cy.get('[data-cy=map-error]').should('contain', '10 MB');
    cy.get('@readFile').should('not.have.been.called');
    submit().should('be.disabled');
    inlineFile(`이메일\n${'too-many@example.invalid.example.net\n'.repeat(50001)}`);
    cy.get('[data-cy=map-error]').should('contain', '50,000');
    submit().should('be.disabled');
  });

  it('blocks the entire mapping when bad quotes make later row boundaries uncertain', () => {
    const people = Array.from({ length: 10 }, (_, i) => `quote-${i}@example.invalid.example.net,가상 ${i}`);
    for (const bad of ['quote-2@example.invalid.example.net,"unclosed', 'quote-2@example.invalid.example.net,"홍"길동']) {
      inlineFile('이메일,이름\nvalid-before@example.invalid.example.net,가상');
      ready(1);
      const rows = [...people];
      rows[2] = bad;
      inlineFile(`이메일,이름\n${rows.join('\n')}`);
      cy.get('[data-cy=map-error]').should('contain', 'quotes');
      cy.get('[data-cy=map-summary]').should('not.exist');
      cy.get('[data-cy=map-preview]').should('not.exist');
      cy.get('[data-cy=map-mode-raw] input').should('be.disabled');
      submit().should('be.disabled');
    }
    inlineFile('이메일,이름\nquote-good-a@example.invalid.example.net,"first\nsecond"\nquote-good-b@example.invalid.example.net,"He said ""yes"""');
    turnOnAll();
    ready(2);
    importRows(2);
    subscriber('quote-good-b@example.invalid.example.net').its('name').should('eq', 'He said "yes"');
  });

  it('names attributes from the labels and fixes a mistyped name in its own row', () => {
    inlineFile('이메일,이름,회사명,관심 태그,메모,추가 정보\nletter@example.invalid.example.net,가상,회사,AI,메모,00123');
    turnOnAll([4]);
    // Nothing to fix after turning the columns on: unknown Hangul labels are spelled out.
    ready(1);
    cy.get('[data-cy=map-key-5]').should('have.value', 'chuga_jeongbo');
    cy.get('[data-cy=map-state-5]').should('contain', 'automatic name');
    cy.get('[data-cy=map-state-2]').should('contain', 'Will be imported').and('not.contain', 'automatic');
    cy.get('[data-cy=map-count-ok]').should('contain', '5');
    cy.get('[data-cy=map-count-skipped]').should('contain', '1');
    cy.get('[data-cy=map-count-error]').should('not.exist');
    cy.get('[data-cy=map-row-4]').should('have.class', 'is-skipped');
    cy.get('[data-cy=map-role-4] option').then(($options) => expect([...$options].map((o) => o.value)).to.deep.eq(['email', 'name', 'attribute', 'tags', 'discard']));
    // A name that breaks the rule is reported in its row with a ready-made replacement.
    setKey(5, '추가 정보');
    cy.get('[data-cy=map-row-5]').should('have.class', 'is-error');
    cy.get('[data-cy=map-state-5]').should('contain', 'lowercase letters');
    cy.get('[data-cy=map-validation]').should('not.exist');
    submit().should('be.disabled');
    cy.get('[data-cy=map-key-0]').should('not.exist');
    cy.get('[data-cy=map-count-error]').should('contain', '1').click();
    cy.focused().should('have.attr', 'data-cy', 'map-key-5');
    cy.get('[data-cy=map-fix-5]').should('contain', 'chuga_jeongbo').click();
    cy.get('[data-cy=map-key-5]').should('have.value', 'chuga_jeongbo');
    ready(1);
    setKey(5, 'Extra Info');
    cy.get('[data-cy=map-fix-5]').should('contain', 'extra_info').click();
    ready(1);
    cy.get('[data-cy=map-key-5]').clear();
    cy.get('[data-cy=map-state-5]').should('contain', 'Enter an attribute name');
    cy.get('[data-cy=map-fix-5]').should('contain', 'chuga_jeongbo');
    setKey(5, 'custom_key');
    ready(1);
    // Problems that are not about one column stay above the list.
    cy.get('[data-cy=map-role-1]').select('email');
    cy.get('[data-cy=map-validation]').should('contain', 'Choose one column to save as the email');
    cy.get('[data-cy=map-state-0]').should('contain', 'Only one column can be the email');
    cy.get('[data-cy=map-state-1]').should('contain', 'Only one column can be the email');
    submit().should('be.disabled');
    cy.get('[data-cy=map-role-1]').select('name');
    ready(1);
    cy.window().then((win) => expect(win.document.documentElement.scrollWidth).to.eq(win.document.documentElement.clientWidth));
  });

  it('uploads a standard 60,000-row CSV unchanged while keeping the mapping row limit', () => {
    const text = `email;name;attributes\n${Array.from({ length: 60000 }, (_, i) => `raw-rows-${i}@example.invalid.example.net;Synthetic;`).join('\n')}`;
    inlineFile(text);
    cy.get('[data-cy=map-mode-raw] input', { timeout: 30000 }).should('be.checked').and('not.be.disabled');
    cy.get('[data-cy=map-busy]', { timeout: 30000 }).should('not.exist');
    cy.get('input[name=delim]').should('have.value', ';');
    cy.get('[data-cy=map-mode-mapping]').click();
    cy.get('[data-cy=map-error]').should('contain', '50,000');
    submit().should('be.disabled');
    cy.get('[data-cy=map-mode-raw]').click();
    cy.get('[data-cy=map-error]').should('not.exist');
    cy.intercept('POST', '/api/import/subscribers', (req) => {
      const body = typeof req.body === 'string' ? req.body : new TextDecoder().decode(req.body);
      expect(body).to.include(text);
      expect(body).to.include('"delim":";"');
    }).as('largeOriginal');
    importRows(60000, false);
    cy.wait('@largeOriginal');
    subscriber('raw-rows-59999@example.invalid.example.net').its('name').should('eq', 'Synthetic');
  });

  it('checks all UTF-8 bytes in an original CSV over 10 MiB without applying the mapping size limit', () => {
    const note = 'x'.repeat(900);
    const text = `email,name,attributes\n${Array.from({ length: 12000 }, (_, i) => `raw-size-${i}@example.invalid.example.net,Synthetic,"{""note"":""${note}""}"`).join('\n')}`;
    expect(Cypress.Buffer.byteLength(text)).to.be.greaterThan(10 * 1024 * 1024);
    inlineFile(Cypress.Buffer.concat([Cypress.Buffer.from(text), Cypress.Buffer.from([0xe3, 0x81])]));
    cy.get('[data-cy=map-error]', { timeout: 30000 }).should('contain', 'valid UTF-8');
    cy.get('[data-cy=map-mode-raw] input').should('be.disabled');
    submit().should('be.disabled');
    cy.window().then((win) => cy.spy(win.File.prototype, 'arrayBuffer').as('wholeFileRead'));
    inlineFile(text);
    cy.get('[data-cy=map-busy]', { timeout: 30000 }).should('not.exist');
    cy.get('[data-cy=map-mode-raw] input').should('be.checked').and('not.be.disabled');
    cy.get('@wholeFileRead').should('not.have.been.called');
    cy.get('[data-cy=map-mode-mapping]').click();
    cy.get('[data-cy=map-error]').should('contain', '10 MB');
    submit().should('be.disabled');
    cy.get('[data-cy=map-mode-raw]').click();
    importRows(12000, false);
    subscriber('raw-size-11999@example.invalid.example.net').its('attribs.note').should('eq', note);
  });

  it('lets users override encoding, change the delimiter, or treat the first row as data', () => {
    chooseFile('import-map-cp949.csv');
    cy.get('[data-cy=map-encoding]').select('utf-8');
    cy.get('[data-cy=map-error]').should('be.visible');
    cy.get('[data-cy=map-encoding]').select('cp949');
    cy.get('[data-cy=map-panel]').should('contain', '똠 가상 하나');
    inlineFile('이메일;이름;회사명\nsemi@example.invalid.example.net;가상 하나;00123');
    cy.get('input[name=delim]').should('have.value', ';');
    ready(1);
    cy.get('input[name=delim]').clear();
    submit().should('be.disabled');
    cy.get('input[name=delim]').type(';');
    ready(1);
    cy.window().then((win) => {
      const read = win.File.prototype.arrayBuffer;
      cy.stub(win.File.prototype, 'arrayBuffer').callsFake(function delayedRead() {
        return new Promise((resolve, reject) => setTimeout(() => read.call(this).then(resolve, reject), 200));
      });
    });
    inlineFile('noheader-a@example.invalid.example.net,가상 하나\nnoheader-b@example.invalid.example.net,가상 둘');
    cy.get('[data-cy=map-header]').click();
    cy.get('[data-cy=map-busy]').should('not.exist');
    cy.get('[data-cy=map-row-0] .map-row-name').should('contain', 'Column 1');
    cy.get('[data-cy=map-row-0] .map-sample').should('have.length', 2).first().should('have.text', 'noheader-a@example.invalid.example.net');
    cy.get('[data-cy=map-role-1]').select('name');
    ready(2);
    importRows(2);
    subscriber('noheader-a@example.invalid.example.net').its('name').should('eq', '가상 하나');
  });

  it('keeps standard UTF-8 CSV in original mode and preserves nested attributes', () => {
    inlineFile('email,name,attributes\nstandard@example.invalid.example.net,가상 표준,"{""nested"":{""code"":""00123""},""tags"":[""AI""]}"');
    cy.get('[data-cy=map-mode-raw] input').should('be.checked');
    submit().should('not.be.disabled').click();
    importFinished();
    subscriber('standard@example.invalid.example.net').its('attribs').should('deep.eq', { nested: { code: '00123' }, tags: ['AI'] });
  });

  it('preserves both overwrite defaults, replaces attributes only when chosen, and keeps blocklisting', () => {
    const email = `overwrite-${listId}@example.invalid.example.net`;
    cy.request('POST', '/api/subscribers', {
      email, name: '가상 원본', status: 'enabled', lists: [listId], preconfirm_subscriptions: true,
      attribs: { keep: 'original', legacy: 'value' },
    });
    const upload = (confirm = false) => {
      inlineFile(`email,name,attributes\n${email},가상 변경,"{""new_key"":""00123""}"`);
      cy.get('[data-cy=map-mode-raw] input').should('be.checked');
      submit().should('not.be.disabled').click();
      if (confirm) cy.get('.modal button.is-primary').click();
      importFinished();
    };
    upload();
    subscriber(email).then((sub) => {
      expect(sub.name).to.eq('가상 원본');
      expect(sub.attribs).to.deep.eq({ keep: 'original', legacy: 'value' });
      expect(sub.lists.find((list) => list.id === listId).subscription_status).to.eq('confirmed');
    });
    backToForm();
    cy.get('[data-cy=overwrite-user-info]').click();
    upload();
    subscriber(email).then((sub) => {
      expect(sub.name).to.eq('가상 변경');
      expect(sub.attribs).to.deep.eq({ new_key: '00123' });
      expect(sub.lists.find((list) => list.id === listId).subscription_status).to.eq('confirmed');
    });
    backToForm();
    cy.get('[data-cy=overwrite-sub-status]').click();
    upload(true);
    subscriber(email).then((sub) => expect(sub.lists.find((list) => list.id === listId).subscription_status).to.eq('unconfirmed'));
    backToForm();
    cy.get('[data-cy=check-blocklist] .check').click();
    inlineFile(`email\n${email}`);
    cy.get('[data-cy=map-mode-raw] input').should('be.checked');
    submit().should('not.be.disabled').click();
    importFinished();
    subscriber(email).its('status').should('eq', 'blocklisted');
  });

  it('terminates the Worker on file removal and does not leave an uploadable result', () => {
    cy.window().then((win) => cy.spy(win.Worker.prototype, 'terminate').as('terminateWorker'));
    chooseFile('import-map-cp949.csv');
    cy.get('[data-cy=map-list]').should('exist');
    cy.contains('.tags .tag', 'import-map-cp949.csv').find('.delete').click();
    cy.get('@terminateWorker').should('have.been.called');
    cy.get('[data-cy=map-panel]').should('not.exist');
    submit().should('be.disabled');
  });

  it('warns when its own completed upload has fewer imported rows', () => {
    inlineFile('이메일,이름\nmismatch-a@example.invalid.example.net,가상 하나\nmismatch-b@example.invalid.example.net,가상 둘');
    ready(2);
    cy.intercept('POST', '/api/import/subscribers', { body: { data: { status: 'importing', axm_import_id: 123 } } }).as('upload');
    cy.intercept('GET', '/api/import/subscribers', { body: { data: { status: 'finished', axm_import_id: 123, imported: 1, total: 2 } } }).as('finished');
    submit().click();
    cy.wait('@upload');
    cy.wait('@finished');
    cy.get('[data-cy=map-mismatch]').should('be.visible');
    cy.get('.status .has-text-success').should('not.exist');
  });

  it('checks status after a failed upload without applying its row count to another import', () => {
    inlineFile('이메일,이름\nmismatch-a@example.invalid.example.net,가상 하나\nmismatch-b@example.invalid.example.net,가상 둘');
    ready(2);
    cy.intercept('POST', '/api/import/subscribers', { statusCode: 500, body: { message: 'synthetic upload failure' } }).as('failedUpload');
    cy.intercept('GET', '/api/import/subscribers', { body: { data: { status: 'finished', imported: 1, total: 2 } } }).as('statusAfterFailure');
    submit().click();
    cy.wait('@failedUpload');
    cy.wait('@statusAfterFailure');
    cy.get('.status .has-text-success').should('contain', 'finished');
    cy.get('[data-cy=map-mismatch]').should('not.exist');
  });

  it('keeps the UI and preview bounded for 50,000 rows, then imports them all', () => {
    const text = `이메일,이름,회사명\n${Array.from({ length: 50000 }, (_, i) => `bulk-${i}@example.invalid.example.net,가상 ${i},00123`).join('\n')}`;
    inlineFile(text);
    turnOnAll();
    ready(50000, 120000);
    cy.get('[data-cy=map-list] .map-row').should('have.length', 3);
    cy.get('[data-cy=map-row-0] .map-sample').should('have.length', 3);
    cy.get('[data-cy=map-preview] tbody tr').should('have.length', 5);
    importRows(50000);
    subscriber('bulk-49999@example.invalid.example.net').its('attribs.company').should('eq', '00123');
  });
  it('suggests the standard names and stores country codes and follower numbers', () => {
    cy.request('/api/config').then(({ body }) => {
      expect(body.data.axm_standard_attribs.map(({ key, kind }) => `${key}:${kind}`)).to.deep.eq(
        ['country:country', 'follower:integer', 'company:text', 'title:text', 'industry:text', 'brand:text', 'website:text', 'mail_status:text', 'owner:text'],
      );
    });
    inlineFile([
      '이메일,이름,지역,팔로워,회사명,직함,업종',
      `std-a-${listId}@example.invalid.example.net,가상 하나,United States,"14,900", (주)가상 ,대표,뷰티`,
      `std-b-${listId}@example.invalid.example.net,가상 둘,미국,10K,가상 상사,매니저,식품`,
      `std-c-${listId}@example.invalid.example.net,가상 셋,PH,1.2M,,,`,
      `std-d-${listId}@example.invalid.example.net,가상 넷,uk,1만,,,`,
      `std-e-${listId}@example.invalid.example.net,가상 다섯,-,3.5천,,,`,
      `std-f-${listId}@example.invalid.example.net,가상 여섯,EU,약 2만,,,`,
      `std-g-${listId}@example.invalid.example.net,가상 일곱,Philippines/UAE,12.500,,,`,
    ].join('\n'));
    cy.get('[data-cy=map-busy]', { timeout: 30000 }).should('not.exist');
    turnOnAll();
    ['country', 'follower', 'company', 'title', 'industry'].forEach((key, n) => {
      cy.get(`[data-cy=map-key-${n + 2}]`).should('have.value', key);
      cy.get(`[data-cy=map-std-${n + 2}]`).should('contain', 'Standard');
    });
    cy.get('[data-cy=map-std-2]').should('contain', 'Country').and('contain', 'two-letter country code');
    cy.get('[data-cy=map-std-3]').should('contain', 'Followers').and('contain', 'number');
    // The sample values show what will be stored.
    cy.get('[data-cy=map-row-2] .map-sample').first().should('contain', 'United States').and('contain', 'US');
    cy.get('[data-cy=map-row-3] .map-sample').eq(1).should('contain', '10K').and('contain', '10000');
    // Values that are not a country or a number hold the upload back, in their own rows.
    cy.get('[data-cy=map-count-error]').should('contain', '2');
    submit().should('be.disabled');
    cy.get('[data-cy=map-row-2]').should('have.class', 'is-error');
    cy.get('[data-cy=map-state-2]').should('contain', '2 values are not a country');
    cy.get('[data-cy=map-unreadable-2]').should('contain', 'EU').and('contain', 'Philippines/UAE');
    cy.get('[data-cy=map-unreadable-3]').should('contain', '약 2만').and('contain', '12.500');
    cy.get('[data-cy=map-values-country]').should('contain', '3 changed').and('contain', '1 kept').and('contain', '1 taken as empty')
      .and('contain', '2 not read')
      .and('contain', 'United States → US')
      .and('contain', 'row 7 EU');
    cy.get('[data-cy=map-preview]').should('contain', 'not read');
    cy.get('[data-cy=map-blank-2]').click();
    submit().should('be.disabled');
    cy.get('[data-cy=map-blank-3]').click();
    cy.get('[data-cy=map-count-error]').should('not.exist');
    cy.get('[data-cy=map-row-2]').should('have.class', 'is-warning');
    cy.get('[data-cy=map-state-2]').should('contain', 'left out');
    // The decision can be taken back.
    cy.get('[data-cy=map-unblank-3]').click();
    submit().should('be.disabled');
    cy.get('[data-cy=map-blank-3]').click();
    cy.get('[data-cy=map-preview]').should('contain', 'left out').and('contain', '← United States');
    cy.get('[data-cy=map-preview] tbody tr').should('have.length', 7);
    cy.get('[data-cy=map-std-help]').should('not.have.attr', 'open');
    cy.get('[data-cy=map-std-help] summary').click();
    cy.get('[data-cy=map-std-help] tbody tr').should('have.length', 9).first().should('contain', 'country').and('contain', 'region');
    importRows(7);
    subscriber(`std-a-${listId}@example.invalid.example.net`).its('attribs').should('deep.eq', {
      country: 'US', follower: 14900, company: '(주)가상', title: '대표', industry: '뷰티',
    });
    subscriber(`std-b-${listId}@example.invalid.example.net`).its('attribs').should('deep.eq', {
      country: 'US', follower: 10000, company: '가상 상사', title: '매니저', industry: '식품',
    });
    subscriber(`std-c-${listId}@example.invalid.example.net`).its('attribs').should('deep.eq', { country: 'PH', follower: 1200000 });
    subscriber(`std-d-${listId}@example.invalid.example.net`).its('attribs').should('deep.eq', { country: 'GB', follower: 10000 });
    subscriber(`std-e-${listId}@example.invalid.example.net`).its('attribs').should('deep.eq', { follower: 3500 });
    // Unreadable values were left out, not stored under the standard names.
    subscriber(`std-f-${listId}@example.invalid.example.net`).then((sub) => expect(sub.attribs || {}).to.deep.eq({}));
    subscriber(`std-g-${listId}@example.invalid.example.net`).then((sub) => expect(sub.attribs || {}).to.deep.eq({}));
    // The stored number is read as a number by conditions.
    cy.request({
      url: '/api/subscribers',
      qs: { list_id: listId, attrib_filter: JSON.stringify([{ key: 'follower', op: 'gte', value: '1000000' }, { key: 'country', op: 'eq', value: 'PH' }]) },
    }).then(({ body }) => expect(body.data.results.map(({ email }) => email)).to.deep.eq([`std-c-${listId}@example.invalid.example.net`]));
  });

  it('keeps a column of Korean regions out of country until it gets another name', () => {
    inlineFile(`이메일,지역\nkr-a-${listId}@example.invalid.example.net,서울\nkr-b-${listId}@example.invalid.example.net,경기`);
    cy.get('[data-cy=map-busy]', { timeout: 30000 }).should('not.exist');
    turnOnAll();
    cy.get('[data-cy=map-key-1]').should('have.value', 'country');
    cy.get('[data-cy=map-state-1]').should('contain', '2 values are not a country').and('contain', 'save the column under another name');
    cy.get('[data-cy=map-row-1] .map-sample.is-unreadable').should('have.length', 2);
    submit().should('be.disabled');
    cy.get('[data-cy=map-rename-1]').click();
    cy.focused().should('have.attr', 'data-cy', 'map-key-1').type('region');
    // A name that reads like a standard one is pointed out, not refused.
    cy.get('[data-cy=map-twin-1]').should('contain', 'country');
    cy.get('[data-cy=map-row-1]').should('not.have.class', 'is-error');
    ready(2);
    cy.get('[data-cy=map-twin-use-1]').click();
    cy.get('[data-cy=map-key-1]').should('have.value', 'country');
    submit().should('be.disabled');
    setKey(1, 'region_kr');
    cy.get('[data-cy=map-twin-1]').should('not.exist');
    cy.get('[data-cy=map-values]').should('not.exist');
    importRows(2);
    subscriber(`kr-a-${listId}@example.invalid.example.net`).its('attribs').should('deep.eq', { region_kr: '서울' });
  });

  it('prefers names in use, also when they arrive after the file, and updates made-up names it remembered', () => {
    cy.request('POST', '/api/subscribers', {
      email: `names-${listId}@example.invalid.example.net`, name: '가상 이름 샘플', status: 'enabled', lists: [listId],
      attribs: { tiktokerurl: 'u', 성별: '여', region: 'US' },
    });
    cy.window().then((win) => win.localStorage.setItem(storageKey, JSON.stringify({
      columns: {
        지역: { role: 'attribute', key: 'region' },
        팔로워: { role: 'attribute', key: 'palrowo' },
        업종: { role: 'attribute', key: 'sector_kr' },
      },
      keys: ['region', 'palrowo'],
    })));
    // The names in use come back late: after the file has been read. The answer is held until the
    // columns are on the screen, not for a fixed time, so a slow read cannot let it arrive first
    // (then the Worker would never be asked again and there would be no reply to wait for).
    let fileRead = false;
    cy.intercept('GET', '/api/subscribers?*list_id=*', (req) => req.continue((res) => new Promise((resolve) => {
      const started = Date.now();
      const release = () => (fileRead || Date.now() - started > 90000 ? resolve() : setTimeout(release, 50));
      release();
    }))).as('lateKeys');
    watchSuggestions();
    inlineFile('이메일,TikTokerURL,성별,지역,팔로워,업종,Followers\nlate@example.invalid.example.net,u,여,US,100,뷰티,5');
    cy.get('[data-cy=map-list] .map-row').should('have.length', 7).then(() => { fileRead = true; });
    cy.wait('@lateKeys');
    // The suggestion with the names in use reaches the columns that are still left out; the
    // columns turned on after that take its keys.
    suggestionsApplied(1);
    turnOnAll();
    cy.get('[data-cy=map-key-1]').should('have.value', 'tiktokerurl');
    cy.get('[data-cy=map-key-2]').should('have.value', '성별');
    // region is in use too, but the standard name comes first; the remembered made-up names give way.
    cy.get('[data-cy=map-key-3]').should('have.value', 'country');
    cy.get('[data-cy=map-key-4]').should('have.value', 'follower');
    // A name chosen on purpose stays, and the second follower column gets a name of its own.
    cy.get('[data-cy=map-key-5]').should('have.value', 'sector_kr');
    cy.get('[data-cy=map-key-6]').should('have.value', 'followers');
    cy.get('[data-cy=map-twin-6]').should('not.exist');
    ready(1);
    // A column the user set is not replaced when the names arrive again.
    setKey(1, 'profile_url');
    cy.window().its('axmSuggested').then((before) => {
      // Taking the list off asks the Worker once, putting it back asks again when its names arrive.
      cy.get('.list-selector .tag .delete').click();
      cy.get('.list-selector input').type(listName);
      cy.contains('.list-selector .autocomplete a', listName).click();
      cy.wait('@lateKeys');
      suggestionsApplied(before + 2);
    });
    cy.get('[data-cy=map-key-1]').should('have.value', 'profile_url');
    cy.get('[data-cy=map-key-2]').should('have.value', '성별');
    // The name list offers the standard names first.
    cy.get('[data-cy=map-busy]', { timeout: 30000 }).should('not.exist');
    // Empty the name without typing: on CI (Chrome) cy.type()/clear() sometimes found this input
    // disabled although nothing in the page disables it (LST-110, runs 47594199061 and 47641974673).
    // Setting the value and firing the input event does the same without that actionability check.
    cy.get('[data-cy=map-key-6]').invoke('val', '').trigger('input', { force: true });
    cy.get('[data-cy=map-key-6]').should('have.value', '');
    cy.get('[data-cy=map-key-6]').focus().blur().focus();
    cy.get('[data-cy=map-row-6] .dropdown-item .map-option > span:first-child').then(($items) => {
      expect([...$items].slice(0, 5).map((el) => el.textContent)).to.deep.eq(['country', 'follower', 'company', 'title', 'industry']);
    });
    cy.get('[data-cy=map-row-6] .dropdown-item').first().should('contain', 'Country').and('contain', 'Standard');
  });

  it('starts with only the email on, keeps the suggested names ready, and turns recognized columns on in one click', () => {
    inlineFile(`이메일,성함,지역,팔로워,회사명,새로운열\nstarter-${listId}@example.invalid.example.net,가상 이름,US,10K,가상 상사,x`);
    cy.get('[data-cy=map-busy]', { timeout: 30000 }).should('not.exist');
    cy.get('[data-cy=map-role-0]').should('have.value', 'email');
    [1, 2, 3, 4, 5].forEach((n) => cy.get(`[data-cy=map-role-${n}]`).should('have.value', 'discard').and('be.visible'));
    cy.get('[data-cy=map-count-ok]').should('contain', '1');
    cy.get('[data-cy=map-count-skipped]').should('contain', '5');
    cy.get('[data-cy=map-only-email]').should('be.visible');
    cy.get('[data-cy=map-state-2]').should('contain', 'recognized as standard item (Country)');
    cy.get('[data-cy=map-state-1]').should('contain', 'Not imported').and('not.contain', 'recognized');
    cy.get('[data-cy=map-state-5]').should('not.contain', 'recognized');
    cy.get('[data-cy=map-discard-all]').should('be.visible');
    // Turning one column on fills its name at once, from the standard dictionary.
    pick(2, 'attribute');
    cy.get('[data-cy=map-key-2]').should('have.value', 'country');
    cy.get('[data-cy=map-only-email]').should('not.exist');
    cy.get('[data-cy=map-enable-recognized]').should('contain', '3');
    cy.get('[data-cy=map-enable-recognized]').click();
    // The button is gone once nothing is left to turn on; the focus moves to the reset button.
    cy.focused().should('have.attr', 'data-cy', 'map-discard-all');
    settled();
    cy.get('[data-cy=map-role-1]').should('have.value', 'name');
    cy.get('[data-cy=map-key-3]').should('have.value', 'follower');
    cy.get('[data-cy=map-key-4]').should('have.value', 'company');
    cy.get('[data-cy=map-role-5]').should('have.value', 'discard');
    cy.get('[data-cy=map-enable-recognized]').should('not.exist');
    cy.get('[data-cy=map-count-ok]').should('contain', '5');
    ready(1);
    // Back to the default in one click; the names stay for the next time a column is turned on.
    cy.get('[data-cy=map-discard-all]').click();
    settled();
    [1, 2, 3, 4, 5].forEach((n) => cy.get(`[data-cy=map-role-${n}]`).should('have.value', 'discard'));
    cy.get('[data-cy=map-count-ok]').should('contain', '1');
    cy.get('[data-cy=map-enable-recognized]').should('contain', '4');
    pick(4, 'attribute');
    cy.get('[data-cy=map-key-4]').should('have.value', 'company');
    // Only the email is saved: the subscriber has no name and no attributes.
    cy.get('[data-cy=map-discard-all]').click();
    settled();
    importRows(1);
    subscriber(`starter-${listId}@example.invalid.example.net`).then((sub) => {
      expect(sub.name).to.not.eq('가상 이름');
      expect(sub.attribs || {}).to.deep.eq({});
    });
  });

  it('remembers only the columns the user set, and ignores what an older version stored', () => {
    cy.window().then((win) => win.localStorage.setItem('listmonk.axm.importMapping.v1', JSON.stringify({
      columns: { 지역: { role: 'attribute', key: 'country' }, 회사명: { role: 'attribute', key: 'company' } },
      keys: ['country', 'company'],
    })));
    inlineFile(`이메일,지역,회사명\nmemory-${listId}@example.invalid.example.net,US,가상 상사`);
    cy.get('[data-cy=map-busy]', { timeout: 30000 }).should('not.exist');
    cy.get('[data-cy=map-role-1]').should('have.value', 'discard');
    cy.get('[data-cy=map-role-2]').should('have.value', 'discard');
    pick(1, 'attribute');
    importRows(1);
    cy.window().then((win) => {
      const columns = JSON.parse(win.localStorage.getItem(storageKey)).columns;
      expect(columns['지역']).to.deep.eq({ role: 'attribute', key: 'country' });
      expect(columns).not.to.have.property('회사명');
      expect(columns).not.to.have.property('이메일');
    });
    backToForm();
    inlineFile(`이메일,지역,회사명\nmemory-2-${listId}@example.invalid.example.net,US,가상 상사`);
    cy.get('[data-cy=map-busy]', { timeout: 30000 }).should('not.exist');
    cy.get('[data-cy=map-role-1]').should('have.value', 'attribute');
    cy.get('[data-cy=map-role-2]').should('have.value', 'discard');
    // A column that came back on from the memory is still recognized after a reset.
    cy.get('[data-cy=map-discard-all]').click();
    cy.get('[data-cy=map-role-1]').should('have.value', 'discard');
    cy.get('[data-cy=map-state-1]').should('contain', 'recognized as standard item (Country)');
    cy.get('[data-cy=map-enable-recognized]').should('contain', '2');
  });

  it('warns loudly when overwrite is on and no column besides the email is turned on', () => {
    cy.get('[data-cy=overwrite-user-info]').click();
    inlineFile(`이메일,회사명\noverwrite-warn-${listId}@example.invalid.example.net,가상 상사`);
    cy.get('[data-cy=map-busy]', { timeout: 30000 }).should('not.exist');
    cy.get('[data-cy=map-overwrite-strong]').should('be.visible').and('contain', 'Only the email is imported');
    cy.get('[data-cy=map-overwrite]').should('not.exist');
    pick(1, 'attribute');
    cy.get('[data-cy=map-overwrite-strong]').should('not.exist');
    cy.get('[data-cy=map-overwrite]').should('be.visible');
    pick(1, 'discard');
    cy.get('[data-cy=map-overwrite-strong]').should('be.visible');
    cy.get('[data-cy=overwrite-user-info]').click();
    cy.get('[data-cy=map-overwrite-strong]').should('not.exist');
    cy.get('[data-cy=map-overwrite]').should('not.exist');
  });

  it('still sends an explicitly chosen original CSV and reports the server header failure', () => {
    cy.get('input[type=file]').selectFile({ contents: Cypress.Buffer.from('email,name\nlegacy-failure@example.invalid.example.net,가상 구분자'), fileName: 'synthetic.csv', mimeType: 'text/csv' }, { force: true });
    cy.get('[data-cy=map-mode-raw] input').should('be.checked');
    cy.get('[data-cy=map-mode-raw]').click();
    cy.get('input[name=delim]').clear().type('|');
    cy.get('[data-cy=map-busy]').should('not.exist');
    cy.get('button[type=submit]').should('not.be.disabled').click();
    cy.get('.status .has-text-danger', { timeout: 15000 }).should('contain', 'failed');
    cy.request('/api/import/subscribers').its('body.data.status').should('eq', 'failed');
  });

});
