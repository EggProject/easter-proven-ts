// A function that a parameter holds. Only this file can call the helpers, and every call
// writes the function there or names one of this file.
const each = (names: readonly string[], use: (name: string) => void): void => {
  for (const name of names) {
    use(name);
  }
};

function run(use: () => number): number {
  return use();
}

const one = (): number => 1;

export function lettersOfAll(groups: readonly string[][]): number {
  let letters = 0;
  for (const names of groups) {
    each(names, (name: string): void => {
      letters += name.length;
    });
  }
  return letters;
}

export function copyOf(names: readonly string[]): readonly string[] {
  const copy: string[] = [];
  each(names, (name: string): void => {
    copy.push(name);
  });
  return copy;
}

export function countOf(names: readonly string[]): number {
  let count = 0;
  for (const name of names) {
    count += run(one) + name.length;
  }
  return count;
}

export const probe = (): number => lettersOfAll([["a", "bc"]]) + copyOf(["a"]).length + countOf(["a"]);
