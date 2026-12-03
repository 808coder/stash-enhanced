import { IUIConfig } from "src/core/config";

// Key of the storage report settings in the UI configuration.
export const storageReportConfigKey = "storageReport";

// A resolution tier maps to exactly one resolution criterion of the scene
// list, so the report and the linked list count the same scenes. Together the
// tiers cover every resolution from 144p up.
export interface IResolutionTier {
  id: string;
  // resolution criterion: modifier and a value from utils/resolution
  modifier: "LESS_THAN" | "EQUALS" | "GREATER_THAN";
  resolution: string;
  defaultMbps: number;
}

export const resolutionTiers: IResolutionTier[] = [
  { id: "sd", modifier: "LESS_THAN", resolution: "720p", defaultMbps: 1 },
  { id: "720p", modifier: "EQUALS", resolution: "720p", defaultMbps: 2 },
  { id: "1080p", modifier: "EQUALS", resolution: "1080p", defaultMbps: 4 },
  { id: "1440p", modifier: "EQUALS", resolution: "1440p", defaultMbps: 8 },
  { id: "4k", modifier: "GREATER_THAN", resolution: "1440p", defaultMbps: 12 },
];

export const defaultOutdatedCodecs = [
  "mpeg4",
  "msmpeg4*",
  "wmv*",
  "vc1",
  "mpeg2video",
  "mpeg1video",
  "h263",
  "flv1",
  "rv*",
];

export interface IStorageReportConfig {
  // Mbit/s per tier id
  bitrateThresholds: Record<string, number>;
  // codec names; "*" matches any characters
  outdatedCodecs: string[];
}

export function getStorageReportConfig(
  ui: IUIConfig | undefined
): IStorageReportConfig {
  const stored = (ui as Record<string, unknown> | undefined)?.[
    storageReportConfigKey
  ] as Partial<IStorageReportConfig> | undefined;

  const bitrateThresholds: Record<string, number> = {};
  for (const tier of resolutionTiers) {
    const v = stored?.bitrateThresholds?.[tier.id];
    bitrateThresholds[tier.id] =
      typeof v === "number" && v > 0 ? v : tier.defaultMbps;
  }

  const outdatedCodecs = Array.isArray(stored?.outdatedCodecs)
    ? stored.outdatedCodecs.filter((c) => typeof c === "string" && c)
    : defaultOutdatedCodecs;

  return { bitrateThresholds, outdatedCodecs };
}

function globToRegExp(pattern: string) {
  const escaped = pattern
    .trim()
    .split("*")
    .map((p) => p.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"))
    .join(".*");
  return new RegExp(`^${escaped}$`, "i");
}

// Returns the codecs that match one of the patterns.
export function matchCodecs(codecs: string[], patterns: string[]) {
  const res = patterns.filter((p) => p.trim()).map(globToRegExp);
  return codecs.filter((c) => res.some((re) => re.test(c)));
}

export function parseCodecList(text: string) {
  return text
    .split(/[\s,]+/)
    .map((c) => c.trim())
    .filter((c) => c);
}
