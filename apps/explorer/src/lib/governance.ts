import { getSingleUpgradePlan } from "@cosmos-explorer/core";
import type {
  FastUpgradeEvent,
  FastUpgradeEventType,
  FastUpgradeParams,
  ProposalSummary,
} from "@cosmos-explorer/core";
import type { ChainConfig } from "@cosmos-explorer/config";
import { getChainConfig } from "./config";
import { getCachedFastUpgradeParams, getServices } from "./services";

export type VerifiedProposer = NonNullable<ChainConfig["governance"]>["verifiedProposers"][number];

/** The accounts this network's config vouches for as proposal submitters. */
export function getVerifiedProposers(): VerifiedProposer[] {
  return getChainConfig().governance?.verifiedProposers ?? [];
}

/**
 * The fast-upgrade params, or `null` when they cannot be read. The tags and
 * countdowns they drive are extras, so a failure is logged and the page still
 * renders without them.
 */
export async function loadFastUpgradeParams(): Promise<FastUpgradeParams | null> {
  try {
    return await getCachedFastUpgradeParams();
  } catch (error) {
    // eslint-disable-next-line no-console -- server log: the page renders without this data
    console.error("Failed to load fastupgrade params", error);
    return null;
  }
}

/**
 * What x/fastupgrade did to the given proposals, oldest first, or nothing
 * when the indexer cannot be read (an indexer before the events were stored
 * does not serve them). Like the params, a failure is logged and the page
 * renders without the fast-upgrade history.
 */
export async function loadFastUpgradeEvents(
  proposalIds: number[],
  type?: FastUpgradeEventType,
): Promise<FastUpgradeEvent[]> {
  try {
    return await getServices().fastUpgradeService.getEvents(proposalIds, type);
  } catch (error) {
    // eslint-disable-next-line no-console -- server log: the page renders without this data
    console.error("Failed to load fastupgrade events", error);
    return [];
  }
}

/**
 * Whether the proposal is expedited, or `false` when the indexer cannot be
 * read (an indexer before the flag was stored does not serve it). A failure
 * is logged and the page renders the proposal as a regular one.
 */
export async function loadProposalExpedited(proposalId: number): Promise<boolean> {
  try {
    return await getServices().proposalService.getProposalExpedited(proposalId);
  } catch (error) {
    // eslint-disable-next-line no-console -- server log: the page renders without this data
    console.error(`Failed to load the expedited flag of proposal ${proposalId}`, error);
    return false;
  }
}

export interface UpgradeSchedule {
  /**
   * `timelock`: the fast path's timer is running; votes can still change
   * until the block before `upgradeHeight`.
   * `scheduled`: the proposal passed and x/upgrade will halt the chain at
   * `upgradeHeight`.
   */
  phase: "timelock" | "scheduled";
  upgradeHeight: number;
  latestHeight: number | null;
  /** Estimated from the average block time; `null` when it is unknown. */
  estimatedAt: string | null;
}

/**
 * When the upgrade a proposal carries is going to run, if it is pending.
 * Returns `null` for any other proposal, when the vote ends before the timer
 * can (so the voting countdown is the one that counts), and when the chain
 * cannot be read (the failure is logged).
 */
export async function getUpgradeSchedule(
  proposal: Pick<ProposalSummary, "id" | "status" | "content" | "votingEndTime">,
): Promise<UpgradeSchedule | null> {
  const plan = getSingleUpgradePlan(proposal.content);
  if (plan == null) return null;
  if (proposal.status !== "voting" && proposal.status !== "passed") return null;

  const { fastUpgradeService, chainStatsService } = getServices();
  try {
    let upgradeHeight: number | null = null;
    let phase: UpgradeSchedule["phase"] = "scheduled";

    if (proposal.status === "voting") {
      const timer = await fastUpgradeService.getTimer();
      if (timer?.proposalId === proposal.id) {
        upgradeHeight = timer.upgradeHeight;
        phase = "timelock";
      }
    } else {
      // The fast path rewrites the plan height, so trust x/upgrade's plan
      // over the height in the proposal message.
      const current = await fastUpgradeService.getCurrentPlan();
      if (current?.name === plan.name) upgradeHeight = current.height;
    }
    if (upgradeHeight == null) return null;

    const stats = await chainStatsService.getChainStats({ priceDenom: "" });
    const latest = stats.latestBlock;
    if (latest != null && latest.height >= upgradeHeight) return null;

    const estimateAt = (height: number): number | null =>
      latest != null && stats.averageBlockTime != null && latest.timestamp
        ? new Date(latest.timestamp).getTime() +
          (height - latest.height) * stats.averageBlockTime * 1000
        : null;
    const estimatedMs = estimateAt(upgradeHeight);
    const estimatedAt = estimatedMs != null ? new Date(estimatedMs).toISOString() : null;

    // x/fastupgrade drops the timer when the vote's own end comes before
    // H-1: gov's normal tally then decides, so show the voting deadline.
    if (phase === "timelock" && proposal.votingEndTime) {
      const lastVoteMs = estimateAt(upgradeHeight - 1);
      if (lastVoteMs != null && new Date(proposal.votingEndTime).getTime() < lastVoteMs) {
        return null;
      }
    }

    return { phase, upgradeHeight, latestHeight: latest?.height ?? null, estimatedAt };
  } catch (error) {
    // eslint-disable-next-line no-console -- server log: the page renders without this data
    console.error(`Failed to load the upgrade schedule of proposal ${proposal.id}`, error);
    return null;
  }
}
