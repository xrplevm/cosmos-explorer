import type {
  FastUpgradeEvent,
  FastUpgradeEventType,
  FastUpgradeParams,
  FastUpgradeTimer,
  IFastUpgradeService,
  ScheduledUpgradePlan,
} from '@cosmos-explorer/core';
import { isNotFoundError, type CosmosRpcClient, type Fetcher } from '@cosmos-explorer/utils';

import { FAST_UPGRADE_EVENTS_QUERY } from '../queries';
import type { FastUpgradeEventsResponse } from '../types';

/** The chain's event type of each event, as Callisto stores it. */
const CHAIN_EVENT_TYPE: Record<FastUpgradeEventType, string> = {
  started: 'fastupgrade_started',
  postponed: 'fastupgrade_postponed',
  dropped: 'fastupgrade_dropped',
  earlyClose: 'fastupgrade_early_close',
};
const EVENT_TYPE_BY_CHAIN_TYPE = new Map(
  (Object.keys(CHAIN_EVENT_TYPE) as FastUpgradeEventType[]).map((type) => [
    CHAIN_EVENT_TYPE[type],
    type,
  ]),
);

function toInt(value: string | undefined): number | null {
  const parsed = Number(value);
  return Number.isSafeInteger(parsed) ? parsed : null;
}

/**
 * Reads the live x/fastupgrade and x/upgrade state from the chain's REST
 * endpoint, and the events x/fastupgrade emitted from Callisto. The live
 * state is not indexed: the fast path rewrites the plan height at H-1, so the
 * height Callisto stores from the proposal message is stale.
 */
export class CallistoFastUpgradeService implements IFastUpgradeService {
  constructor(
    private readonly fetcher: Fetcher,
    private readonly cosmosRpc?: CosmosRpcClient,
  ) {}

  async getEvents(proposalIds: number[], type?: FastUpgradeEventType): Promise<FastUpgradeEvent[]> {
    if (proposalIds.length === 0) return [];
    const where = {
      proposal_id: { _in: proposalIds },
      ...(type != null && { type: { _eq: CHAIN_EVENT_TYPE[type] } }),
    };
    // Newest first, so the row limit of the API cuts the oldest events.
    const response = await this.fetcher.graphql<FastUpgradeEventsResponse, { where: typeof where }>({
      query: FAST_UPGRADE_EVENTS_QUERY,
      variables: { where },
      operationName: 'FastUpgradeEvents',
    });
    const events: FastUpgradeEvent[] = [];
    for (const row of response.fast_upgrade_event) {
      const eventType = EVENT_TYPE_BY_CHAIN_TYPE.get(row.type);
      if (eventType == null) continue;
      events.push({
        proposalId: row.proposalId,
        type: eventType,
        height: Number(row.height),
        upgradeHeight: Number(row.upgradeHeight),
        reason: row.reason === '' ? null : row.reason,
      });
    }
    return events.reverse();
  }

  async getParams(): Promise<FastUpgradeParams | null> {
    if (!this.cosmosRpc) return null;
    // Both in parallel, but only a missing params route means "no module":
    // networks before node v12 do not serve it. A node_info failure is an
    // error, raised once params are known to exist.
    const [paramsResult, nodeInfoResult] = await Promise.allSettled([
      this.cosmosRpc.getFastUpgradeParams(),
      this.cosmosRpc.getNodeInfo(),
    ]);
    if (paramsResult.status === 'rejected') {
      if (isNotFoundError(paramsResult.reason)) return null;
      throw paramsResult.reason;
    }
    if (nodeInfoResult.status === 'rejected') throw nodeInfoResult.reason;
    const { params } = paramsResult.value;
    const version = nodeInfoResult.value.application_version?.version;
    return {
      enabled: params.enabled === true,
      timelockBlocks: toInt(params.timelock_blocks) ?? 0,
      postponeBlocks: toInt(params.postpone_blocks) ?? 0,
      proposers: (params.proposers ?? []).map((address) => address.toLowerCase()),
      allowPrereleases: params.allow_prereleases === true,
      baseVersion: version ? `v${version.replace(/^v/, '')}` : null,
    };
  }

  async getTimer(): Promise<FastUpgradeTimer | null> {
    if (!this.cosmosRpc) return null;
    try {
      const { timer } = await this.cosmosRpc.getFastUpgradeTimer();
      if (timer == null) return null;
      const proposalId = toInt(timer.proposal_id);
      const upgradeHeight = toInt(timer.upgrade_height);
      if (proposalId == null || upgradeHeight == null) return null;
      return { proposalId, upgradeHeight };
    } catch (error) {
      if (isNotFoundError(error)) return null;
      throw error;
    }
  }

  async getCurrentPlan(): Promise<ScheduledUpgradePlan | null> {
    if (!this.cosmosRpc) return null;
    const { plan } = await this.cosmosRpc.getCurrentUpgradePlan();
    if (plan == null) return null;
    const height = toInt(plan.height);
    if (height == null || height <= 0) return null;
    return { name: plan.name, height };
  }
}
