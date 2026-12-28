import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";

// CP200, or CP100 where a large number does not change by the step: the parameter that decides gets the same value again.
export function byCall(this: unknown, left: PositiveOrZeroInteger, other: number): number { return left === 0 ? 0 : 1 + byCall.call(left - 1, left, other - 1); }
export function byApply(left: PositiveOrZeroInteger, other: number): number { return left === 0 ? 0 : 1 + byApply.apply(undefined, [left, other - 1]); }
export function byReflect(left: PositiveOrZeroInteger, other: number): number { return left === 0 ? 0 : 1 + Reflect.apply(byReflect, undefined, [left, other - 1]); }
export function byBind(left: PositiveOrZeroInteger, other: number): number { return left === 0 ? 0 : 1 + byBind.bind(undefined, left)(other - 1); }
export function byBoundName(left: PositiveOrZeroInteger): number { const same: (left: number) => number = byBoundName.bind(undefined, 3); return left === 0 ? 0 : 1 + same.call(undefined, left - 1); }
export function byTemplate(parts: TemplateStringsArray, left: PositiveOrZeroInteger, other: number): number { return left === 0 ? parts.length : byTemplate`${left}${other - 1}`; }
export function byRest(...values: readonly number[]): number { return values.length === 0 ? 0 : 1 + byRest(1, ...values.slice(1)); }
export function bySpread(...values: readonly number[]): number { return values.length === 0 ? 0 : 1 + bySpread(...values.slice(1), ...values.slice(1)); }
export function byText(...values: readonly string[]): number { return values.length === 0 ? 0 : 1 + byText(..."ab"); }
