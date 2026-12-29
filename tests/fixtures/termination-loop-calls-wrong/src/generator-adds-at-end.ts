function* parts(items: string[]): Generator<string, void> {
  try {
    yield "a";
  } finally {
    items.push("b");
  }
}
export function generatorAddsAtEnd(items: string[]): number {
  let last = 0;
  for (const item of items) {
    for (const part of parts(items)) {
      last = part.length + item.length;
      break;
    }
  }
  return last;
}
export const probe = (): unknown => generatorAddsAtEnd(["a"]);
