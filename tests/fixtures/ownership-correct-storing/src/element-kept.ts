import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
const nodes: HTMLElement[] = [];
function register(node: HTMLElement): void { nodes.push(node); }
export function run(): void { const node = document.createElement("div"); register(node); node.textContent = "a"; document.body.append(node); }
