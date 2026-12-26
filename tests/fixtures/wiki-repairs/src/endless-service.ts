import { runForever } from "@easter-proven-ts/types";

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
): Promise<never> {
  return await runForever(async (): Promise<void> => {
    await book(await nextOrder());
  });
}

export async function takeOrdersAfterErrors(
  nextOrder: () => Promise<Order>,
  book: (order: Order) => Promise<void>,
  report: (error: unknown) => Promise<void>,
): Promise<never> {
  return await runForever(async (): Promise<void> => {
    try {
      await book(await nextOrder());
    } catch (error) {
      await report(error);
      await new Promise<void>((resolve: () => void): void => {
        setTimeout(resolve, 1000);
      });
    }
  });
}

export async function readOrder(nextPart: () => Promise<Part>): Promise<string> {
  let text: string = "";
  for (let parts = 0; parts < 1000; parts++) {
    const part: Part = await nextPart();
    text += part.text;
    if (part.isLast) {
      return text;
    }
  }
  throw new Error("The order did not end within 1000 parts.");
}
