import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
interface Fixed { readonly price: PositiveOrZeroNumber; readonly name: string }
interface Logger { log: (item: Fixed) => void }
interface Order { item: Fixed; note: string }
export function named(logger: Logger, order: Order): string { const item: Fixed = order.item; logger.log(item); return order.note; }
export function copied(logger: Logger, order: Order): string { logger.log({ ...order.item }); return order.note; }
