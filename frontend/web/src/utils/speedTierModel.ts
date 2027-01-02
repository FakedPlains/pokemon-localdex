/**
 * Speed Tier & Meta Outspeed Calculation Model (barrel entry)
 * Re-exports core speed math (`speedTierMath.ts`) and meta benchmarks (`speedTierBenchmarks.ts`)
 * so existing callers and unit tests keep a single stable import path.
 */
export * from "./speedTierMath.ts";
export * from "./speedTierBenchmarks.ts";
