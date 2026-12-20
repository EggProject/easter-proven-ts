import { addItem, applyDiscount, emptyCart, firstLineTotal, parseItem, parsePrice, roundCents } from "@/lib/cart";

/**
 * The total of the cart line a query describes.
 * @param query - The query of the request.
 * @returns The total, rounded to cents.
 */
const totalOf = (query: Readonly<URLSearchParams>): number => {
  const item = parseItem("line", Number(query.get("price")), Number(query.get("quantity")));
  const discount = parsePrice(Number(query.get("discount") ?? "0"));
  const line = firstLineTotal(addItem(emptyCart(), item));
  return roundCents(applyDiscount(line, discount));
};

/**
 * Backend route: query values are untrusted. The parse functions of the cart prove the contracts at build time and reject bad input with a RangeError; the handler answers 400.
 * @param request - The request.
 * @returns The total, or the reason the input is rejected.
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
