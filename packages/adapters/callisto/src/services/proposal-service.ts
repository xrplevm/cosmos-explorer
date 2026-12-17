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
import { type Fetcher, type CosmosRpcClient } from '@cosmos-explorer/utils';

import { mapProposalDetail, mapActiveProposals, mapProposals, mapProposalVotes, mapProposalEligibleVoters, toUtcTimestamp } from '../mappers';
import { ACTIVE_PROPOSALS_QUERY, ACTIVE_PROPOSALS_DATA_QUERY, PROPOSAL_DETAILS_QUERY, PROPOSAL_DEPOSITS_QUERY, PROPOSAL_ELIGIBLE_VOTERS_QUERY, PROPOSAL_EXPEDITED_QUERY, PROPOSALS_QUERY, PROPOSAL_VOTES_QUERY, PROPOSAL_VOTES_FILTERED_QUERY } from '../queries';
import type { ActiveProposalsResponse, ActiveProposalsDataResponse, ProposalDetailsResponse, ProposalDepositsResponse, ProposalEligibleVotersResponse, ProposalExpeditedResponse, ProposalVotesResponse, ProposalsResponse } from '../types';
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
          yes: String(t.yes ?? "0"),
          no: String(t.no ?? "0"),
          abstain: String(t.abstain ?? "0"),
          noWithVeto: String(t.noWithVeto ?? "0"),
        },
      ])
    );

    const bondedByProposalId = new Map<number, string>(
      dataResponse.proposal_staking_pool_snapshot.map((s) => [
        s.proposalId,
        String(s.bondedTokens ?? "0"),
      ])
    );

    return mapActiveProposals(response, this.stakingDenom, tallyByProposalId, bondedByProposalId);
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

    return mapProposalDetail(response, this.stakingDenom);
  }

  // Its own query, so the proposal pages keep working against an indexer
  // that does not store the column yet.
  async getProposalExpedited(id: number): Promise<boolean> {
    const response = await this.fetcher.graphql<ProposalExpeditedResponse, { proposalId: number }>({
      query: PROPOSAL_EXPEDITED_QUERY,
      variables: { proposalId: id },
      operationName: 'ProposalExpedited',
    });

    return response.proposal[0]?.expedited ?? false;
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
