import type { NegativeOrZeroInteger, PositiveNumber, PositiveOrZeroInteger } from "@easter-proven-ts/types";

export function fBinaryCorrect(v: readonly number[], low: PositiveOrZeroInteger, high: PositiveOrZeroInteger): number { if (low >= high || high > v.length) { return low; } const midBinaryCorrect: number = Math.floor((low + high) / 2); return (v[midBinaryCorrect] ?? 0) < 1 ? fBinaryCorrect(v, midBinaryCorrect + 1, high) : fBinaryCorrect(v, low, midBinaryCorrect); }

export function gcdDivisorCorrect(a: number, b: number): number { return b > 0 && Number.isInteger(a) && Number.isInteger(b) ? gcdDivisorCorrect(b, a % b) : a; }

export function fFillKeptListCorrect(v: readonly number[], w: readonly number[]): readonly number[] { return v.length >= w.length ? v : fFillKeptListCorrect([...v, 0], w); }

export function fLengthLessCorrect(v: number[]): number { if (v.length === 0) { return 0; } v.length--; return 1 + fLengthLessCorrect(v); }

export function fLetterInsideCorrect(t: string): PositiveNumber { return t.length > 2 && t[2] === undefined ? -1 : 1; }

const WIDTHLoopConstantCorrect = 8; export function fLoopConstantCorrect(t: string): string { let out = t; while (out.length < WIDTHLoopConstantCorrect) { out = "0" + out; } return out; }

export function fOptionalCorrect(n?: number): number { return n === undefined || !(n > 0) || n > 100 ? 0 : fOptionalCorrect(n - 1); }

export function fSpliceEndCorrect(v: number[]): number { if (v.length === 0) { return 0; } v.splice(-1); return 1 + fSpliceEndCorrect(v); }

const MOSTSteadyConstantCorrect = 2 * 50; export function fSteadyConstantCorrect(n: PositiveOrZeroInteger): number { if (n >= MOSTSteadyConstantCorrect) { return n; } const nextSteadyConstantCorrect = n + 1; return nextSteadyConstantCorrect > 1000 ? 0 : fSteadyConstantCorrect(nextSteadyConstantCorrect); }

export function fSubstringSwappedCorrect(t: string): number { return t === "" ? 0 : fSubstringSwappedCorrect(t.substring(t.length - 1, 0)); }
