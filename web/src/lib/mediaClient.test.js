import test from 'node:test';
import assert from 'node:assert/strict';
import { normalizeMediaKey, parseAngleFromName } from './mediaClient.js';

test('normalizeMediaKey handles Drive punctuation, trademarks, and whitespace', () => {
  assert.equal(normalizeMediaKey('15.6" Cypress EcoSmart® Hero Backpack'), '15 6 cypress ecosmart hero backpack');
  assert.equal(normalizeMediaKey('Re Fleece Joggers.'), 're fleece joggers');
  assert.equal(normalizeMediaKey("Women's Stretch Joggers"), 'womens stretch joggers');
});

test('parseAngleFromName extracts angle tokens including extensionless names', () => {
  assert.equal(parseAngleFromName('Classic Urban Joggers Front'), 'front');
  assert.equal(parseAngleFromName('Aspen Skort - Hot Coral Back'), 'back');
  assert.equal(parseAngleFromName('Candy Skort - Red Side 1.png'), 'side_1');
  assert.equal(parseAngleFromName('Balancer Skort - White Side 2'), 'side_2');
  assert.equal(parseAngleFromName('Adventure Backpack.png'), 'hero');
});
