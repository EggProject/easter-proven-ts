import type { PositiveNumber } from "@easter-proven-ts/types";
interface _walked { readonly price: PositiveNumber }
interface Chain { readonly value: number; readonly next: Chain | undefined }
export function priceOf(item: _walked): number { return item.price; }
export function depth(chain: Chain): number { return chain.next === undefined ? 1 : 1 + depth(chain.next); }
