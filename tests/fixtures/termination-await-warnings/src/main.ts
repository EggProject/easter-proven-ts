import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// Every await is a place where the program goes on only when a Promise settles.
// That it settles is not proven, so each one is a warning (CP201), and the build
// does not fail for it. The values after the await are proven as always.
async function lookupPrice(price: PositiveOrZeroNumber): Promise<PositiveOrZeroNumber> {
  return price;
}

export async function discounted(
  price: PositiveOrZeroNumber,
  discount: PositiveOrZeroNumber,
): Promise<PositiveOrZeroNumber> {
  const current = await lookupPrice(price);
  return discount >= current ? 0 : current - discount;
}

// Two awaits in one line are two warnings.
export async function lowest(
  first: PositiveOrZeroNumber,
  second: PositiveOrZeroNumber,
): Promise<PositiveOrZeroNumber> {
  return Math.min(await lookupPrice(first), await lookupPrice(second));
}

class Shop {
  async price(price: PositiveOrZeroNumber): Promise<PositiveOrZeroNumber> {
    return await lookupPrice(price);
  }
}

export const shopPrice = async (price: PositiveOrZeroNumber): Promise<PositiveOrZeroNumber> =>
  await new Shop().price(price);

async function* prices(): AsyncGenerator<number> {
  yield 1;
  yield 2;
}

// A for await waits in every round.
export async function counted(): Promise<number> {
  let count = 0;
  for await (const price of prices()) {
    count = count + price;
  }
  return count;
}

const resource = {
  async [Symbol.asyncDispose](): Promise<void> {},
};

// An await using waits at the end of its block.
export async function disposed(): Promise<PositiveOrZeroNumber> {
  await using held = resource;
  return held === resource ? 1 : 0;
}

export async function disposedInALoop(): Promise<number> {
  let count = 0;
  for (await using held of [resource, resource]) {
    count = held === resource ? 1 : 0;
  }
  return count;
}

// Only the function of the library with this name never settles on purpose.
async function runForever(): Promise<PositiveOrZeroNumber> {
  return 3;
}

export async function ownName(): Promise<PositiveOrZeroNumber> {
  return await runForever();
}

// An async generator awaits what it yields and returns, and each value of another
// generator. A number, as prices yields it, has no Promise to wait for.
async function* announced(): AsyncGenerator<number, number> {
  yield lookupPrice(1);
  yield* prices();
  return lookupPrice(5);
}

export async function announcedPrices(): Promise<number> {
  let sum = 0;
  for await (const price of announced()) {
    sum = sum + price;
  }
  return sum;
}

// The await of a module, outside every function.
const loaded: PositiveOrZeroNumber = await lookupPrice(4);

export default {
  announcedPrices,
  counted,
  discounted,
  disposed,
  disposedInALoop,
  loaded,
  lowest,
  ownName,
  shopPrice,
};
