// LST-123: what a save of the campaign page sends about its tags, and the page's tags after it.
import test from 'node:test';
import assert from 'node:assert/strict';
import {
  CAIRN_TAG, hasCairnTag, tagFields, tagsAfterSave,
} from '../src/cairn-tag.js';

const V = '2026-12-16T04:00:00.123456Z';

test('only the exact tag counts', () => {
  assert.equal(hasCairnTag(['a', CAIRN_TAG, 'b']), true);
  for (const tags of [null, undefined, [], ['발송:Cairn'], ['발송:cairn2'], [' 발송:cairn'], ['cairn'], ['발송']]) {
    assert.equal(hasCairnTag(tags), false, JSON.stringify(tags));
  }
});

test('unchanged tags are left out of every save', () => {
  for (const explicit of [true, false]) {
    for (const tags of [[], ['a'], ['a', CAIRN_TAG]]) {
      assert.deepEqual(tagFields({
        saved: tags, form: [...tags], version: V, explicit,
      }), { fields: {}, sent: null, held: false });
    }
  }
});

test('other tag changes are sent without a version', () => {
  assert.deepEqual(tagFields({
    saved: ['a'], form: ['a', 'b'], version: V, explicit: false,
  }).fields, { tags: ['a', 'b'] });
  assert.deepEqual(tagFields({
    saved: ['a', CAIRN_TAG], form: ['a', CAIRN_TAG, 'b'], version: V, explicit: true,
  }).fields, { tags: ['a', CAIRN_TAG, 'b'] });
  assert.deepEqual(tagFields({
    saved: ['a'], form: [], version: V, explicit: true,
  }).fields, { tags: [] });
});

test('the save button takes the Cairn tag off with the version the page saw', () => {
  assert.deepEqual(tagFields({
    saved: ['a', CAIRN_TAG], form: ['a'], version: V, explicit: true,
  }), { fields: { tags: ['a'], updated_at: V }, sent: ['a'], held: false });
  assert.deepEqual(tagFields({
    saved: [CAIRN_TAG], form: [], version: V, explicit: true,
  }).fields, { tags: [], updated_at: V });
});

test('any other save keeps the Cairn tag and sends only the other changes', () => {
  assert.deepEqual(tagFields({
    saved: ['a', CAIRN_TAG], form: ['a'], version: V, explicit: false,
  }), { fields: {}, sent: null, held: true });
  assert.deepEqual(tagFields({
    saved: ['a', CAIRN_TAG], form: ['a', 'b'], version: V, explicit: false,
  }), { fields: { tags: ['a', 'b', CAIRN_TAG] }, sent: ['a', 'b', CAIRN_TAG], held: true });
});

test('after a save the page takes the server tags, keeping edits made while waiting', () => {
  // Nothing edited while waiting: the server's tags, also a Cairn tag the page had not seen.
  assert.deepEqual(tagsAfterSave({
    before: ['a'], answer: ['a', CAIRN_TAG], sentFrom: ['a'], now: ['a'],
  }), ['a', CAIRN_TAG]);
  // Edited while waiting: the edit stays, and the new Cairn tag is added to it, not read as removed.
  assert.deepEqual(tagsAfterSave({
    before: ['a'], answer: ['a', CAIRN_TAG], sentFrom: ['a'], now: ['a', 'b'],
  }), ['a', 'b', CAIRN_TAG]);
  // A removal held back by a save that was not the save button stays off the page.
  assert.deepEqual(tagsAfterSave({
    before: ['a', CAIRN_TAG], answer: ['a', CAIRN_TAG], sentFrom: ['a'], now: ['a'],
  }), ['a']);
  // The removal that was saved.
  assert.deepEqual(tagsAfterSave({
    before: ['a', CAIRN_TAG], answer: ['a'], sentFrom: ['a'], now: ['a'],
  }), ['a']);
});

test('a request that sent no tags keeps the tags edited and not saved yet (LST-123 review)', () => {
  // Unscheduling: the page had added two tags, the server still has the old one.
  assert.deepEqual(tagsAfterSave({
    before: ['original'], answer: ['original'], sentFrom: ['original'], now: ['original', 'new-tag', CAIRN_TAG],
  }), ['original', 'new-tag', CAIRN_TAG]);
  // Nothing edited: the page takes what the server has, also a Cairn tag put on meanwhile.
  assert.deepEqual(tagsAfterSave({
    before: ['original'], answer: ['original', CAIRN_TAG], sentFrom: ['original'], now: ['original'],
  }), ['original', CAIRN_TAG]);
  // Edited, and Cairn put its tag on meanwhile: both.
  assert.deepEqual(tagsAfterSave({
    before: ['original'], answer: ['original', CAIRN_TAG], sentFrom: ['original'], now: ['original', 'x'],
  }), ['original', 'x', CAIRN_TAG]);
});

test('a retry of a new campaign never takes the Cairn tag off (LST-123 review)', () => {
  // The first retry's answer carried a tag Cairn put on; the page now shows it.
  assert.deepEqual(tagsAfterSave({
    before: [], answer: [CAIRN_TAG], sentFrom: [], now: [],
  }), [CAIRN_TAG]);
  // Had the page not shown it, the next retry (not the save button) still keeps it on the server.
  const r = tagFields({ saved: [CAIRN_TAG], form: [], version: 'v', explicit: false });
  assert.deepEqual(r.fields, {});
  assert.equal(r.held, true);
});
