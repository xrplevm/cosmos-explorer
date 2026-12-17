import type { ProposalStatus } from "@cosmos-explorer/core";

export function describeEarlyClose(status: ProposalStatus, upgradeHeight: number): string {
  if (status === "passed") return `Vote ended early. Upgrade scheduled for block ${upgradeHeight}.`;
  if (status === "failed") return "Vote ended early. Proposal execution failed.";
  return "Vote ended early.";
}
