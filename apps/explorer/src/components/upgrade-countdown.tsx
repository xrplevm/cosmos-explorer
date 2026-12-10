import { VotingCountdown } from "@/components/voting-countdown";
import type { UpgradeSchedule } from "@/lib/governance";

/**
 * Counts down to a pending upgrade in place of the voting countdown. The time
 * is an estimate from the average block time; the block height is exact.
 */
export function UpgradeCountdown({ schedule }: { schedule: UpgradeSchedule }) {
  const label = schedule.phase === "timelock" ? "Applying in ≈" : "Upgrade in ≈";
  const height = (
    <span className="font-mono text-foreground">
      #{schedule.upgradeHeight.toLocaleString("en-US")}
    </span>
  );

  return (
    <div className="space-y-1">
      {schedule.estimatedAt != null ? (
        <VotingCountdown
          endTime={schedule.estimatedAt}
          startTime={null}
          label={label}
          endedLabel="Upgrading"
        />
      ) : (
        <p className="text-[10px] uppercase tracking-widest text-muted-foreground">
          {schedule.phase === "timelock" ? "Applying at" : "Upgrade at"}
        </p>
      )}
      <p className="text-[10px] text-muted-foreground">
        at block {height}
        {schedule.phase === "timelock" && " · votes can still change until the block before"}
      </p>
    </div>
  );
}
