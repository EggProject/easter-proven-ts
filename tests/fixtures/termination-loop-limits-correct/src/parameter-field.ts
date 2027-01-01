export function parameterField(queue: { readonly waiting: string[] }): number {
  while (queue.waiting.length > 0) {
    queue.waiting.shift();
  }
  return 1;
}
export const probe = (): unknown => parameterField({ waiting: ["a"] });
