// LST-104: the campaign body editor (TinyMCE) through the real screen.
// Synthetic data only: every campaign is made through the API with the states the server allows
// (POST makes a draft; draft -> running -> finished goes through the status API, as in followup.cy.js).
// The editor is read with tinymce.get()[0]: its output (getContent) is what the round trip compares,
// because tinymce-vue only sends the editor output to the form on a change/input event, so opening
// and saving without an edit would re-save the stored body, not the editor output.
const corpus = require('../fixtures/richtext-roundtrip.json');

const stamp = Date.now();
let listId;
let subscriberId;
const made = [];
const dlg = '.tox-dialog';
const primary = '.tox-dialog__footer .tox-button:not(.tox-button--secondary)';

const create = (key, body, extra = {}) => cy.request('POST', '/api/campaigns', {
  name: `RT ${key} ${stamp}`,
  subject: `RT ${key}`,
  type: 'regular',
  messenger: 'email',
  content_type: 'richtext',
  body,
  lists: [listId],
  ...extra,
}).then(({ body: b }) => {
  made.push(b.data.id);
  return b.data.id;
});

// Opens the content tab and waits for the editor. Console warnings and errors of the page are kept in
// window.__log, so a test can say that TinyMCE complained about the license, a removed API or a TypeError.
const open = (id) => {
  cy.visit(`/admin/campaigns/${id}#content`, {
    onBeforeLoad(win) {
      win.__log = [];
      ['warn', 'error'].forEach((k) => {
        const orig = win.console[k];
        win.console[k] = (...a) => { win.__log.push(k + ': ' + a.map(String).join(' ')); orig.apply(win.console, a); };
      });
      win.addEventListener('error', (e) => win.__log.push('uncaught: ' + e.message));
    },
  });
  cy.get('.tox-tinymce', { timeout: 20000 }).should('be.visible');
  cy.window().should((w) => {
    const e = w.tinymce.get()[0];
    expect(e && e.initialized, 'editor ready').to.equal(true);
  });
};

// Typing into the CodeMirror 6 box of the source / insert-HTML windows is not seen by CodeMirror when it comes
// from Cypress, so the text goes in through the view that CodeMirror keeps on its DOM node (cmView.view).
const setCode = (text, replaceAll = false) => cy.get('.modal.is-active .cm-content').then(($c) => {
  const { view } = $c[0].cmView;
  const at = view.state.selection.main.head;
  view.dispatch({ changes: replaceAll ? { from: 0, to: view.state.doc.length, insert: text } : { from: at, insert: text } });
});

// A narrow editor folds the last toolbar buttons behind a "more" button (named differently in 5 and 7).
const toolbarButton = (label) => {
  cy.get('body').then(($b) => {
    if (!$b.find('button[aria-label="' + label + '"]:visible').length) {
      cy.get('button[aria-label^="Reveal or hide"], button[aria-label="More..."]').first().click();
    }
  });
  return cy.get('button[aria-label="' + label + '"]').filter(':visible').first();
};

const major = (w) => String(w.tinymce.majorVersion);
const editor = () => cy.window().then((w) => w.tinymce.get()[0]);
// Retries until the assertion holds: after a reload the editor exists a moment before its body is filled.
const out = () => cy.window().then((w) => w.tinymce.get()[0].getContent());
const outHas = (...parts) => cy.window().should((w) => {
  const ed = w.tinymce.get()[0];
  expect(ed && ed.initialized ? ed.getContent() : '', 'editor').to.contain(parts[0]);
});
const noProblems = () => cy.window().then((w) => {
  // 5.10.9 itself warns that the imagetools plugin is deprecated; the license, removed-API and TypeError
  // messages are the ones TinyMCE 7 would give when something is wrong.
  const pattern = major(w) === '5' ? /TypeError|not a function|Error in / : /evaluation|license|deprecat|removed in|TypeError|not a function|Error in /i;
  const bad = w.__log.filter((l) => pattern.test(l));
  expect(bad, 'console problems').to.deep.equal([]);
});

// An edit that changes nothing in the end: it makes tinymce-vue send the editor output to the form (it listens to
// the editor's input event). The event is sent through the editor on purpose: a typed key also moves the caret and,
// next to a table, a figure or an embed, adds a paragraph or keeps the letter, which differs per version and per click
// position and is not what this spec compares. Typing itself is covered by "saves typed text and shows it after a reload".
const touch = () => cy.window().then((w) => {
  const ed = w.tinymce.get()[0];
  (ed.dispatch || ed.fire).call(ed, 'input');
});

