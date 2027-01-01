interface Item {
  price: number;
}

interface Cart {
  first?: Item;
}

const saved: Item[] = [];
const later: (() => void)[] = [];

export function keeper(): () => void {
  const cart: Cart = {};

  return (): void => {
    const item: Item = { price: 1 };

    cart.first = item;
    later.push((): void => {
      if (cart.first !== undefined) {
        cart.first.price = 4;
      }
    });
    saved.push(item);
  };
}

export function priceAfterTheFurtherFunction(): number {
  for (const callback of [...later]) {
    callback();
  }

  return saved[0]?.price ?? 0;
}
