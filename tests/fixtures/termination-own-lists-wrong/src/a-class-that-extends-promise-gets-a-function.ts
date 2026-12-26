// A class that extends Promise gets a function.
class Job extends Promise<number> {}
export function read(
  all: ReadonlySet<number>,
  run: (resolve: (value: number) => void) => void,
): void {
  for (const item of all) {
    void new Job(run);
  }
}
