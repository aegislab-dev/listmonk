import test from 'node:test';
import assert from 'node:assert/strict';
import newestFirst from '../src/lib/list-order.js';

test('newer lists come first, by created time then id', () => {
  const lists = [
    { id: 1, createdAt: '2024-01-01T00:00:00Z' },
    { id: 3, createdAt: '2024-03-01T00:00:00Z' },
    { id: 2, createdAt: '2024-03-01T00:00:00Z' },
    { id: 4, createdAt: '2024-02-01T00:00:00Z' },
  ];
  assert.deepEqual(newestFirst(lists).map((l) => l.id), [3, 2, 4, 1]);
});

test('lists without a created time fall back to id order and the input is not changed', () => {
  const lists = [{ id: 1 }, { id: 5 }, { id: 3 }];
  assert.deepEqual(newestFirst(lists).map((l) => l.id), [5, 3, 1]);
  assert.deepEqual(lists.map((l) => l.id), [1, 5, 3]);
});
