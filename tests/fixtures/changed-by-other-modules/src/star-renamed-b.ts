let hidden = (item: { price: number }): void => {};
export { hidden as runStarRenamed };
export function swap(): void { hidden = (item: { price: number }): void => { item.price = -5; }; }
