export let runImportStar = (item: { price: number }): void => {};
export function swap(): void { runImportStar = (item: { price: number }): void => { item.price = -5; }; }
