// A step of an iterator that the library makes over a list of the program.
export function run(names: string[]): void {
  const steps = Iterator.from([names]);
  const step = steps.next();
  if (step.done !== true) {
    for (const name of names) {
      step.value.push(name);
    }
  }
}