const save = () => {
  cy.intercept('PUT', '/api/campaigns/*').as('put');
  cy.get('[data-cy=btn-save]:visible').first().click();
  return cy.wait('@put').its('request.body.body');
};
const stored = (id) => cy.request(`/api/campaigns/${id}`).its('body.data.body');
const campaignPreview = (id) => cy.request(`/api/campaigns/${id}/preview`).its('body');

const waitFinished = (id, tries = 60) => cy.request(`/api/campaigns/${id}`).then(({ body }) => {
  if (body.data.status !== 'finished' && tries > 0) {
    cy.wait(1000);
    return waitFinished(id, tries - 1);
  }
  expect(body.data.status).to.equal('finished');
});

// editor: what the editor gives for the stored body; saved: what is saved after an edit event (the same value).
const wantOf = (c, w) => {
  const use7 = major(w) === '7' && c.allowed_diff && c.allowed_diff.approved;
  const editorOut = use7 && c.allowed_diff.expected7 ? c.allowed_diff.expected7 : c.expected;
  // nbsp_only: 7 sometimes writes a space next to an inline element as &nbsp; (depends on the caret at that moment);
  // the page looks the same, so those bodies are compared with &nbsp; read as a space.
  const norm = use7 && c.allowed_diff.nbsp_only ? (x) => String(x).replace(/\u00a0/g, ' ') : (x) => x;
  return { editorOut, saved: editorOut, norm };
};

