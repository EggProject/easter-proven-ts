export function turnedAround(given: readonly number[]): number {
  const queue: number[] = [...given];
  let rounds = 0;
  let next: number | undefined = queue.shift();
  while (undefined !== next) {
    rounds = 1;
    next = queue.shift();
  }
  return rounds;
}

export function negated(given: readonly number[]): void {
  const queue: number[] = [...given];
  while (!(queue.length === 0 || given.length === 7)) {
    queue.pop();
  }
}

export function notBelow(given: readonly number[]): void {
  const queue: number[] = [...given];
  while (!(queue.length <= 0)) {
    queue.pop();
  }
}

export function filled(): number[] {
  const values: number[] = [];
  while (!(values.length >= 3)) {
    values.push(1);
  }
  return values;
}

export function longestList(): void {
  const values: number[] = [];
  while (values.length < 4_294_967_295) {
    values.push(1);
  }
}

export function positions(text: string): number {
  let at: number = text.indexOf("a");
  while (-1 !== at) {
    at = text.indexOf("a", at + 1);
  }
  at = text.indexOf("b");
  while (!(at < 0)) {
    at = text.indexOf("b", at + 1);
  }
  return 0;
}
