import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
interface Fixed { readonly price: PositiveOrZeroNumber; readonly name: string }
export function listen(button: HTMLButtonElement, run: () => void, signal: AbortSignal): void { button.addEventListener("click", (): void => { run(); }, { signal }); button.addEventListener("focus", (): void => { run(); }, { signal }); }
