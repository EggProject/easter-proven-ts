// The values come from outside, so only the emitted checks stop a wrong one. Each arrow function ends where what the function around it returns ends.
type Change = (price: number) => number;

export function wrongResult(text: string): Change {
  return (_price: number): number => JSON.parse(text) as number;
}

export const wrongResultOfThree =
  (text: string): ((first: number) => Change) =>
  (_first: number): Change =>
  (_second: number): number => JSON.parse(text) as number;

export const wrongMiddle =
  (text: string): ((first: number) => Change) =>
  (_first: number): Change =>
    text === "" ? (price: number): number => price : (JSON.parse(text) as Change);

export function wrongFunction(text: string): Change {
  return text !== "" ? (JSON.parse(text) as Change) : (price: number): number => price;
}

export const wrongFunctionLater = async (text: string): Promise<Change> =>
  text !== "" ? (JSON.parse(text) as Change) : (price: number): number => price;

export const wrongPromise =
  (text: string): ((price: number) => Promise<number>) =>
  async (_price: number): Promise<number> => JSON.parse(text) as number;
