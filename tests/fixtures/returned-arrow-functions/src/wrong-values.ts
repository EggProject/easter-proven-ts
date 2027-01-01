// The values come from outside, so only the emitted checks stop a wrong one: read is a function of a caller in JavaScript. What the outermost function returns ends with an arrow function, so two closing texts belong at the same place.
type Change = (price: number) => number;

export function wrongResult(text: string): Change {
  return (_price: number): number => JSON.parse(text) as number;
}

export const wrongResultOfThree =
  (text: string): ((first: number) => Change) =>
  (_first: number): Change =>
  (_second: number): number => JSON.parse(text) as number;

export const wrongMiddle =
  (text: string, read: () => Change): ((first: number) => Change) =>
  (_first: number): Change =>
    text === "" ? (price: number): number => price : read();

export function wrongFunction(text: string, read: () => Change): Change {
  return text !== "" ? read() : (price: number): number => price;
}

export const wrongFunctionLater = async (text: string, read: () => Change): Promise<Change> =>
  text !== "" ? read() : (price: number): number => price;

export const wrongPromise =
  (text: string): ((price: number) => Promise<number>) =>
  async (_price: number): Promise<number> => JSON.parse(text) as number;
