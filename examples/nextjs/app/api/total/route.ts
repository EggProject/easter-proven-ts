import {
  addItem,
  applyDiscount,
  emptyCart,
  firstLineTotal,
  lookupPrice,
  parseItem,
  parsePrice,
  roundCents,
} from "@/lib/cart";
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

/**
 * The total of the cart line a query describes. The query is borrowed, so it is read before the first await: the rest of the function runs after it returned its promise (CP402 otherwise).
 * @param query - The query of the request.
 * @returns The total, rounded to cents.
 */
const totalOf = async (query: Readonly<URLSearchParams>): Promise<PositiveOrZeroNumber> => {
  const priceText = query.get("price");
  const quantityText = query.get("quantity");
  const discountText = query.get("discount") ?? "0";
  const price = await lookupPrice(Promise.resolve(Number(priceText)));
  const item = parseItem("line", price, Number(quantityText));
  const discount = parsePrice(Number(discountText));
  const line = firstLineTotal(addItem(emptyCart(), item));
  return roundCents(applyDiscount(line, discount));
};

/**
 * Backend route: query values are untrusted. The parse functions of the cart prove the contracts at build time and reject bad input with a RangeError; the handler answers 400.
 * @param request - The request.
 * @returns The total, or the reason the input is rejected.
 */
const GET = async (request: Request): Promise<Response> => {
  const badRequest = 400;
  const url = new URL(request.url);
  try {
    return Response.json({ total: await totalOf(url.searchParams) });
  } catch (error) {
    if (!(error instanceof RangeError)) {
      throw error;
    }
    return Response.json({ error: error.message }, { status: badRequest });
  }
};

export { GET };

// Next.js reads the route segment configuration only from a direct export const; it rejects a re-export.
export const dynamic = "force-dynamic";
