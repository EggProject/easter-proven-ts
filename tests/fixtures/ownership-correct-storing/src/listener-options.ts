import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
interface Fixed { readonly price: PositiveOrZeroNumber; readonly name: string }
export function listen(button: HTMLButtonElement, run: () => void): AbortController { const controller = new AbortController(); button.addEventListener("click", (): void => { run(); }, { signal: controller.signal }); return controller; }
