interface Order {
  readonly name: string;
}

interface Part {
  readonly text: string;
  readonly isLast: boolean;
}

export async function takeOrders(
  nextOrder: () => Promise<Order>,
  book: (order: Order) => Promise<void>,
): Promise<void> {
  for (;;) {
    await book(await nextOrder());
  }
}

export async function readOrder(nextPart: () => Promise<Part>): Promise<string> {
  let text: string = "";
  for (;;) {
    const part: Part = await nextPart();
    text += part.text;
    if (part.isLast) {
      return text;
    }
  }
}
