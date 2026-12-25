const sharedBox: { price: number } = { price: 1 };
changeSharedBox(1);
const sharedPrice: SharedPrice = { price: sharedBox.price };
