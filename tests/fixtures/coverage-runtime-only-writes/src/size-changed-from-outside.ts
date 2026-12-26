// A setter of another program can add to the list that a loop reads.
export function count(from: number[], counter: { count: number }): void {
  for (const value of from) {
    counter.count = value;
  }
}
