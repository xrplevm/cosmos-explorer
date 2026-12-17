import assert from "node:assert/strict";
import { test } from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { computeVotingMetrics } from "@/lib/proposal-voting";
import { FastUpgradeHistory } from "./fast-upgrade-history";
import { ImmediateBadge } from "./proposal-badges";
import { ProposalList } from "./proposal-list";
import { ProposalVotingCard } from "./proposal-voting-card";

const timer = { proposalId: 7, height: 1000, upgradeHeight: 1150, reason: null };

void test("a timer start only announces the target block", () => {
  const history = renderToStaticMarkup(
    <FastUpgradeHistory status="voting" events={[{ ...timer, type: "started" }]} />,
  );
  assert.match(history, /Timer started\. Target block 1150\./);
});

void test("an early close takes precedence while the proposal still reads as voting", () => {
  const vote = {
    status: "voting" as const,
    votingEndTime: null,
    fastUpgradeTimelockBlocks: 150,
    fastUpgradedHeight: 1150,
  };
  const proposal = {
    ...vote,
    id: 7,
    title: "Upgrade",
    type: "SoftwareUpgrade",
    description: "",
    proposer: "",
    submitTime: null,
  };
  const list = renderToStaticMarkup(
    <ProposalList proposals={[proposal]} verifiedProposers={[]} showUnverified canFilterUnverified={false} />,
  );
  const detail = renderToStaticMarkup(
    <ProposalVotingCard
      {...vote}
      votingStartTime={null}
      tally={null}
      metrics={computeVotingMetrics(null, null, false)}
      upgradeSchedule={null}
    />,
  );
  for (const html of [list, detail]) {
    assert.equal(html.match(/Immediate/g)?.length, 1);
    assert.match(html, /title="Vote ended early\."/);
  }
});

for (const [status, message] of [
  ["passed", "Vote ended early. Upgrade scheduled for block 1150."],
  ["failed", "Vote ended early. Proposal execution failed."],
  ["unknown", "Vote ended early."],
] as const) {
  void test(`early close with ${status} status`, () => {
    const history = renderToStaticMarkup(
      <FastUpgradeHistory status={status} events={[{ ...timer, type: "earlyClose", height: 1149 }]} />,
    );
    const badge = renderToStaticMarkup(
      <ImmediateBadge timelockBlocks={null} upgradedHeight={1150} status={status} />,
    );
    assert.ok(history.includes(`<p>${message}</p>`), history);
    assert.ok(badge.includes(`title="${message}"`), badge);
  });
}
