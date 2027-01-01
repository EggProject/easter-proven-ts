// The type of each value below comes from an assertion, so it can be an object of
// another program: its indexOf never says -1, its toString gives a longer text each
// time, and its iterator has no end.

export function countSpaces(value: unknown): number {
  const text = value as string;
  let count = 0;
  let position = -1;
  while ((position = text.indexOf(" ", position + 1)) !== -1) {
    count += 1;
  }
  return count;
}

export function countSpacesInAFor(value: unknown): number {
  const text = value as string;
  let count = 0;
  for (let position = text.indexOf(" "); position !== -1; position = text.indexOf(" ", position + 1)) {
    count += 1;
  }
  return count;
}

export function countWords(value: unknown): number {
  const text = value as string;
  const word = /[a-z]+/g;
  let count = 0;
  for (let found = word.exec(text); found !== null; found = word.exec(text)) {
    count += 1;
  }
  return count;
}

export function countLetters(value: unknown, counter: { count: number }): void {
  const text = value as string;
  for (const letter of text) {
    counter.count = letter.length;
  }
}

export function countMatches(value: unknown, counter: { count: number }): void {
  const text = value as string;
  for (const found of text.matchAll(/[a-z]+/g)) {
    counter.count = found.length;
  }
}

export function countBytes(value: unknown, counter: { count: number }): void {
  const bytes = value as Uint8Array;
  for (const byte of bytes) {
    counter.count = byte;
  }
}

export function countParts(
  value: string | readonly string[],
  counter: { count: number },
): void {
  for (const part of value) {
    counter.count = part.length;
  }
}

export function countLettersOrNothing(
  text: string | undefined,
  counter: { count: number },
): void {
  for (const letter of text ?? "") {
    counter.count = letter.length;
  }
}

export function placesOf(value: unknown, counter: { count: number }): void {
  const read = <Text extends string>(text: Text): void => {
    for (const match of text.matchAll(/a/g)) {
      counter.count = match.index;
    }
  };
  read(value as string);
}
