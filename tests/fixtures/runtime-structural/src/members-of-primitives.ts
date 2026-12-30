import type { PositiveInteger } from "@easter-proven-ts/types";

// TypeScript accepts a string where an object type asks only for members that a
// string has, so the check at run time does too.
export function lengthOf<Measured extends { readonly length: number }>(measured: Measured): number {
  return measured.length;
}

export function lengthOfFilled(filled: { readonly length: PositiveInteger }): number {
  return filled.length;
}

export function firstOf<Placed extends { readonly [place: number]: string }>(placed: Placed): boolean {
  return placed[0] === undefined;
}

export function isIterable<Stepped extends { [Symbol.iterator](): Iterator<string> }>(stepped: Stepped): boolean {
  return Symbol.iterator in Object(stepped);
}

export function textOf(shown: { toString(): string }): string {
  return shown.toString();
}

export function optionalLength(measured: { readonly length?: number; readonly size?: number }): number {
  return measured.length ?? 0;
}

export function sizeOf(sized: { readonly length: number; readonly size: number }): number {
  return sized.size;
}

interface Characters extends ArrayLike<string> {}

export function lengthOfInherited<Text extends Characters>(text: Text): number {
  return text.length;
}

interface Merged {
  readonly length: number;
}

interface Merged {
  readonly [place: number]: string;
}

export function lengthOfMerged(text: Merged): number {
  return text.length;
}

export function lengthOfBoth(text: { readonly length: PositiveInteger } & ArrayLike<string>): number {
  return text.length;
}

interface Priced extends ArrayLike<string> {
  readonly price: PositiveInteger;
}

export function priceOf(priced: Priced): number {
  return priced.price;
}

interface Called extends ArrayLike<string> {
  (): string;
}

export function callOf(called: Called): string {
  return called();
}
