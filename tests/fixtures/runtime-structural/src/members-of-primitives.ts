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
