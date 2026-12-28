export function skipWithoutStep(items: readonly number[]): number {
  let index = 0;
  let count = 0;
  while (index < items.length) {
    if (items[index] === 0) {
      continue;
    }
    index++;
    count = 1;
  }
  return count;
}
export const probe = (): unknown => skipWithoutStep([0]);
