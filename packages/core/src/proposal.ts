import type { TokenAmount } from './price';

export type VoteOption = 'yes' | 'no' | 'abstain' | 'noWithVeto' | 'unknown';

export interface ProposalVote {
  voterAddress: string;
  option: VoteOption;
  weight: string;
  height: number;
  timestamp: string | null;
}

export type ProposalStatus =
  | 'deposit'
  | 'voting'
  | 'passed'
  | 'rejected'
  | 'failed'
  | 'unknown';

export interface ProposalSummary {
  id: number;
  title: string;
  description: string;
  proposer: string;
  status: ProposalStatus;
  type: string;
  submitTime: string | null;
  votingEndTime: string | null;
  /** The proposal's messages as the chain stores them (JSON). */
  content: unknown;
}

export interface ProposalTally {
  yes: string;
  no: string;
  abstain: string;
  noWithVeto: string;
  bondedTokens: TokenAmount | null;
}

export type ProposalDetail = ProposalSummary & {
  metadata: string | null;
  depositEndTime: string | null;
  votingStartTime: string | null;
  tally: ProposalTally | null;
};

export interface ProposalDeposit {
  depositorAddress: string;
  amount: { denom: string; amount: string }[];
  timestamp: string | null;
}

export interface ProposalEligibleVoter {
  selfDelegateAddress: string;
  moniker: string;
  operatorAddress: string;
  avatarUrl: string | null;
}

export interface GovParams {
  quorum: number;
  threshold: number;
  vetoThreshold: number;
  expeditedThreshold: number;
}

export interface ProposalFilter {
  /** Only proposals submitted by one of these accounts. */
  proposers?: string[];
}

export interface IProposalService {
  getProposals(
    params?: { limit?: number; offset?: number } & ProposalFilter
  ): Promise<ProposalSummary[]>;
  getActiveProposals(limit?: number, filter?: ProposalFilter): Promise<ProposalDetail[]>;
  getProposalById(id: number): Promise<ProposalDetail | null>;
  /** Whether the chain holds the proposal as expedited (shorter vote, higher threshold). */
  getProposalExpedited(id: number): Promise<boolean>;
  getProposalVotes(
    proposalId: number,
    params?: { limit?: number; offset?: number; option?: VoteOption | null }
  ): Promise<ProposalVote[]>;
  getProposalDeposits(proposalId: number): Promise<ProposalDeposit[]>;
  getProposalEligibleVoters(proposalId: number): Promise<ProposalEligibleVoter[]>;
  getGovParams(): Promise<GovParams | null>;
}
