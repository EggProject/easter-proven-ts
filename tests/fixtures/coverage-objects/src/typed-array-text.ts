import type { PositiveOrZeroNumber, NonEmptyString } from "@easter-proven-ts/types";

export function printed(): NonEmptyString {
  return new Uint8Array([1]).toHex() + new Uint8Array([1]).toBase64();
}
export function parsed(): PositiveOrZeroNumber {
  const bytes = new Uint8Array(4);
  return Uint8Array.fromHex("01").length + Uint8Array.fromBase64("AQ==").length + bytes.setFromHex("01").written + bytes.setFromBase64("AQ==").written;
}
