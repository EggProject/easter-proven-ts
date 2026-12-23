import type { PositiveOrZeroNumber, Owned } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };

export type Shelf = { item: Owned<Item> };