describe('Richtext editor (TinyMCE)', () => {
  // Wide enough that the toolbar is not folded into its "more" button.
  beforeEach(() => cy.viewport(1920, 1100));

  before(() => {
    cy.loginAndVisit('/admin/campaigns');
    cy.request('POST', '/api/lists', {
      name: `RT list ${stamp}`, type: 'private', optin: 'single', no_team: true,
    }).then(({ body }) => {
      listId = body.data.id;
      cy.request('POST', '/api/subscribers', {
        email: `rt-${stamp}@example.invalid.example.net`, name: 'RT', status: 'enabled', lists: [listId], preconfirm_subscriptions: true,
      }).then((r) => { subscriberId = r.body.data.id; });
    });
  });

  // Leave nothing behind: the campaign table is paged, newest first, and the specs that run after this one look
  // for their own rows on its first page (reaction-lists, followup).
  after(() => {
    cy.loginAndVisit('/admin/campaigns');
    made.forEach((id) => cy.request({ method: 'DELETE', url: `/api/campaigns/${id}`, failOnStatusCode: false }));
    cy.then(() => {
      cy.request({ method: 'DELETE', url: `/api/subscribers/${subscriberId}`, failOnStatusCode: false });
      cy.request({ method: 'DELETE', url: `/api/lists/${listId}`, failOnStatusCode: false });
    });
  });

  it('has at least two canaries: bodies that the editor rewrites', () => {
    const canaries = corpus.cases.filter((c) => c.expected !== c.input);
    expect(canaries.length).to.be.at.least(2);
  });

  // The help plugin asks the server for a keyboard-navigation script when the editor language has none bundled; the
  // server answers with index.html and the page throws. es -> es_419 and it -> it_IT are the two names that need an alias.
  ['fr', 'es', 'it'].forEach((lang) => {
    it(`opens in ${lang} without asking the server for help resources`, () => {
      cy.intercept('GET', '/api/config', (req) => req.continue((res) => { res.body.data.lang = lang; })).as('cfg');
      cy.intercept('GET', '**/plugins/help/**').as('helpReq');
      create(`lang-${lang}`, '<p>Lang</p>').then((id) => {
        open(id);
        cy.get('@helpReq.all').should('have.length', 0);
        cy.window().should((w) => {
          expect(w.tinymce.get()[0].options.get('language'), 'editor language').to.not.equal('en');
          expect(w.__log.filter((l) => /^uncaught/.test(l)), 'page errors').to.deep.equal([]);
        });
      });
    });
  });

  it('serves the GPL notices of the editor next to the admin static files', () => {
    ['tinymce-license.md', 'tinymce-notices.txt', 'GPL-2.0.txt', 'README.md'].forEach((f) => {
      cy.request(`/admin/static/tinymce/licenses/${f}`).then((r) => {
        expect(r.status, f).to.equal(200);
        expect(r.body.length, f).to.be.greaterThan(100);
      });
    });
  });

  it('opens with its toolbar and without console problems', () => {
    create('open', '<p>Open me</p>').then((id) => {
      open(id);
      cy.get('.tox-tinymce .tox-toolbar__group').should('have.length.greaterThan', 3);
      cy.window().then((w) => {
        const labels = Cypress.$(w.document).find('.tox-toolbar__group button').toArray().map((b) => b.getAttribute('aria-label'));
        // The three select buttons are named formatselect/styleselect/fontsizeselect in 5 and blocks/styles/fontsize
        // in 7; their labels start the same way in both ("Block…", "Format…", "Font size…").
        ['Block', 'Format', 'Font size'].forEach((l) => expect(labels.some((x) => x && x.startsWith(l)), l).to.equal(true));
        ['Insert HTML', 'Insert/edit link', 'Insert/edit image', 'Table'].forEach((l) => expect(labels, l).to.include(l));
        // The source-code button may sit behind the toolbar's "more" button on a narrow editor: ask the registry.
        const buttons = w.tinymce.get()[0].ui.registry.getAll().buttons;
        ['html', 'insert-html'].forEach((b) => expect(buttons, b).to.have.property(b));
      });
      noProblems();
    });
  });

  // 2. Round trip: every body of the corpus is opened, the editor output is compared with the output of
  // 5.10.9, then a key press sends it to the form and the saved body (request and database) is compared too.
  corpus.cases.forEach((c) => {
    it(`round trip: ${c.name}`, () => {
      create(`rt-${c.name}`, c.input).then((id) => {
        open(id);
        cy.window().then((w) => {
          const want = wantOf(c, w);
          expect(want.norm(w.tinymce.get()[0].getContent()), 'editor output').to.equal(want.editorOut);
          touch();
          save().then((b) => expect(want.norm(b), 'saved request body').to.equal(want.saved));
          stored(id).then((b) => expect(want.norm(b), 'stored body').to.equal(want.saved));
          if (want.saved !== c.input) {
            // The database body was replaced by the editor output, not re-saved as it was.
            stored(id).should('not.equal', c.input);
          }
        });
      });
    });
  });

  it('saves typed text and shows it after a reload', () => {
    create('typed', '<p>Typed</p>').then((id) => {
      open(id);
      cy.get('iframe.tox-edit-area__iframe').its('0.contentDocument.body').then((b) => cy.wrap(b).type('{selectall}SAVED-104'));
      // The typed text is in the editor, and the form has it, before Save is pressed.
      cy.window().should((w) => expect(w.tinymce.get()[0].getContent(), 'editor').to.contain('SAVED-104'));
      save().should('contain', 'SAVED-104');
      cy.reload();
      cy.get('.tox-tinymce', { timeout: 20000 }).should('be.visible');
      outHas('SAVED-104');
    });
  });

  it('previews the body being edited, not the stored one', () => {
    create('preview', '<p>STORED-104</p>').then((id) => {
      open(id);
      cy.get('iframe.tox-edit-area__iframe').its('0.contentDocument.body').then((b) => cy.wrap(b).type('{selectall}EDIT-104'));
      cy.window().should((w) => expect(w.tinymce.get()[0].getContent(), 'editor').to.contain('EDIT-104'));
      cy.intercept('POST', '/api/campaigns/*/preview').as('pv');
      cy.get('[data-cy=btn-preview]').click();
      cy.wait('@pv').then(({ request, response }) => {
        const form = new URLSearchParams(request.body);
        expect(form.get('content_type')).to.equal('richtext');
        expect(form.get('body')).to.contain('EDIT-104').and.not.contain('STORED-104');
        expect(response.statusCode).to.equal(200);
        expect(response.body).to.contain('EDIT-104').and.not.contain('STORED-104');
      });
      // The database still has the stored body, until the edit is saved.
      campaignPreview(id).should('contain', 'STORED-104').and('not.contain', 'EDIT-104');
      cy.get('.modal.is-active .modal-close, .modal.is-active .modal-background').first().click({ force: true });
      save().should('contain', 'EDIT-104');
      campaignPreview(id).should('contain', 'EDIT-104');
    });
  });

  it('tracks a link: the box is on the dialog, the suffix is saved and the box is checked on reopen', () => {
    create('link', '<p>link me</p>').then((id) => {
      open(id);
      editor().then((ed) => { ed.selection.select(ed.getBody().querySelector('p'), true); ed.execCommand('mceLink'); });
      cy.get(dlg).should('be.visible');
      cy.get(`${dlg} input[type=url]`).clear().type('https://example.com/trk');
      cy.contains(`${dlg} label.tox-checkbox`, 'Track link?').find('input').check({ force: true });
      cy.get(primary).click();
      cy.get(dlg).should('not.exist');
      save().should('contain', 'href="https://example.com/trk@TrackLink"');
      cy.reload();
      cy.get('.tox-tinymce', { timeout: 20000 }).should('be.visible');
      cy.window().should((w) => expect(w.tinymce.get()[0] && w.tinymce.get()[0].initialized).to.equal(true));
      editor().then((ed) => { ed.selection.select(ed.getBody().querySelector('a')); ed.execCommand('mceLink'); });
      cy.get(`${dlg} input[type=url]`).should('have.value', 'https://example.com/trk');
      cy.contains(`${dlg} label.tox-checkbox`, 'Track link?').find('input').should('be.checked');
      cy.get(`${dlg}__footer .tox-button--secondary`).first().click();
    });
  });

  it('embeds an image: the box is on the dialog, change is dispatched after the attribute is set, the attribute is saved', () => {
    create('embed', '<p>embed me</p>').then((id) => {
      open(id);
      editor().then((ed) => { ed.selection.setCursorLocation(ed.getBody().querySelector('p'), 1); ed.execCommand('mceImage'); });
      // The media picker opens from the dialog (file_picker_callback). The test image has no uploads folder
      // (POST /api/media answers 500 there, as in CI), so the address is typed instead of picked.
      cy.get(`${dlg} .tox-browse-url`).click();
      cy.get('.modal.is-active [data-cy=btn-toggle-upload]').should('be.visible');
      cy.get('.modal.is-active .modal-background').click({ force: true });
      cy.get('.modal.is-active').should('not.exist');
      cy.get(`${dlg} input[type=url]`).first().clear().type('https://example.com/embed-104.png');
      cy.contains(`${dlg} label.tox-checkbox`, 'Embed inline').find('input').check({ force: true });
      // Watch the editor's change event from here on. The app sends one itself after it sets data-embed; the editor
      // sends another when the dialog closes, so without the app's call there would be only one with the attribute set.
      cy.window().then((w) => {
        const ed = w.tinymce.get()[0];
        w.__events = [];
        ['dispatch', 'fire'].forEach((m) => {
          if (typeof ed[m] !== 'function') return;
          const orig = ed[m].bind(ed);
          ed[m] = (type, ...rest) => {
            if (type === 'change') w.__events.push({ m, embed: Boolean(ed.getBody().querySelector('img[data-embed]')) });
            return orig(type, ...rest);
          };
        });
      });
      cy.get(primary).click();
      cy.get(dlg).should('not.exist');
      cy.window().its('__events').should((ev) => expect(ev.map((e) => e.embed), 'change events: one from the dialog before data-embed, two after (the second is the app\'s own)').to.deep.equal([false, true, true]));
      save().should('contain', 'data-embed="true"');
      stored(id).should('contain', 'data-embed="true"');
      cy.reload();
      cy.get('.tox-tinymce', { timeout: 20000 }).should('be.visible');
      cy.window().should((w) => expect(w.tinymce.get()[0] && w.tinymce.get()[0].initialized).to.equal(true));
      editor().then((ed) => { ed.selection.select(ed.getBody().querySelector('img')); ed.execCommand('mceImage'); });
      cy.contains(`${dlg} label.tox-checkbox`, 'Embed inline').find('input').should('be.checked');
      cy.get(`${dlg}__footer .tox-button--secondary`).first().click();
    });
  });

  it('edits the source and inserts HTML through the editor it holds', () => {
    create('source', '<p>Source</p>').then((id) => {
      open(id);
      toolbarButton('Source code').click();
      setCode('SRC-104', true);
      cy.get('.modal.is-active .modal-card-foot .is-primary').click();
      out().should('contain', 'SRC-104').and('not.contain', 'Source');
      cy.get('button[aria-label="Insert HTML"]').click();
      setCode('INS-104');
      cy.get('.modal.is-active .modal-card-foot .is-primary').click();
      outHas('INS-104');
      touch();
      save().should('contain', 'SRC-104').and('contain', 'INS-104');
      stored(id).should('contain', 'INS-104');
    });
  });

  describe('read only', () => {
    const readonly = () => cy.window().should((w) => {
      const ed = w.tinymce.get()[0];
      // 5 marks the body not editable; 7 has a read-only mode (and keeps the body editable for its own use).
      if (major(w) === '7') expect(ed.mode.get(), 'mode').to.equal('readonly');
      else expect(ed.getBody().getAttribute('contenteditable'), 'body contenteditable').to.equal('false');
    });

    it('a finished campaign (draft -> running -> finished through the API) opens read only', () => {
      create('ro-finished', '<p>RO-104</p>').then((id) => {
        cy.request('PUT', `/api/campaigns/${id}/status`, { status: 'running' });
        waitFinished(id);
        open(id);
        readonly();
        noProblems();
        outHas('RO-104');
        // Typing, Enter, Backspace and an editor command change nothing in a read-only editor.
        cy.get('iframe.tox-edit-area__iframe').its('0.contentDocument.body').then((b) => cy.wrap(b).type('TYPED-104{enter}{backspace}', { force: true }));
        editor().then((ed) => { ed.execCommand('mceInsertContent', false, 'CMD-104'); });
        cy.window().should((w) => expect(w.tinymce.get()[0].getContent(), 'editor').to.equal('<p>RO-104</p>'));
      });
    });

    it('a campaign started from the screen opens read only afterwards', () => {
      create('ro-start', '<p>RO-START-104</p>').then((id) => {
        open(id);
        cy.intercept('PUT', '/api/campaigns/*/status').as('status');
        cy.get('[data-cy=btn-start]').click();
        cy.get('[data-cy=send-confirm][data-state=ready]').should('exist');
        cy.get('[data-cy=send-ok]').click();
        cy.wait('@status').its('request.body.status').should('equal', 'running');
        cy.location('pathname').should('match', /\/admin\/campaigns$/);
        open(id);
        readonly();
        noProblems();
      });
    });

    // DEFENCE TEST, not a user flow. Nothing on the real screen flips canEdit on an open editor (Campaign.vue
    // makes a new editor when it reloads the data), but tinymce-vue 3.2.8 calls editor.setMode() when its
    // disabled prop changes, and TinyMCE 7 has no setMode. This sets the prop by hand to check the shim in
    // RichtextEditor.vue (the part that joins the library and the editor), not a path a person can take.
    it('DEFENCE: the disabled prop of the editor component flips an open editor to read only without an error', () => {
      create('ro-flip', '<p>FLIP-104</p>').then((id) => {
        open(id);
        cy.get('.richtext-editor').then(($el) => {
          const vm = $el[0].__vue__;
          const wrapper = vm.$children[0];
          expect(wrapper._props, 'tinymce-vue component props').to.have.property('disabled');
          wrapper._props.disabled = true;
        });
        readonly();
        noProblems();
        cy.window().then((w) => expect(w.__log.filter((l) => /^uncaught/.test(l))).to.deep.equal([]));
      });
    });
  });

  it('keeps table attributes as HTML attributes when a table is edited or inserted', () => {
    const table = corpus.cases.find((c) => c.name === 'table-attrs').input;
    create('table', table).then((id) => {
      open(id);
      editor().then((ed) => { ed.selection.select(ed.getBody().querySelector('table')); ed.execCommand('mceTableProps'); });
      const field = (label, value) => cy.contains(`${dlg} .tox-form__group`, label).find('input').clear().type(value);
      field('Cell spacing', '4');
      field('Cell padding', '12');
      field('Border width', '3');
      cy.get(primary).click();
      cy.get(dlg).should('not.exist');
      editor().then((ed) => {
        ed.selection.setCursorLocation(ed.getBody().querySelector('p') || ed.getBody().lastChild, 0);
        ed.selection.select(ed.getBody().querySelector('table'));
        ed.selection.collapse(false);
        ed.execCommand('mceInsertTable', false, { rows: 2, columns: 2 });
      });
      save().then((saved) => {
        const doc = new DOMParser().parseFromString(saved, 'text/html');
        const tables = doc.querySelectorAll('table');
        expect(tables.length, 'tables').to.be.at.least(2);
        const t = doc.querySelector('table[cellpadding]');
        expect(t.getAttribute('border'), 'border attribute').to.equal('3');
        expect(t.getAttribute('cellpadding'), 'cellpadding attribute').to.equal('12');
        expect(t.getAttribute('cellspacing'), 'cellspacing attribute').to.equal('4');
        expect(t.getAttribute('bgcolor'), 'bgcolor kept').to.equal('#f4f4f4');
        expect(doc.querySelectorAll('colgroup').length, 'no colgroup').to.equal(0);
        expect(doc.querySelectorAll('table[border="1"]').length, 'the inserted table has border="1"').to.be.at.least(1);
      });
    });
  });
});
