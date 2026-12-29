type Queue = { readonly waiting: string[] };
export function fieldVariableChanges(start: Queue): number {
  let queue = start;
  while (queue.waiting.length > 0) {
    queue.waiting.shift();
    queue = { waiting: ["a"] };
  }
  return 1;
}
export const probe = (): unknown => fieldVariableChanges({ waiting: ["a"] });
