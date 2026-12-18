import assert from 'node:assert/strict';
import { test } from 'node:test';
import { createCosmosRpcClient, createFetcher, createRpcClient } from '@cosmos-explorer/utils';
import { CallistoProposalService } from '../src/services/proposal-service';

const end = '2026-01-01T00:00:10';

function service(status: string, poolHeight: number, closeHeight?: number) {
  const proposal = [{ proposalId: 7, status, votingEndTime: end }];
  const tally = [{ proposalId: 7, height: '42', yes: '300' }];
  const pool = [{ proposalId: 7, height: poolHeight, bondedTokens: '500' }];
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
  const comet = createRpcClient({
    baseUrl: 'https://rpc.example',
    fetchImpl: (url) => {
      const params = new URL(url instanceof Request ? url.url : url).searchParams;
      assert.equal(params.get('query'), '"active_proposal.proposal_id=7"');
      assert.equal(params.get('order_by'), '"desc"');
      const blocks = closeHeight ? [{ block: { header: { height: String(closeHeight), time: end + 'Z' } } }] : [];
      return Promise.resolve(Response.json({ result: { blocks } }));
    },
  });
  return { proposals: new CallistoProposalService(fetcher, 'poa', rpc, comet), requests };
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

for (const [name, closeHeight, pool, expected, requested] of [
  ['closing block', 42, 42, '400', ['41']],
  ['indexed pre-close pool', 42, 41, '500', []],
  ['last vote before close', 45, 41, '400', ['42']],
  ['legacy replay at the tip', 30, 42, '400', ['29']],
  ['unknown closing block', undefined, 42, undefined, []],
] as const) {
  void test(`closed proposal: ${name}`, async () => {
    const { proposals, requests } = service('PROPOSAL_STATUS_PASSED', pool, closeHeight);
    const detail = await proposals.getProposalById(7);
    assert.equal(detail?.tally?.yes, '300');
    assert.equal(detail?.tally?.bondedTokens?.amount, expected);
    assert.deepEqual(requests, requested);
  });
}
