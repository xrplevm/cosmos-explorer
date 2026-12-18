import { type RpcClient, type RpcClientOptions, type RpcGetPolicy, createRpcClient } from './rpc-client';

// ─── Cosmos REST response types ──────────────────────────────────────────────

export interface CosmosGovParams {
  params: {
    quorum: string;
    threshold: string;
    veto_threshold: string;
    expedited_threshold: string;
    expedited_voting_period: string;
    min_deposit: { denom: string; amount: string }[];
    max_deposit_period: string;
    voting_period: string;
  };
}

export interface CosmosGovVote {
  proposal_id: string;
  voter: string;
  options: { option: string; weight: string }[];
  metadata: string;
}

export interface CosmosGovVotesResponse {
  votes: CosmosGovVote[];
  pagination: {
    next_key: string | null;
    total: string;
  };
}

export interface CosmosNodeInfoResponse {
  application_version?: {
    name?: string;
    /** The binary's version, without a leading `v` (e.g. `11.5.0`). */
    version?: string;
  };
}

export interface CosmosStakingPool {
  pool: {
    bonded_tokens: string;
    not_bonded_tokens: string;
  };
}

export interface CosmosStakingParams {
  params: {
    unbonding_time: string;
    max_validators: number;
    max_entries: number;
    historical_entries: number;
    bond_denom: string;
    min_commission_rate: string;
  };
}

export interface CosmosUpgradePlan {
  name: string;
  height: string;
  info: string;
}

export interface CosmosCurrentPlanResponse {
  plan: CosmosUpgradePlan | null;
}

/** `x/fastupgrade` params (XRPL EVM node v12+). JSON omits false booleans. */
export interface XrplEvmFastUpgradeParamsResponse {
  params: {
    enabled?: boolean;
    timelock_blocks?: string;
    postpone_blocks?: string;
    proposers?: string[];
    poll_interval_blocks?: string;
    allow_prereleases?: boolean;
  };
}

export interface XrplEvmFastUpgradeTimerResponse {
  timer?: { proposal_id: string; upgrade_height: string } | null;
}

const HEIGHT_HEADER = 'x-cosmos-block-height';
// Cosmos can return a gRPC error for pruned state as HTTP 500.
const PRUNED_STATE = /prun(?:ed|ing)|version does not exist|failed to load state at height|lowest height is/i;

function atHeight(height: number): RpcGetPolicy {
  const requested = String(height);
  return {
    headers: { [HEIGHT_HEADER]: requested },
    validateResponse(headers) {
      const served = headers.get(HEIGHT_HEADER) ?? headers.get('grpc-metadata-x-cosmos-block-height');
      return served === requested ? undefined : `Node did not confirm block height ${requested}`;
    },
    isPermanentError: (text) => PRUNED_STATE.test(text),
  };
}

// ─── CosmosRpcClient ─────────────────────────────────────────────────────────

export class CosmosRpcClient {
  private readonly client: RpcClient;

  constructor(options: RpcClientOptions) {
    this.client = createRpcClient(options);
  }

  // ── Gov module ───────────────────────────────────────────────────────────

  async getGovParams(): Promise<CosmosGovParams> {
    return this.client.get<CosmosGovParams>('/cosmos/gov/v1/params/tallying');
  }

  async getProposalVotes(
    proposalId: number,
    params?: { paginationKey?: string; limit?: number; option?: string },
  ): Promise<CosmosGovVotesResponse> {
    const query = new URLSearchParams();
    if (params?.limit) query.set('pagination.limit', String(params.limit));
    if (params?.paginationKey) query.set('pagination.key', params.paginationKey);
    if (params?.option) query.set('option', params.option);
    query.set('pagination.count_total', 'true');
    const qs = query.toString();
    return this.client.get<CosmosGovVotesResponse>(
      `/cosmos/gov/v1/proposals/${proposalId}/votes${qs ? `?${qs}` : ''}`,
    );
  }

  /** Fetches all votes using cursor-based pagination (no offset penalty). */
  async getAllProposalVotes(
    proposalId: number,
    option?: string,
  ): Promise<{ votes: CosmosGovVote[]; total: number }> {
    const all: CosmosGovVote[] = [];
    let nextKey: string | null = null;
    let total = 0;

    do {
      const response = await this.getProposalVotes(proposalId, {
        limit: 500,
        paginationKey: nextKey ?? undefined,
        option,
      });
      all.push(...response.votes);
      nextKey = response.pagination.next_key;
      if (response.pagination.total !== '0') {
        total = parseInt(response.pagination.total, 10);
      }
    } while (nextKey);

    return { votes: all, total: total || all.length };
  }

  // ── Upgrade module ───────────────────────────────────────────────────────

  async getCurrentUpgradePlan(): Promise<CosmosCurrentPlanResponse> {
    return this.client.get<CosmosCurrentPlanResponse>('/cosmos/upgrade/v1beta1/current_plan');
  }

  // ── Node info ──────────────────────────────────────────────────────────

  async getNodeInfo(): Promise<CosmosNodeInfoResponse> {
    return this.client.get<CosmosNodeInfoResponse>('/cosmos/base/tendermint/v1beta1/node_info');
  }

  // ── XRPL EVM fastupgrade module (node v12+) ──────────────────────────────

  async getFastUpgradeParams(): Promise<XrplEvmFastUpgradeParamsResponse> {
    return this.client.get<XrplEvmFastUpgradeParamsResponse>('/xrplevm/fastupgrade/params');
  }

  async getFastUpgradeTimer(): Promise<XrplEvmFastUpgradeTimerResponse> {
    return this.client.get<XrplEvmFastUpgradeTimerResponse>('/xrplevm/fastupgrade/timer');
  }

  // ── Staking module ───────────────────────────────────────────────────────

  async getStakingPool(height?: number): Promise<CosmosStakingPool> {
    return this.client.get<CosmosStakingPool>(
      '/cosmos/staking/v1beta1/pool',
      height != null ? atHeight(height) : undefined,
    );
  }

  async getStakingParams(): Promise<CosmosStakingParams> {
    return this.client.get<CosmosStakingParams>('/cosmos/staking/v1beta1/params');
  }

}

export function createCosmosRpcClient(options: RpcClientOptions): CosmosRpcClient {
  return new CosmosRpcClient(options);
}
