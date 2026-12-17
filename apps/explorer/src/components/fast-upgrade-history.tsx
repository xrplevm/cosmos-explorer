import Link from "next/link";
import type { FastUpgradeEvent, ProposalStatus } from "@cosmos-explorer/core";
import { describeEarlyClose } from "@/lib/fast-upgrade";

/** The chain's `reason` of a dropped timer, in words. */
const DROP_REASONS: Record<string, string> = {
  natural_deadline: "the vote reached its end first",
  not_eligible: "the proposal was no longer eligible",
  plan_pending: "another upgrade was already scheduled",
  gov_tally_rejected: "Yes votes no longer passed",
  disabled: "Immediate was turned off",
  not_voting: "the proposal left its voting period",
  missed_window: "the final check did not run in time",
  internal_error: "the chain hit an internal error",
};

function describe(event: FastUpgradeEvent, status: ProposalStatus): string {
  switch (event.type) {
    case "started":
      return `Timer started. Target block ${event.upgradeHeight}.`;
    case "postponed":
      return `Moved to block ${event.upgradeHeight}`;
    case "dropped": {
      const reason = event.reason != null ? (DROP_REASONS[event.reason] ?? event.reason) : null;
      return reason != null ? `Not applied: ${reason}` : "Not applied";
    }
    case "earlyClose":
      return describeEarlyClose(status, event.upgradeHeight);
  }
}

/** What x/fastupgrade did to a proposal, including the attempts it dropped. */
export function FastUpgradeHistory({
  events,
  status,
}: {
  events: FastUpgradeEvent[];
  status: ProposalStatus;
}) {
  if (events.length === 0) return null;
  return (
    <div className="mt-4 border-t pt-4">
      <h3 className="text-sm font-medium">Immediate</h3>
      <ol className="mt-2 space-y-2">
        {events.map((event) => (
          <li key={`${event.height}-${event.type}`} className="text-sm">
            <p>{describe(event, status)}</p>
            <Link
              href={`/blocks/${String(event.height)}`}
              className="text-xs text-muted-foreground hover:underline"
            >
              Block {event.height}
            </Link>
          </li>
        ))}
      </ol>
    </div>
  );
}
