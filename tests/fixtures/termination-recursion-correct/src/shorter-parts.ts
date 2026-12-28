import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";

// The length of a text or of a list falls in every call.
export function reverse(text: string): string { return text === "" ? "" : reverse(text.slice(1)) + text.slice(0, 1); }
export function isPalindrome(text: string): boolean { return text.length < 2 || text.at(0) === text.at(-1) && isPalindrome(text.slice(1, -1)); }
export function count(values: readonly number[]): number { return values.length === 0 ? 0 : 1 + count(values.slice(1)); }
export function drain(values: number[]): number { if (values.length === 0) { return 0; } values.pop(); return drain(values); }
export function total(values: readonly number[]): number { const [first, ...others] = values; return first === undefined ? 0 : first + total(others); }
export function largest([first, ...others]: readonly number[]): number { return first === undefined ? 0 : Math.max(first, largest(others)); }
export function quickSort(values: readonly number[]): number[] {
  const [pivot, ...others] = values;
  if (pivot === undefined) { return []; }
  return [...quickSort(others.filter((value: number): boolean => value < pivot)), pivot, ...quickSort(others.filter((value: number): boolean => value >= pivot))];
}
export function merge(left: readonly number[], right: readonly number[]): number[] {
  const [first, ...laterLeft] = left;
  const [second, ...laterRight] = right;
  if (first === undefined) { return [...right]; }
  if (second === undefined) { return [...left]; }
  return first < second ? [first, ...merge(laterLeft, right)] : [second, ...merge(left, laterRight)];
}
export function mergeSort(values: readonly number[]): number[] {
  if (values.length < 2) { return [...values]; }
  const middle = Math.floor(values.length / 2);
  return merge(mergeSort(values.slice(0, middle)), mergeSort(values.slice(middle)));
}

export function runAll(steps: readonly ((value: number) => number)[], value: number): number { const step = steps[0]; return step === undefined ? value : runAll(steps.slice(1), step(value)); }
export function runEach(steps: readonly ((value: number) => number)[], value: number): number { const [step, ...others] = steps; return step === undefined ? value : runEach(others, step(value)); }

// Another way to call gives the same arguments.
export function byCall(left: PositiveOrZeroInteger): number { return left === 0 ? 0 : 1 + byCall.call(undefined, left - 1); }
export function byApply(left: PositiveOrZeroInteger): number { return left === 0 ? 0 : 1 + byApply.apply(undefined, [left - 1]); }
export function byReflect(left: PositiveOrZeroInteger): number { return left === 0 ? 0 : 1 + Reflect.apply(byReflect, undefined, [left - 1]); }
export function byBind(left: PositiveOrZeroInteger): number { return left === 0 ? 0 : 1 + byBind.bind(undefined, left - 1)(); }
export function byTemplate(parts: TemplateStringsArray, left: PositiveOrZeroInteger): number { return left === 0 ? parts.length : byTemplate`${left - 1}`; }
export function byRest(...values: readonly number[]): number { return values.length === 0 ? 0 : 1 + byRest(...values.slice(1)); }
export const byOwnName = function again(left: PositiveOrZeroInteger): number { return left === 0 ? 0 : 1 + again(left - 1); };
