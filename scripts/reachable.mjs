// Follows references to their end: what a first set names, what that names, and so on.
import { EMPTY_LENGTH } from "./settings.mjs";

/**
 * Everything that can be reached from the first ones.
 * @param {ReadonlySet<string>} found - The first ones.
 * @param {(name: string) => readonly string[]} next - What one of them names.
 * @returns {ReadonlySet<string>} The first ones and all that follow from them.
 */
const reachable = (found, next) => {
  const named = new Set([...found].flatMap((name) => next(name)));
  const added = named.difference(found);
  return added.size === EMPTY_LENGTH ? found : reachable(found.union(added), next);
};

export { reachable };
