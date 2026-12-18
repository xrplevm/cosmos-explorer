import assert from "node:assert/strict";
import { test } from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { computeVotingMetrics } from "@/lib/proposal-voting";
import { ProposalVotingCard } from "./proposal-voting-card";

void test("missing voting power does not mean quorum failed", () => {
  const tally = { yes: "3000000", no: "0", abstain: "0", noWithVeto: "0", bondedTokens: null };
  const html = renderToStaticMarkup(
    <ProposalVotingCard
      status="voting"
      tally={tally}
      metrics={computeVotingMetrics(tally, null, false)}
      votingStartTime={null}
      votingEndTime={null}
      fastUpgradeTimelockBlocks={null}
      fastUpgradedHeight={null}
      upgradeSchedule={null}
    />,
  );
  assert.match(html, /100\.00%/);
  assert.doesNotMatch(html, /Not reached|Not Approved/);
});
