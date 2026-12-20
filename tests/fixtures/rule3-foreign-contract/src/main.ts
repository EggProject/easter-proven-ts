// The helper is not exported from the package entry point; a deep relative
// import reaches it anyway, so the plugin must reject the use (CP020).
import type { Contract } from "../../../../packages/types/internal";

// Application code must not declare its own contracts, and a predicate is
// never copied into the output, so this injection attempt is rejected.
type Evil = Contract<number, "value > 0 || (globalThis.pwned = 1, true)">;

export function useEvil(value: Evil): Evil {
  return value;
}
