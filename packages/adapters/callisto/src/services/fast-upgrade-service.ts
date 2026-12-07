import type {
  FastUpgradeParams,
  FastUpgradeTimer,
  IFastUpgradeService,
  ScheduledUpgradePlan,
} from '@cosmos-explorer/core';
import { isNotFoundError, type CosmosRpcClient } from '@cosmos-explorer/utils';

function toInt(value: string | undefined): number | null {
  const parsed = Number(value);
  return Number.isSafeInteger(parsed) ? parsed : null;
}

/**
 * Reads x/fastupgrade and x/upgrade state from the chain's REST endpoint.
 * Callisto does not index either: the fast path rewrites the plan height at
 * H-1, so the height Callisto stores from the proposal message is stale.
 */
export class CallistoFastUpgradeService implements IFastUpgradeService {
  constructor(private readonly cosmosRpc?: CosmosRpcClient) {}

  async getParams(): Promise<FastUpgradeParams | null> {
    if (!this.cosmosRpc) return null;
    try {
      const [{ params }, nodeInfo] = await Promise.all([
        this.cosmosRpc.getFastUpgradeParams(),
        this.cosmosRpc.getNodeInfo(),
      ]);
      const version = nodeInfo.application_version?.version;
      return {
        enabled: params.enabled === true,
        timelockBlocks: toInt(params.timelock_blocks) ?? 0,
        postponeBlocks: toInt(params.postpone_blocks) ?? 0,
        proposers: (params.proposers ?? []).map((address) => address.toLowerCase()),
        allowPrereleases: params.allow_prereleases === true,
        baseVersion: version ? `v${version.replace(/^v/, '')}` : null,
      };
    } catch (error) {
      // Networks before node v12 do not serve the module's routes.
      if (isNotFoundError(error)) return null;
      throw error;
    }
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
