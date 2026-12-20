import { applyDiscount, lineTotal, roundCents } from "../../../lib/cart";

// Backend route: query values are untrusted. The entry checks of the cart
// functions reject them (ContractViolation), and the handler answers 400.
export function GET(request: Request): Response {
  const url = new URL(request.url);
  const price = Number(url.searchParams.get("price"));
  const qty = Number(url.searchParams.get("qty"));
  const discount = Number(url.searchParams.get("discount") ?? "0");
  try {
    const total = roundCents(applyDiscount(lineTotal(price, qty), discount));
    return Response.json({ total });
  } catch (error) {
    if (error instanceof Error && error.name === "ContractViolation") {
      return Response.json({ error: error.message }, { status: 400 });
    }
    throw error;
  }
}

export const dynamic = "force-dynamic";
