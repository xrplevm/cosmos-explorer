/**
 * Domain contracts for the XRPL EVM `x/fastupgrade` module (node v12+), which
 * closes the vote on an eligible minor software upgrade early once gov's own
 * tally passes, and schedules the upgrade a fixed number of blocks later.
 */

export interface FastUpgradeParams {
  enabled: boolean;
  /** Blocks between the timer start and the upgrade height. */
  timelockBlocks: number;
  /** Blocks the upgrade height moves when another proposal ends at H-1. */
  postponeBlocks: number;
  /** Accounts whose proposals can use the fast path. */
  proposers: string[];
  allowPrereleases: boolean;
}

/** The running timelock of a fast-tracked proposal. At most one exists. */
export interface FastUpgradeTimer {
  proposalId: number;
  /** Height the chain halts for the upgrade at. The final check runs at H-1. */
  upgradeHeight: number;
}

/** The software upgrade x/upgrade has scheduled, if any. */
export interface ScheduledUpgradePlan {
  name: string;
  height: number;
}

export interface IFastUpgradeService {
  /** `null` when the network does not run the module (before v12). */
  getParams(): Promise<FastUpgradeParams | null>;
  /** `null` when no timer is running or the network does not run the module. */
  getTimer(): Promise<FastUpgradeTimer | null>;
  /** The plan x/upgrade will run next, or `null` when none is scheduled. */
  getCurrentPlan(): Promise<ScheduledUpgradePlan | null>;
}

const MSG_SOFTWARE_UPGRADE = '/cosmos.upgrade.v1beta1.MsgSoftwareUpgrade';
const ZERO_TIME = '0001-01-01T00:00:00Z';

const NUM = '(0|[1-9]\\d*)';
const PRERELEASE_ID = '(?:0|[1-9]\\d*|\\d*[A-Za-z-][0-9A-Za-z-]*)';
const RELEASE_RE = new RegExp(`^v${NUM}\\.${NUM}\\.${NUM}$`);
const PRERELEASE_RE = new RegExp(
  `^v${NUM}\\.${NUM}\\.${NUM}-${PRERELEASE_ID}(?:\\.${PRERELEASE_ID})*$`,
);

/** Mirrors `ParseVersion` in x/fastupgrade: strict vMAJOR.MINOR.PATCH. */
export function isFastUpgradePlanName(name: string, allowPrereleases: boolean): boolean {
  return RELEASE_RE.test(name) || (allowPrereleases && PRERELEASE_RE.test(name));
}

/**
 * Returns the upgrade plan of a proposal made of exactly one
 * `MsgSoftwareUpgrade`, the only shape x/fastupgrade accepts.
 */
export function getSingleUpgradePlan(content: unknown): ScheduledUpgradePlan | null {
  if (!Array.isArray(content) || content.length !== 1) return null;
  const msg = content[0] as {
    '@type'?: unknown;
    plan?: { name?: unknown; height?: unknown; time?: unknown; upgraded_client_state?: unknown };
  } | null;
  if (msg?.['@type'] !== MSG_SOFTWARE_UPGRADE || msg.plan == null) return null;
  const { name, height, time, upgraded_client_state: clientState } = msg.plan;
  if (typeof name !== 'string') return null;
  if (time != null && time !== ZERO_TIME) return null;
  if (clientState != null) return null;
  const parsedHeight = Number(height);
  if (!Number.isSafeInteger(parsedHeight) || parsedHeight <= 0) return null;
  return { name, height: parsedHeight };
}

/**
 * Whether a proposal can take the fast path, as far as the explorer can tell
 * from the proposal alone. The chain also requires the plan to be a later
 * release of the same major as the last completed upgrade; that is not checked
 * here.
 */
export function isFastUpgradeEligible(
  proposal: { proposer: string; content: unknown },
  params: FastUpgradeParams | null,
): boolean {
  if (params?.enabled !== true) return false;
  if (!params.proposers.includes(proposal.proposer.toLowerCase())) return false;
  const plan = getSingleUpgradePlan(proposal.content);
  return plan != null && isFastUpgradePlanName(plan.name, params.allowPrereleases);
}
