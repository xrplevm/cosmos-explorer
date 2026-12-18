import type { ProposalStatus } from './proposal';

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
  /**
   * The version an eligible plan must upgrade: same major, later version. The
   * chain compares with its last completed upgrade, which no REST route
   * serves, so this is the version the node reports it runs (`v` + its
   * `application_version`). `null` when it cannot be read or parsed.
   */
  baseVersion: string | null;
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

export type FastUpgradeEventType = 'started' | 'postponed' | 'dropped' | 'earlyClose';

/** One step x/fastupgrade took on a proposal, as the indexer stored it. */
export interface FastUpgradeEvent {
  proposalId: number;
  /**
   * `started`: the tally passed and the timelock began.
   * `postponed`: the final check moved to a later height.
   * `dropped`: the timer ended without closing the vote.
   * `earlyClose`: the vote closed early. Governance can still fail to schedule the upgrade.
   */
  type: FastUpgradeEventType;
  /** Block the chain emitted the event in. */
  height: number;
  /** The upgrade height of the timer at this event. */
  upgradeHeight: number;
  /** Why the chain dropped the timer; `null` for any other event. */
  reason: string | null;
}

export interface IFastUpgradeService {
  /** `null` when the network does not run the module (before v12). */
  getParams(): Promise<FastUpgradeParams | null>;
  /** `null` when no timer is running or the network does not run the module. */
  getTimer(): Promise<FastUpgradeTimer | null>;
  /** The plan x/upgrade will run next, or `null` when none is scheduled. */
  getCurrentPlan(): Promise<ScheduledUpgradePlan | null>;
  /**
   * The indexed events of the given proposals, oldest first, optionally of
   * one type only. Stays complete for closed proposals.
   */
  getEvents(proposalIds: number[], type?: FastUpgradeEventType): Promise<FastUpgradeEvent[]>;
}

const MSG_SOFTWARE_UPGRADE = '/cosmos.upgrade.v1beta1.MsgSoftwareUpgrade';
const ZERO_TIME = '0001-01-01T00:00:00Z';

const NUM = '(0|[1-9]\\d*)';
const PRERELEASE_ID = '(?:0|[1-9]\\d*|\\d*[A-Za-z-][0-9A-Za-z-]*)';
const VERSION_RE = new RegExp(
  `^v${NUM}\\.${NUM}\\.${NUM}(?:-(${PRERELEASE_ID}(?:\\.${PRERELEASE_ID})*))?$`,
);

export interface FastUpgradeVersion {
  major: number;
  minor: number;
  patch: number;
  /** The text after the first `-`, empty for a final release. */
  prerelease: string;
}

/**
 * Mirrors `ParseVersion` in x/fastupgrade: strict vMAJOR.MINOR.PATCH, plus a
 * `-<prerelease>` tag only when `allowPrereleases` is set.
 */
export function parseFastUpgradeVersion(
  name: string,
  allowPrereleases: boolean,
): FastUpgradeVersion | null {
  const match = VERSION_RE.exec(name);
  if (match == null) return null;
  // An optional group that did not match is undefined at runtime.
  const prerelease = (match[4] as string | undefined) ?? '';
  if (prerelease !== '' && !allowPrereleases) return null;
  const [major, minor, patch] = [match[1], match[2], match[3]].map(Number);
  if (![major, minor, patch].every(Number.isSafeInteger)) return null;
  return { major, minor, patch, prerelease };
}

export function isFastUpgradePlanName(name: string, allowPrereleases: boolean): boolean {
  return parseFastUpgradeVersion(name, allowPrereleases) != null;
}

function compareIdentifier(a: string, b: string): number {
  const aNum = /^\d+$/.test(a);
  const bNum = /^\d+$/.test(b);
  if (aNum && bNum) return a.length !== b.length ? a.length - b.length : a < b ? -1 : a > b ? 1 : 0;
  if (aNum) return -1;
  if (bNum) return 1;
  return a < b ? -1 : a > b ? 1 : 0;
}

function comparePrerelease(a: string, b: string): number {
  const as = a.split('.');
  const bs = b.split('.');
  for (let i = 0; i < as.length && i < bs.length; i++) {
    const c = compareIdentifier(as[i], bs[i]);
    if (c !== 0) return c;
  }
  return as.length - bs.length;
}

/**
 * Mirrors `Version.IsUpgradeOf` in x/fastupgrade: same major, and a later
 * version in semver order (a final release comes after its prereleases).
 */
export function isFastUpgradeOf(target: FastUpgradeVersion, base: FastUpgradeVersion): boolean {
  if (target.major !== base.major) return false;
  if (target.minor !== base.minor) return target.minor > base.minor;
  if (target.patch !== base.patch) return target.patch > base.patch;
  if (target.prerelease === '') return base.prerelease !== '';
  if (base.prerelease === '') return false;
  return comparePrerelease(target.prerelease, base.prerelease) > 0;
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
 * Whether a proposal can take the fast path, as far as the explorer can tell:
 * still in deposit or voting, an allowlisted proposer, one
 * `MsgSoftwareUpgrade`, and a plan that upgrades `params.baseVersion` within
 * the same major. Only an open proposal can take the fast path: a plan that
 * already ran can still compare newer than the running version (devnet runs
 * `v12.0.0-rc.2` after applying `v12.0.0`), and a closed proposal's pending
 * upgrade has its own countdown. The chain also checks the plan height and
 * that the plan name has not run.
 */
export function isFastUpgradeEligible(
  proposal: { proposer: string; status: ProposalStatus; content: unknown },
  params: FastUpgradeParams | null,
): boolean {
  if (proposal.status !== 'deposit' && proposal.status !== 'voting') return false;
  if (params?.enabled !== true || params.baseVersion == null) return false;
  if (!params.proposers.includes(proposal.proposer.toLowerCase())) return false;
  const plan = getSingleUpgradePlan(proposal.content);
  if (plan == null) return false;
  const target = parseFastUpgradeVersion(plan.name, params.allowPrereleases);
  // Chain history: the base is parsed with prereleases always allowed.
  const base = parseFastUpgradeVersion(params.baseVersion, true);
  return target != null && base != null && isFastUpgradeOf(target, base);
}

/**
 * The timelock the Immediate tag shows: `params.timelockBlocks` when the
 * proposal can take the fast path, `null` otherwise.
 */
export function getFastUpgradeTimelockBlocks(
  proposal: { proposer: string; status: ProposalStatus; content: unknown },
  params: FastUpgradeParams | null,
): number | null {
  return params != null && isFastUpgradeEligible(proposal, params) ? params.timelockBlocks : null;
}
