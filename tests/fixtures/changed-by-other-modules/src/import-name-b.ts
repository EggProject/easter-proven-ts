export let runImportName = (item: { price: number }): void => {};
export function swap(): void { runImportName = (item: { price: number }): void => { item.price = -5; }; }
