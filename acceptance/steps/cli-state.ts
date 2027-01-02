export type PreviewStep = { uses?: string; with?: Record<string, unknown> };

export type CliState = {
  workflowSource?: string;
  preview?: { if: string; steps: PreviewStep[] };
  inputs?: Record<string, unknown>;
  permissions?: Record<string, string>;
  contracts?: { type: string }[];
  initialContract?: string;
  findingMessage?: string;
  exitCodes?: number[];
};
