// Another program reaches a list of the module by an export specifier, and adds to it with a setter while the loop reads it.
interface Box { value: number }

const plain: number[] = [1];
export { plain };
export function readPlain(box: Box): void {
  for (const value of plain) {
    box.value = value;
  }
}

const renamed: number[] = [1];
export { renamed as other };
export function readRenamed(box: Box): void {
  for (const value of renamed.values()) {
    box.value = value;
  }
}

const quoted = new Set<number>([1]);
export { quoted as "a text" };
export function readQuoted(box: Box): void {
  quoted.forEach((value: number): void => {
    box.value = value;
  });
}

const shorthand: number[] = [1];
export const shop = { shorthand };
export function readShorthand(box: Box): void {
  for (const value of shorthand) {
    box.value = value;
  }
}
