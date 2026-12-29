export function skipItem(items: readonly number[]): number {
  let count = 0;
  for (let index = 0; index < items.length; index++) {
    if (items[index] === 0) {
      continue;
    }
    count = 1;
  }
  return count;
}
export const probe = (): unknown => skipItem([0, 1]);
