class Queue {
  constructor(readonly items: number[]) {}
  add(value: number): void {
    this.items.push(value);
  }
}
export function methodPushes(queue: Queue): number {
  let n = 0;
  for (const item of queue.items) {
    queue.add(item);
  }
  return n;
}
export const probe = (): number => methodPushes(new Queue([1]));
