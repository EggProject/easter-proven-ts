import type { NegativeOrZeroInteger, PositiveNumber, PositiveOrZeroInteger } from "@easter-proven-ts/types";

export function fAtBehindWrong(v: readonly number[]): number { return v.at(0) !== undefined ? 0 : 1 + fAtBehindWrong(v.slice(1)); }

export function fAtNotShorterWrong(v: readonly number[]): number { return v.at(0) === undefined ? 0 : 1 + fAtNotShorterWrong(v.slice(0)); }

export function fBinaryLimitRisesWrong(low: PositiveOrZeroInteger, high: PositiveOrZeroInteger): number { return low >= high || high > 100000 ? low : fBinaryLimitRisesWrong(low + 1, high + 1 > 1000 ? 5 : high + 1); }

export function fBinaryWrong(v: readonly number[], low: PositiveOrZeroInteger, high: PositiveOrZeroInteger): number { if (low >= high || high > v.length) { return low; } const midBinaryWrong: number = Math.floor((low + high) / 2); return (v[midBinaryWrong] ?? 0) < 1 ? fBinaryWrong(v, midBinaryWrong, high) : fBinaryWrong(v, low, midBinaryWrong); }

export function fCharAtInvertedWrong(t: string): number { return t.charAt(0) !== "" ? 0 : 1 + fCharAtInvertedWrong(t.slice(1)); }

export function fCharAtWrong(t: string): number { return t.charAt(0) === "" ? 0 : 1 + fCharAtWrong(t.slice(t.length)+"a"); }

export function gcdDivisorNotANumberWrong(a: number, b: number): number { return b === 0 ? a : gcdDivisorNotANumberWrong(b, a % b); }

export function gcdDivisorOtherWayWrong(a: PositiveOrZeroInteger, b: PositiveOrZeroInteger): number { return b === 0 ? a : gcdDivisorOtherWayWrong(b, b); }

export function gcdDivisorSwappedWrong(a: number, b: number): number { return b === 0 ? a : gcdDivisorSwappedWrong(a % b, b); }

export function fFillKeptListGrowsWrong(v: readonly number[], w: number[]): readonly number[] { w.push(1); return v.length >= w.length ? v : fFillKeptListGrowsWrong([...v, 0], w); }

export function fFillLimitGrowsWrong(v: readonly number[], w: readonly number[]): readonly number[] { return v.length > w.length ? v : fFillLimitGrowsWrong([...v, 0], [...w, 0]); }

export function fFillSameWrong(v: readonly number[]): readonly number[] { return v.length >= 10 ? v : fFillSameWrong([...v]); }

export function fFillWrong(v: readonly number[]): readonly number[] { return v.length === 10 ? v : fFillWrong([...v, 0]); }

export function fLengthLongerWrong(v: number[]): number { if (v.length === 0) { return 0; } v.length += 1; return 1 + fLengthLongerWrong(v); }

export function fLengthSameWrong(v: number[]): number { if (v.length === 0) { return 0; } v.length = v.length - 0; return 1 + fLengthSameWrong(v); }

export function fLengthThenPushWrong(v: number[]): number { if (v.length === 0) { return 0; } v.length--; v.push(1); return 1 + fLengthThenPushWrong(v); }

export function fLetterInvertedWrong(t: string): number { return t[0] !== undefined ? 0 : 1 + fLetterInvertedWrong(t.slice(1)); }

export function fLetterOutsideWrong(t: string): PositiveNumber { return t[2] === undefined ? -1 : 1; }

const WIDTHLoopConstantWrong = 1e300; export function fLoopConstantWrong(t: string): string { let out = t; while (out.length < WIDTHLoopConstantWrong) { out = "0" + out; } return out; }

export function fNegativeFallsWrong(n: NegativeOrZeroInteger): number { return n === 5 ? 0 : fNegativeFallsWrong(n - 1); }

export function fNegativeStaysWrong(n: number): number { return n > 5 ? 0 : fNegativeStaysWrong(n - 1); }

export function fOptionalBecomesAbsentWrong(n?: number): number { return n === undefined ? fOptionalBecomesAbsentWrong(3) : n <= 0 ? fOptionalBecomesAbsentWrong(undefined) : fOptionalBecomesAbsentWrong(n - 1); }

export function fOptionalWrong(n?: number): number { return n !== undefined && n <= 0 ? 0 : fOptionalWrong(n); }

const WIDTHPadConstantWrong = 8; export function fPadConstantWrong(t: string): string { return t.length === WIDTHPadConstantWrong ? t : fPadConstantWrong("0" + t); }

export function fPadEmptyWrong(t: string, pad: string, width: PositiveOrZeroInteger): string { return t.length >= width ? t : fPadEmptyWrong(pad + t, pad, width); }

export function fPadLimitIsLongerWrong(t: string): string { return t.length >= t.length + 1 ? t : fPadLimitIsLongerWrong("0" + t); }

export function fPadLimitMovesWrong(t: string, width: PositiveOrZeroInteger): string { return t.length >= width ? t : fPadLimitMovesWrong("0" + t, t.length + 5); }

export function fPadNoNumberWrong(t: string, width: number): string { return t.length >= width ? t : fPadNoNumberWrong("0" + t, width); }

let widthPadVariableWrong = 8; export function fPadVariableWrong(t: string): string { widthPadVariableWrong += 1; return t.length >= widthPadVariableWrong ? t : fPadVariableWrong("0" + t); }

export function fSliceEndMinusZeroWrong(v: readonly number[]): number { return v.length === 0 ? 0 : fSliceEndMinusZeroWrong(v.slice(0, v.length - 0)); }

export function fSliceEndOtherListWrong(v: readonly number[], w: readonly number[]): number { return v.length === 0 ? 0 : fSliceEndOtherListWrong(v.slice(0, w.length - 1), w); }

export function fSliceEndPlusWrong(v: readonly number[]): number { return v.length === 0 ? 0 : fSliceEndPlusWrong(v.slice(0, v.length + 1)); }

export function fSliceEndWholeWrong(v: readonly number[]): number { return v.length === 0 ? 0 : fSliceEndWholeWrong(v.slice(0, v.length)); }

export function fSpliceBehindWrong(v: number[]): number { if (v.length === 0) { return 0; } v.splice(v.length, 1); return 1 + fSpliceBehindWrong(v); }

export function fSpliceInsertsWrong(v: number[]): number { if (v.length === 0) { return 0; } v.splice(0, 1, 7); return 1 + fSpliceInsertsWrong(v); }

export function fSpliceNoneWrong(v: number[]): number { if (v.length === 0) { return 0; } v.splice(0, 0); return 1 + fSpliceNoneWrong(v); }

export function fSubstringBothWrong(t: string): number { return t === "" ? 0 : fSubstringBothWrong(t.substring(t.length, t.length - t.length)); }

export function fSubstringEndWrong(t: string): number { return t === "" ? 0 : fSubstringEndWrong(t.substring(0, t.length)); }

export function fSubstringSwappedWrong(t: string): number { return t === "" ? 0 : fSubstringSwappedWrong(t.substring(t.length - 1, t.length)); }

export function fTrimWrong(t: string): number { const s = t.trimStart(); return s === "" ? 0 : fTrimWrong(s.slice(0)); }
