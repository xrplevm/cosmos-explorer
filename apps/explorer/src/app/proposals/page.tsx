import type { Metadata } from "next";
import { Pagination } from "@cosmos-explorer/ui/pagination";
import { PAGE_SIZE_OPTIONS } from "@cosmos-explorer/ui/pagination-constants";
import { getFastUpgradeTimelockBlocks } from "@cosmos-explorer/core";
import { ProposalList } from "@/components/proposal-list";
import type { ProposalListRow } from "@/components/proposal-list";
import { getServices } from "@/lib/services";
import {
  getVerifiedProposers,
  loadFastUpgradeEvents,
  loadFastUpgradeParams,
} from "@/lib/governance";
import { buildPageMetadata } from "@/lib/metadata";

export const metadata: Metadata = buildPageMetadata({
  title: "Proposals",
  description: "Browse governance proposals on the XRPL EVM Sidechain.",
  path: "/proposals",
});

const DEFAULT_PAGE_SIZE = 25;

function parsePositiveInt(value: string | string[] | undefined, fallback: number): number {
  const num = typeof value === "string" ? Number(value) : NaN;
  return Number.isFinite(num) && num >= 1 ? num : fallback;
}

export default async function ProposalsPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const params = await searchParams;
  const currentPage = parsePositiveInt(params.page, 1);
  const rawSize = parsePositiveInt(params.pageSize, DEFAULT_PAGE_SIZE);
  const pageSize = (PAGE_SIZE_OPTIONS as readonly number[]).includes(rawSize) ? rawSize : DEFAULT_PAGE_SIZE;
  const offset = (currentPage - 1) * pageSize;

  const verifiedProposers = getVerifiedProposers();
  // Unverified proposals stay hidden unless asked for, so nobody votes on
  // one by mistake. With no verified list configured, show everything.
  const showUnverified = params.unverified === "show" || verifiedProposers.length === 0;

  const { proposalService } = getServices();
  const [proposals, fastUpgradeParams] = await Promise.all([
    proposalService.getProposals({
      limit: pageSize + 1,
      offset,
      proposers: showUnverified ? undefined : verifiedProposers.map((p) => p.address),
    }),
    loadFastUpgradeParams(),
  ]);
  const hasNextPage = proposals.length > pageSize;
  const pageProposals = hasNextPage ? proposals.slice(0, pageSize) : proposals;
  const earlyCloses = await loadFastUpgradeEvents(
    pageProposals.map((proposal) => proposal.id),
    "earlyClose",
  );
  const fastUpgradedHeights = new Map(
    earlyCloses.map((event) => [event.proposalId, event.upgradeHeight]),
  );
  // ProposalList runs in the browser: send each row without its messages,
  // only whether it can take the fast path and whether it took it.
  const rows = pageProposals.map((proposal): ProposalListRow => {
    const { content: _content, ...row } = proposal;
    return {
      ...row,
      fastUpgradeTimelockBlocks: getFastUpgradeTimelockBlocks(proposal, fastUpgradeParams),
      fastUpgradedHeight: fastUpgradedHeights.get(proposal.id) ?? null,
    };
  });

  return (
    <div className="space-y-6">
      <ProposalList
        proposals={rows}
        verifiedProposers={verifiedProposers}
        showUnverified={showUnverified}
        canFilterUnverified={verifiedProposers.length > 0}
      />

      <Pagination
        currentPage={currentPage}
        pageSize={pageSize}
        hasNextPage={hasNextPage}
        basePath="/proposals"
        query={showUnverified && verifiedProposers.length > 0 ? { unverified: "show" } : undefined}
      />
    </div>
  );
}
