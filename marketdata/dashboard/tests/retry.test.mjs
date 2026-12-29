// Deterministic tests for selective query retry (2026-12-29): the
// dashboard previously used retry:false, so one transient provider EOF
// emptied lists for the whole session; only server-declared retryable
// errors and fetch TypeErrors may retry, at most twice.
import test from 'node:test';
import assert from 'node:assert/strict';
import { ApiError, shouldRetryQuery } from '../src/api.ts';

test('server-declared retryable errors retry at most twice', () => {
  const e = new ApiError('PROVIDER_DOWN', 'EOF', undefined, true);
  assert.equal(shouldRetryQuery(0, e), true);
  assert.equal(shouldRetryQuery(1, e), true);
  assert.equal(shouldRetryQuery(2, e), false);
});

test('non-retryable API errors never retry', () => {
  assert.equal(shouldRetryQuery(0, new ApiError('NOT_FOUND', 'nope')), false);
  assert.equal(shouldRetryQuery(0, new ApiError('INVALID_INPUT', 'bad', 'range', false)), false);
});

test('fetch TypeError (server unreachable) retries within the bound', () => {
  assert.equal(shouldRetryQuery(0, new TypeError('Failed to fetch')), true);
  assert.equal(shouldRetryQuery(2, new TypeError('Failed to fetch')), false);
});

test('unrelated errors never retry', () => {
  assert.equal(shouldRetryQuery(0, new Error('boom')), false);
  assert.equal(shouldRetryQuery(0, 'boom'), false);
});
