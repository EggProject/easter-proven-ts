// One call of the helper gives a function that adds to the list of the traversal, or one that
// can have any value.
const waiting: string[] = ["a"];
let later: () => void = (): void => {};

function runForTwo(use: () => void): void {
  for (const name of waiting) {
    use();
    void name;
  }
}

function runForAnother(use: () => void): void {
  for (const name of waiting) {
    use();
    void name;
  }
}

function runForAssigned(use: () => void): void {
  for (const name of waiting) {
    use();
    void name;
  }
}

export function harmless(): void {
  runForTwo((): void => {});
}

export function adding(): void {
  runForTwo((): void => {
    waiting.push("b");
  });
}

export function given(use: () => void): void {
  runForAnother(use);
  runForAnother((): void => {});
}

export function setLater(use: () => void): void {
  later = use;
}

export function assigned(): void {
  runForAssigned(later);
}

export const probe = (): void => adding();
