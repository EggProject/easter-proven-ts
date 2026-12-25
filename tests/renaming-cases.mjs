// The cases of tests/renaming.test.mjs. scripts/steps.mjs reads them too, because each case is a step of its own.
/**
 * A fixture, the identifier renamed in it and the names it gets.
 * @typedef {{ readonly fixture: string, readonly renamedIdentifier: string, readonly otherNames: readonly string[] }} RenamingCase
 */

/**
 * The renamed identifiers: in cp200-unsupported renaming quantity to units once turned a disproof into an exhausted resource limit; in objects-wrong price is a field of an object type, read through objects, spreads and literals; in loops-wrong and loops-unproven total and down are the state of loops, in the candidates of Houdini, the clauses for Spacer and the unrolled counterexamples; in ownership-errors item is the variable moved, borrowed, stored, returned and captured in every ownership diagnostic; in ownership-captures-wrong cart is the variable a function that runs later captures and the function uses afterwards; in async-wrong current is the value await gives, a constant of the resolved type of the callee, in two of the disproved returns.
 * @type {readonly RenamingCase[]}
 */
const renamingCases = [
  {
    fixture: "cp200-unsupported",
    otherNames: ["qty", "units", "count", "amount", "numberOfItemsInTheShoppingCartOfTheCustomer"],
    renamedIdentifier: "quantity",
  },
  {
    fixture: "objects-wrong",
    otherNames: ["cost", "amount", "total", "unitPriceBeforeAnyDiscount"],
    renamedIdentifier: "price",
  },
  {
    fixture: "loops-wrong",
    otherNames: ["sum", "accumulated", "runningTotalOfAllPrices"],
    renamedIdentifier: "total",
  },
  {
    fixture: "loops-unproven",
    otherNames: ["second", "lower", "decreasingCounterOfMatchedValues"],
    renamedIdentifier: "down",
  },
  {
    fixture: "ownership-errors",
    otherNames: ["product", "entry", "purchasedArticleOfTheCustomer"],
    renamedIdentifier: "item",
  },
  {
    fixture: "ownership-captures-wrong",
    otherNames: ["basket", "order", "shoppingBasketOfTheCustomer"],
    renamedIdentifier: "cart",
  },
  {
    fixture: "async-wrong",
    otherNames: ["resolvedPrice", "now", "priceTheServiceAnsweredWith"],
    renamedIdentifier: "current",
  },
];

export { renamingCases };
