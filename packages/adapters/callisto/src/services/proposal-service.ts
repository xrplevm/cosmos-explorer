import {
  type IProposalService,
  type ProposalDetail,
  type ProposalEligibleVoter,
  type ProposalSummary,
  type ProposalVote,
  type ProposalDeposit,
  type GovParams,
  type ProposalFilter,
} from '@cosmos-explorer/core';
import { isAppError, type Fetcher, type CosmosRpcClient, type RpcClient } from '@cosmos-explorer/utils';

import { mapProposalDetail, mapActiveProposals, mapProposals, mapProposalVotes, mapProposalEligibleVoters, toUtcTimestamp } from '../mappers';
import { ACTIVE_PROPOSALS_QUERY, ACTIVE_PROPOSALS_DATA_QUERY, PROPOSAL_DETAILS_QUERY, PROPOSAL_DEPOSITS_QUERY, PROPOSAL_ELIGIBLE_VOTERS_QUERY, PROPOSALS_QUERY, PROPOSAL_VOTES_QUERY, PROPOSAL_VOTES_FILTERED_QUERY } from '../queries';
import type { ActiveProposalsResponse, ActiveProposalsDataResponse, ProposalDetailsResponse, ProposalDepositsResponse, ProposalEligibleVotersResponse, ProposalVotesResponse, ProposalsResponse } from '../types';
import { withResolvedAvatars } from './avatars';

const FALLBACK_GOV_PARAMS: GovParams = {
  quorum: 66.7,
  threshold: 66.7,
  vetoThreshold: 33.4,
  expeditedThreshold: 80,
};

interface ProposalWhere {
  proposer_address?: { _in: string[] };
}

function toProposalWhere(filter?: ProposalFilter): ProposalWhere {
  return filter?.proposers ? { proposer_address: { _in: filter.proposers } } : {};
}

export class CallistoProposalService implements IProposalService {
  constructor(
    private readonly fetcher: Fetcher,
    private readonly stakingDenom = 'poa',
    private readonly cosmosRpc?: CosmosRpcClient,
    private readonly cometRpc?: RpcClient,
  ) {}

  async getProposals(
    params?: { limit?: number; offset?: number } & ProposalFilter
  ): Promise<ProposalSummary[]> {
    const response = await this.fetcher.graphql<
      ProposalsResponse,
      { limit: number; offset: number; where: ProposalWhere }
    >({
      query: PROPOSALS_QUERY,
      variables: {
        limit: params?.limit ?? 20,
        offset: params?.offset ?? 0,
        where: toProposalWhere(params),
      },
      operationName: 'Proposals',
    });

    return mapProposals(response);
  }

  async getActiveProposals(limit = 5, filter?: ProposalFilter): Promise<ProposalDetail[]> {
    const response = await this.fetcher.graphql<
      ActiveProposalsResponse,
      { limit: number; where: ProposalWhere }
    >({
      query: ACTIVE_PROPOSALS_QUERY,
      variables: { limit, where: toProposalWhere(filter) },
      operationName: 'ActiveProposals',
    });

    const proposalIds = response.proposal.map((p) => p.proposalId);
    if (proposalIds.length === 0) return [];

    const dataResponse = await this.fetcher.graphql<
      ActiveProposalsDataResponse,
      { proposalIds: number[] }
    >({
      query: ACTIVE_PROPOSALS_DATA_QUERY,
      variables: { proposalIds },
      operationName: 'ActiveProposalsData',
    });

    const tallyByProposalId = new Map(
      dataResponse.proposal_tally_result.map((t) => [
        t.proposalId,
        {
          height: t.height,
          yes: String(t.yes ?? "0"),
          no: String(t.no ?? "0"),
          abstain: String(t.abstain ?? "0"),
          noWithVeto: String(t.noWithVeto ?? "0"),
        },
      ])
    );

    const pools = new Map(dataResponse.proposal_staking_pool_snapshot.map((row) => [row.proposalId, row]));
    const proposals = mapActiveProposals(response, tallyByProposalId);
    await Promise.all(proposals.map((proposal) =>
      this.loadVotingPower(proposal, tallyByProposalId.get(proposal.id)?.height, pools.get(proposal.id))
    ));
    return proposals;
  }

  async getProposalById(id: number): Promise<ProposalDetail | null> {
    const response = await this.fetcher.graphql<
      ProposalDetailsResponse,
      { proposalId: number }
    >({
      query: PROPOSAL_DETAILS_QUERY,
      variables: { proposalId: id },
      operationName: 'ProposalDetails',
    });

    const proposal = mapProposalDetail(response);
    if (proposal) await this.loadVotingPower(proposal, response.proposalTallyResult[0]?.height, response.stakingPool[0]);
    return proposal;
  }

