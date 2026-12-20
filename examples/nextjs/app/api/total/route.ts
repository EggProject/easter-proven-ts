import { applyDiscount, lineTotal, parsePrice, parseQuantity, roundCents } from "../../../lib/cart";

// Backend route: query values are untrusted. The parse functions of the cart
// prove the contracts at build time and reject bad input with a RangeError;
// the handler answers 400.
export function GET(request: Request): Response {
  const url = new URL(request.url);
  try {
    const price = parsePrice(Number(url.searchParams.get("price")));
    const quantity = parseQuantity(Number(url.searchParams.get("quantity")));
    const discount = parsePrice(Number(url.searchParams.get("discount") ?? "0"));
    const total = roundCents(applyDiscount(lineTotal(price, quantity), discount));
    return Response.json({ total });
  } catch (error) {
    if (error instanceof RangeError) {
      return Response.json({ error: error.message }, { status: 400 });
    }
    throw error;
  }
}

export const dynamic = "force-dynamic";
