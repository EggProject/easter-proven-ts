import { applyDiscount, lineTotal, parsePrice, parseQuantity, roundCents } from "@/lib/cart";

/**
 * The total of the cart line a query describes.
 * @param {URLSearchParams} query - The query of the request.
 * @returns {number} The total, rounded to cents.
 */
const totalOf = (query: Readonly<URLSearchParams>): number => {
  const price = parsePrice(Number(query.get("price")));
  const quantity = parseQuantity(Number(query.get("quantity")));
  const discount = parsePrice(Number(query.get("discount") ?? "0"));
  return roundCents(applyDiscount(lineTotal(price, quantity), discount));
};

/**
 * Backend route: query values are untrusted. The parse functions of the cart prove the contracts at build time and reject bad input with a RangeError; the handler answers 400.
 * @param {Request} request - The request.
 * @returns {Response} The total, or the reason the input is rejected.
 */
const GET = (request: Request): Response => {
  const badRequest = 400;
  const url = new URL(request.url);
  try {
    return Response.json({ total: totalOf(url.searchParams) });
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