  private async loadVotingPower(
    { id, tally, status, votingEndTime }: ProposalDetail,
    height: number | string | undefined,
    snapshot: ProposalDetailsResponse['stakingPool'][number] | undefined,
  ) {
    const block = Number(height);
    if (!tally || !Number.isSafeInteger(block) || block <= 0) return;

    try {
      let poolHeight = block;
      if (status !== 'voting') {
        if (!this.cometRpc || !votingEndTime) return;
        // The latest active_proposal event is the final close, even after an expedited vote was extended.
        const query = new URLSearchParams({
          query: `"active_proposal.proposal_id=${id}"`, order_by: '"desc"', per_page: '1',
        });
        const response = await this.cometRpc.get<{
          result?: { blocks: { block: { header: { height: string; time: string } } }[] };
        }>(`/block_search?${query.toString()}`);
        const header = response.result?.blocks?.[0]?.block.header;
        const closeHeight = Number(header?.height);
        if (!header || !Number.isSafeInteger(closeHeight) || closeHeight <= 1 ||
            !(Date.parse(header.time) >= Date.parse(votingEndTime))) return;
        // Legacy rows may contain the last live tally or a final tally replayed at the tip.
        poolHeight = Math.min(block, closeHeight - 1);
      }

      if (snapshot?.bondedTokens != null && Number(snapshot.height) === poolHeight) {
        tally.bondedTokens = { amount: String(snapshot.bondedTokens), denom: this.stakingDenom };
        return;
      }
      if (!this.cosmosRpc) return;
      const { pool } = await this.cosmosRpc.getStakingPool(poolHeight);
      const amount = pool?.bonded_tokens;
      if (amount && /^\d+$/.test(amount)) {
        tally.bondedTokens = { amount, denom: this.stakingDenom };
      }
    } catch (error) {
      // A pruned or unavailable height leaves participation unknown, not zero.
      if (!isAppError(error)) throw error;
    }
  }

  async getProposalDeposits(proposalId: number): Promise<ProposalDeposit[]> {
    const response = await this.fetcher.graphql<
      ProposalDepositsResponse,
      { proposalId: number }
    >({
      query: PROPOSAL_DEPOSITS_QUERY,
      variables: { proposalId },
      operationName: 'ProposalDeposits',
    });

    return response.proposal_deposit.map((d) => ({
      depositorAddress: d.depositor_address,
      amount: d.amount ?? [],
      timestamp: toUtcTimestamp(d.timestamp),
    }));
  }

  async getProposalVotes(
    proposalId: number,
    params?: { limit?: number; offset?: number; option?: string | null }
  ): Promise<ProposalVote[]> {
    const optionMap: Record<string, string> = {
      yes: 'VOTE_OPTION_YES',
      no: 'VOTE_OPTION_NO',
      abstain: 'VOTE_OPTION_ABSTAIN',
      noWithVeto: 'VOTE_OPTION_NO_WITH_VETO',
    };

    const hasuraOption = params?.option ? (optionMap[params.option] ?? null) : null;

    if (hasuraOption) {
      const response = await this.fetcher.graphql<
        ProposalVotesResponse,
        { proposalId: number; limit: number; offset: number; option: string }
      >({
        query: PROPOSAL_VOTES_FILTERED_QUERY,
        variables: {
          proposalId,
          limit: params?.limit ?? 25,
          offset: params?.offset ?? 0,
          option: hasuraOption,
        },
        operationName: 'ProposalVotesFiltered',
      });
      return mapProposalVotes(response);
    }

    const response = await this.fetcher.graphql<
      ProposalVotesResponse,
      { proposalId: number; limit: number; offset: number }
    >({
      query: PROPOSAL_VOTES_QUERY,
      variables: {
        proposalId,
        limit: params?.limit ?? 25,
        offset: params?.offset ?? 0,
      },
      operationName: 'ProposalVotes',
    });

    return mapProposalVotes(response);
  }

  async getProposalEligibleVoters(proposalId: number): Promise<ProposalEligibleVoter[]> {
    const response = await this.fetcher.graphql<
      ProposalEligibleVotersResponse,
      { proposalId: number }
    >({
      query: PROPOSAL_ELIGIBLE_VOTERS_QUERY,
      variables: { proposalId },
      operationName: 'ProposalEligibleVoters',
    });

    return withResolvedAvatars(mapProposalEligibleVoters(response));
  }

  async getGovParams(): Promise<GovParams | null> {
    if (!this.cosmosRpc) return null;

    try {
      const data = await this.cosmosRpc.getGovParams();

      const params = data?.params;
      if (!params) return FALLBACK_GOV_PARAMS;

      return {
        quorum: parseFloat(params.quorum ?? '0') * 100,
        threshold: parseFloat(params.threshold ?? '0') * 100,
        vetoThreshold: parseFloat(params.veto_threshold ?? '0') * 100,
        expeditedThreshold: parseFloat(params.expedited_threshold ?? '0') * 100,
      };
    } catch {
      return FALLBACK_GOV_PARAMS;
    }
  }
}
