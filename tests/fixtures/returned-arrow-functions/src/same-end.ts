// Every arrow function here has an expression as its body and stands at the end of what a function returns, so the closing texts of their emitted checks belong at the same place.
type Change = (price: number) => number;

export function inAReturn(): Change {
  return (price: number): number => price;
}

export const inAnArrowFunction = (): Change => (price: number): number => price;

export const threeLevels =
  (first: number): ((second: number) => Change) =>
  (second: number): Change =>
  (third: number): number => first * 100 + second * 10 + third;

export function inBothBranches(isDoubled: boolean): Change {
  return isDoubled ? (price: number): number => price * 2 : (price: number): number => price;
}

export const afterACondition = (isDoubled: boolean): Change =>
  isDoubled ? (price: number): number => price * 2 : (price: number): number => price;

export async function laterInAReturn(): Promise<Change> {
  return (price: number): number => price;
}

export const later = async (): Promise<Change> => (price: number): number => price;

export const ofAPromise = (): ((price: number) => Promise<number>) => async (price: number): Promise<number> => price;

export const withoutAResultToCheck = (): ((price: number) => unknown) => (price: number): unknown => price;

class Till {
  get change(): Change {
    return (price: number): number => price;
  }
  changeOf(): Change {
    return (price: number): number => price;
  }
}

export const till = new Till();
