import assert from 'node:assert/strict';
import { test } from 'node:test';

import { createCosmosRpcClient } from '../src/cosmos-rpc';
import { isNotFoundError, isUpstreamError } from '../src/errors';

function client(fetchImpl: typeof fetch) {
  return createCosmosRpcClient({ baseUrl: 'https://node.example', fetchImpl, maxRetries: 1, retryBaseMs: 0 });
}

function pool(height: string | null) {
  return Response.json(
    { pool: { bonded_tokens: height ?? '100', not_bonded_tokens: '0' } },
    { headers: height ? { 'grpc-metadata-x-cosmos-block-height': height } : {} },
  );
}

for (const failure of [429, 503, 'network']) {
  void test(`historical staking pool retries ${failure} at the requested height`, async () => {
    const heights: (string | null)[] = [];
    const rpc = client((_, init) => {
      heights.push(new Headers(init?.headers).get('x-cosmos-block-height'));
      if (heights.length === 1) {
        if (typeof failure === 'string') throw new TypeError('fetch failed');
        return Promise.resolve(new Response(null, { status: failure }));
      }
      return Promise.resolve(pool('42'));
    });

    const result = await rpc.getStakingPool(42);
    assert.equal(result.pool.bonded_tokens, '42');
    assert.deepEqual(heights, ['42', '42']);
  });
}

void test('concurrent reads share a bounded retry budget only at the same height', async () => {
  const heights: (string | null)[] = [];
  const rpc = client((_, init) => {
    const height = new Headers(init?.headers).get('x-cosmos-block-height');
    heights.push(height);
    return Promise.resolve(height === '42' ? new Response(null, { status: 503 }) : pool(height));
  });

  const [, , other, latest] = await Promise.all([
    assert.rejects(rpc.getStakingPool(42), isUpstreamError),
    assert.rejects(rpc.getStakingPool(42), isUpstreamError),
    rpc.getStakingPool(43),
    rpc.getStakingPool(),
  ]);
  assert.equal(other.pool.bonded_tokens, '43');
  assert.equal(latest.pool.bonded_tokens, '100');
  assert.deepEqual(heights.sort(), ['42', '42', '43', null]);
});

for (const status of [404, 501]) {
  void test(`historical staking pool maps HTTP ${status} to not found without retrying`, async () => {
    let attempts = 0;
    const rpc = client(() => Promise.resolve(++attempts === 1 ? new Response('pruned', { status }) : pool('42')));
    await assert.rejects(rpc.getStakingPool(42), isNotFoundError);
    assert.equal(attempts, 1);
  });
}

for (const [reason, response] of [
  ['missing height', pool(null)],
  ['wrong height', pool('43')],
  ['conflicting height', Response.json({}, { headers: {
    'x-cosmos-block-height': '43', 'grpc-metadata-x-cosmos-block-height': '42',
  } })],
  ['bad request', new Response('invalid height', { status: 400 })],
  ['pruned height', Response.json({ code: 2, message: 'failed to load state at height 42; version does not exist' }, { status: 500 })],
  ['unavailable height', new Response('height 42 is not available, lowest height is 100', { status: 503 })],
] as const) {
  void test(`historical staking pool rejects ${reason} without retrying`, async () => {
    let attempts = 0;
    const rpc = client(() => Promise.resolve(++attempts === 1 ? response : pool('42')));
    await assert.rejects(rpc.getStakingPool(42), isUpstreamError);
    assert.equal(attempts, 1);
  });
}
