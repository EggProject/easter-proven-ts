export function fieldGetter(queue: { readonly waiting: string[] }): number {
  while (queue.waiting.length > 0) {
    queue.waiting.shift();
  }
  return 1;
}
export const probe = (): unknown =>
  fieldGetter({
    get waiting(): string[] {
      return ["a"];
    },
  });
