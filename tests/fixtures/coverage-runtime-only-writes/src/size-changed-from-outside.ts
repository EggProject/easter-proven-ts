// A setter of another program can add to the list that a loop reads.
export function count(from: number[], counter: { count: number }): void {
  for (const value of from) {
    counter.count = value;
  }
}

// Another program can give one list twice.
export function copy(values: readonly number[], target: number[]): void {
  for (const value of values) {
    target.push(value);
  }
}
