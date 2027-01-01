// The key of the access is the name of a method of the list that the loop reads.
export function run(prices: number[], key: "push" | "unshift"): number {
  let sum = 0;
  for (const price of prices) {
    prices[key](price);
    sum = sum + 1;
  }
  return sum;
}
