export function fieldReplaced(queue: { waiting: string[] }): number {
  while (queue.waiting.length > 0) {
    queue.waiting.shift();
    queue.waiting = ["a"];
  }
  return 1;
}
export const probe = (): unknown => fieldReplaced({ waiting: ["a"] });
