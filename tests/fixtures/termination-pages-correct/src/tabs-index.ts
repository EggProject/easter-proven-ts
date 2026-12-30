import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";
export function show(tabs: HTMLCollectionOf<Element>, active: PositiveOrZeroInteger): void {
  for (let index = 0; index < tabs.length; index += 1) {
    tabs[index]?.classList.toggle("active", index === active);
  }
}
