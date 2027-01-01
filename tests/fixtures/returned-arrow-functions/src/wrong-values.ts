// The values come from outside, so only the emitted checks stop a wrong one. What the outermost function returns ends with an arrow function, so two closing texts belong at the same place.
type Change = (price: number) => number;

export function wrongResult(text: string): Change {
  return (_price: number): number => encodeURIComponent(text);
}

export const wrongResultOfThree =
  (text: string): ((first: number) => Change) =>
  (_first: number): Change =>
  (_second: number): number => encodeURIComponent(text);

export const wrongMiddle =
  (text: string): ((first: number) => Change) =>
  (_first: number): Change =>
    text === "" ? (price: number): number => price : decodeURIComponent(text);

export function wrongFunction(text: string): Change {
  return text !== "" ? decodeURIComponent(text) : (price: number): number => price;
}

export const wrongFunctionLater = async (text: string): Promise<Change> =>
  text !== "" ? decodeURIComponent(text) : (price: number): number => price;

export const wrongPromise =
  (text: string): ((price: number) => Promise<number>) =>
  async (_price: number): Promise<number> => encodeURIComponent(text);

// The functions of the browser give a text, so these declarations are wrong.
declare function decodeURIComponent(text: string): Change;
declare function encodeURIComponent(text: string): number;
