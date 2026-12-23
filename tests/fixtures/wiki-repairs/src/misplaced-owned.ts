import type { NonNegative } from "@easter-proven-ts/types";

type Item = { price: NonNegative };

export type Shelf = { item: Item };
