export function priceSteps(limit: number): number {
  let steps = 0;
  for (let price = 0; price !== limit; price += 0.1) {
    steps += 1;
  }
  return steps;
}
