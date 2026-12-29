// These conditions name a list or a variable, and stay true.
export function comparedTwice(): void {
  const queue: number[] = [1];
  let next: number | undefined = queue.shift();
  while ((next !== undefined) !== undefined) {
    next = queue.shift();
  }
}

export function whileEmpty(): void {
  const queue: number[] = [];
  while (!(queue.length !== 0)) {
    queue.pop();
  }
}

export function eitherSide(): void {
  const queue: number[] = [1];
  while (queue.length !== 0 || queue.length === 0) {
    queue.pop();
  }
}

export function withoutNumber(): void {
  const values: number[] = [];
  const limit: number = NaN;
  while (!(values.length >= limit)) {
    values.push(1);
  }
}

// No list is that long.
export function longerThanList(): number {
  const values: number[] = [];
  while (values.length < 4_294_967_296) {
    values.push(1);
  }
  return values.length;
}
