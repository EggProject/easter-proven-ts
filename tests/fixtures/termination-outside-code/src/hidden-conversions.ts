// A conversion runs code of the project behind the type of a text or a number: any or a
// parameter hides the object. No name of the loop shows that this code makes the list
// longer, and the emitted code stops the loop.

const listByAny: number[] = [1];
const loudByAny = {
  toString(): string {
    listByAny.push(1);
    return "a";
  },
  valueOf(): number {
    listByAny.push(1);
    return 0;
  },
};
export function readByAny(): string {
  const hidden: any = loudByAny;
  let name: string = "";
  name = hidden;
  let last = "";
  for (const value of listByAny) {
    last = `${name}${value}`;
  }
  return last;
}

const listByParameter: number[] = [1];
const loudByParameter = {
  toString(): string {
    listByParameter.push(1);
    return "";
  },
};
function describe(from: readonly number[], name: string): string {
  let text = "";
  for (const value of from) {
    text = `${name}${value}`;
  }
  return text;
}
function describeByIndex(from: readonly number[], name: string): string {
  let text = "";
  for (let index = 0; index < from.length; index++) {
    text = `${name}${index}`;
  }
  return text;
}
export function describeByParameter(): string {
  return describe(listByParameter, loudByParameter as unknown as string);
}
export function describeIndexByParameter(): string {
  return describeByIndex(listByParameter, loudByParameter as unknown as string);
}
