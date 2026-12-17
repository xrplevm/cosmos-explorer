import { IconAlertTriangle, IconBolt, IconRosetteDiscountCheckFilled } from "@tabler/icons-react";
import type { ProposalStatus } from "@cosmos-explorer/core";
import { describeEarlyClose } from "@/lib/fast-upgrade";
import type { VerifiedProposer } from "@/lib/governance";

/** Matches a proposal's proposer against the verified list. */
export function findVerifiedProposer(
  proposer: string,
  verifiedProposers: VerifiedProposer[],
): VerifiedProposer | null {
  const address = proposer.toLowerCase();
  return verifiedProposers.find((p) => p.address === address) ?? null;
}

/** A proposal eligible for the fast path or one whose vote it closed early. */
export function ImmediateBadge({
  timelockBlocks,
  upgradedHeight,
  status,
  size = "md",
}: {
  timelockBlocks: number | null;
  upgradedHeight?: number | null;
  status: ProposalStatus;
  size?: "sm" | "md";
}) {
  let title: string;
  if (upgradedHeight != null) {
    title = describeEarlyClose(status, upgradedHeight);
  } else if (timelockBlocks != null) {
    title = `Fast upgrade: once enough validators vote Yes, the upgrade runs ${timelockBlocks} blocks later instead of waiting for the end of the vote.`;
  } else {
    return null;
  }

  return (
    <span
      title={title}
      className={`inline-flex items-center gap-0.5 rounded-full border border-sky-500/30 bg-sky-500/15 font-semibold text-sky-400 ${
        size === "sm" ? "px-1.5 py-0.5 text-[10px]" : "px-2 py-0.5 text-xs"
      }`}
    >
      <IconBolt size={size === "sm" ? 10 : 12} aria-hidden />
      Immediate
    </span>
  );
}

/** The blue check, with the verified proposer's name and logo. */
export function VerifiedProposerBadge({
  proposer,
  size = "md",
}: {
  proposer: VerifiedProposer;
  size?: "sm" | "md";
}) {
  return (
    <span
      title={`Submitted by ${proposer.name}, a verified proposer`}
      className={`inline-flex items-center gap-1 font-medium text-foreground ${
        size === "sm" ? "text-[10px]" : "text-xs"
      }`}
    >
      {proposer.logoPath != null && (
        // eslint-disable-next-line @next/next/no-img-element -- small static logo from config
        <img
          src={proposer.logoPath}
          alt=""
          className={size === "sm" ? "h-3 w-3 rounded-full" : "h-4 w-4 rounded-full"}
        />
      )}
      {proposer.name}
      <IconRosetteDiscountCheckFilled
        size={size === "sm" ? 12 : 14}
        className="text-sky-500"
        aria-label="Verified"
      />
    </span>
  );
}

/** Shown on a proposal whose proposer is not on the verified list. */
export function UnverifiedProposerNotice() {
  return (
    <div
      role="note"
      className="flex items-start gap-2 rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-sm text-amber-300"
    >
      <IconAlertTriangle size={16} className="mt-0.5 shrink-0" aria-hidden />
      <p>
        This proposal comes from an unverified proposer. Double-check it with the team before
        voting.
      </p>
    </div>
  );
}
