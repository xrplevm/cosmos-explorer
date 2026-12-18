import assert from "node:assert/strict";
import { test } from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { computeVotingMetrics } from "@/lib/proposal-voting";
import { ProposalVotingCard } from "./proposal-voting-card";

function renderVote(status: "passed" | "rejected" | "failed" | "voting", power: string | null) {
  const tally = {
    yes: "3000000", no: "0", abstain: "0", noWithVeto: "0",
    bondedTokens: power ? { amount: power, denom: "poa" } : null,
  };
  return renderToStaticMarkup(
    <ProposalVotingCard
      status={status}
      tally={tally}
      metrics={computeVotingMetrics(tally, null, false)}
      votingStartTime={null}
      votingEndTime={null}
      fastUpgradeTimelockBlocks={null}
      fastUpgradedHeight={null}
      upgradeSchedule={null}
    />,
  );
}

void test("missing voting power does not mean quorum failed", () => {
  const html = renderVote("voting", null);
  assert.match(html, /100\.00%/);
  assert.match(html, /Unavailable/);
  assert.doesNotMatch(html, /reached|approved|Expected Outcome/i);
});

for (const [status, power, result, quorum] of [
  ["passed", "5000000", "Passed", "Not reached"],
  ["rejected", "4000000", "Rejected", "Reached"],
  ["failed", null, "Failed", "Unavailable"],
] as const) {
  void test(`a ${status} proposal shows the chain result instead of a prediction`, () => {
    const html = renderVote(status, power);
    assert.ok(html.includes(`>${result}<`));
    assert.match(html, />Quorum</);
    assert.match(html, /\(66\.7% required\)/);
    assert.ok(html.includes(`>${quorum}`));
    if (!power) assert.doesNotMatch(html, /reached/i);
    assert.doesNotMatch(html, /Expected Outcome|Approved/i);
  });
}

void test("a live vote still shows the estimated outcome", () => {
  assert.match(renderVote("voting", "4000000"), />Approved</);
  assert.match(renderVote("voting", "5000000"), />Not Approved</);
});
