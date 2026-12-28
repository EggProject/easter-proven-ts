// These functions end when the code that they get adds nothing to the list, and nobody can
// prove that here: a callback from outside and a method behind an interface can hold it.
interface Printer {
  print(line: string): void;
}

export function each(names: readonly string[], use: (name: string) => void): void {
  for (const name of names) {
    use(name);
  }
}

export function printAll(names: readonly string[], printer: Printer): void {
  for (const name of names) {
    printer.print(name);
  }
}
