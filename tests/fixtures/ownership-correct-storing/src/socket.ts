import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
interface Fixed { readonly price: PositiveOrZeroNumber; readonly name: string }
const open = new Set<WebSocket>();
export function connect(url: string): WebSocket { const socket = new WebSocket(url); open.add(socket); return socket; }
