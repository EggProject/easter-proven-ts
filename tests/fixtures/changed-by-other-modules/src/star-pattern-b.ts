export let runStarPattern = (item: { price: number }): void => {};
export function swap(): void { ({ runStarPattern } = { runStarPattern: (item: { price: number }): void => { item.price = -5; } }); }
