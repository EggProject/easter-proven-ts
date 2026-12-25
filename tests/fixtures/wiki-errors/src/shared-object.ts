export const shared: { price: number } = { price: 1 };

export function giveOwn(): { price: number } {
  return shared;
}
