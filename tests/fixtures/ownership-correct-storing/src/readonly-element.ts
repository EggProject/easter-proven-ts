import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
interface Fixed { readonly price: PositiveOrZeroNumber; readonly name: string }
interface Logger { log: (item: Fixed) => void }
export function report(logger: Logger, cart: { items: readonly Fixed[]; open: boolean }): boolean { for (const item of cart.items) { logger.log(item); } return cart.open; }
