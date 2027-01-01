export function countDown(count: number): number {
  return count === 0 ? 0 : countDown(count - 1);
}
