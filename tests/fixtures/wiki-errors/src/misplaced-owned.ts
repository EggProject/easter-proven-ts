import type { NonNegative, Owned } from "@easter-proven-ts/types";

type Item = { price: NonNegative };

export type Shelf = { item: Owned<Item> };
