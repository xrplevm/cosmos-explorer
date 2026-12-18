import assert from 'node:assert/strict';
import { test } from 'node:test';
import { createCosmosRpcClient, createFetcher } from '@cosmos-explorer/utils';
import { CallistoProposalService } from '../src/services/proposal-service';

function service(status: string, poolHeight: number | null, height = '10') {
  const proposal = [{ proposalId: 7, status, height }];
  const tally = [{ proposalId: 7, height: '42', yes: '300' }];
  const pool = poolHeight == null ? [] : [{ proposalId: 7, height: poolHeight, bondedTokens: '500' }];
  const fetcher = createFetcher({
    baseUrl: 'https://graphql.example',
    fetchImpl: () => Promise.resolve(Response.json({ data: {
      proposal,
      proposal_tally_result: tally,
      proposal_staking_pool_snapshot: pool,
      proposalTallyResult: tally,
      stakingPool: pool,
    } })),
  });
  const requests: string[] = [];
  const rpc = createCosmosRpcClient({
    baseUrl: 'https://rest.example',
    fetchImpl: (_, init) => {
      const height = new Headers(init?.headers).get('x-cosmos-block-height');
      assert.ok(height);
      requests.push(height);
      return Promise.resolve(Response.json({ pool: { bonded_tokens: '400' } }, { headers: { 'x-cosmos-block-height': height } }));
    },
  });
  return { proposals: new CallistoProposalService(fetcher, 'poa', rpc), requests };
}

for (const [poolHeight, expected] of [[41, '400'], [42, '500'], [43, '400']] as const) {
  void test(`live tally at 42 with pool at ${poolHeight}`, async () => {
    const { proposals, requests } = service('PROPOSAL_STATUS_VOTING_PERIOD', poolHeight);
    const detail = await proposals.getProposalById(7);
    const [active] = await proposals.getActiveProposals();
    assert.equal(detail?.tally?.bondedTokens?.amount, expected);
    assert.deepEqual(active.tally, detail?.tally);
    assert.deepEqual(requests, poolHeight === 42 ? [] : ['42', '42']);
  });
}

for (const pool of [41, 42, null]) {
  void test(`indexed close at 42 with pool at ${pool ?? 'unknown height'}`, async () => {
    const { proposals, requests } = service('PROPOSAL_STATUS_PASSED', pool, '42');
    const detail = await proposals.getProposalById(7);
    assert.equal(detail?.tally?.yes, '300');
    assert.equal(detail?.tally?.bondedTokens?.amount, pool === 41 ? '500' : '400');
    assert.deepEqual(requests, pool === 41 ? [] : ['41']);
  });
}

for (const [status, height] of [['REJECTED', '45'], ['FAILED', '30']] as const) {
  void test(`${status} proposal closed at ${height} hides a tally at 42`, async () => {
    const { proposals, requests } = service(`PROPOSAL_STATUS_${status}`, 42, height);
    const detail = await proposals.getProposalById(7);
    assert.equal(detail?.tally, null);
    assert.deepEqual(requests, []);
  });
}
