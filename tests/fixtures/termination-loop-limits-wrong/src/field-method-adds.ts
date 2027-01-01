class Queue {
  readonly waiting: string[] = ["a"];
  more(): void {
    this.waiting.push("a");
  }
}
export function fieldMethodAdds(queue: Queue): number {
  while (queue.waiting.length > 0) {
    queue.waiting.shift();
    queue.more();
  }
  return 1;
}
export const probe = (): unknown => fieldMethodAdds(new Queue());
