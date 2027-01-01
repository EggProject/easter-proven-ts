export function fieldOtherObject(
  queue: { readonly waiting: string[] },
  other: { readonly waiting: string[] },
): number {
  while (queue.waiting.length > 0) {
    other.waiting.shift();
  }
  return 1;
}
export const probe = (): unknown => fieldOtherObject({ waiting: ["a"] }, { waiting: [] });
