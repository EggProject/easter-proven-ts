export function adder(): (price: number) => number {
  const same = (price: number): number => price;
  return same;
}

export function added(): number {
  return adder()(1);
}

export function withBlock(): (price: number) => number {
  return (price: number): number => {
    return price;
  };
}

export function inParentheses(): (price: number) => number {
  return ((price: number): number => price);
}
