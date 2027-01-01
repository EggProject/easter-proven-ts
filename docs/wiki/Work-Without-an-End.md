How to write work that has no end on purpose, such as the main loop of a server, and what to write when a loop waits for something from outside.

The plugin proves that every function ends. A loop, a recursion or the reading of an iterable without that proof stops the build with `CP100` or `CP200`. This page has the two forms to write in its place, and the steps of a person whose build has stopped.

## Which form

```mermaid
flowchart TD
  A["The build says that a loop is not proven to end"] --> B{"Is the work meant to go on until somebody stops the program?"}
  B -->|"yes: the main loop of a server or a worker"| C["runForever"]
  B -->|no| D{"Does each round wait for something from outside?"}
  D -->|"yes: a stream, a queue, another try"| E["A for loop with a limit, and an Error behind it"]
  D -->|no| F{"Does a number, a text or a list get nearer to a limit in each round, or does the round go on to a part of a value?"}
  F -->|yes| G["Test this value in the condition of the loop"]
  F -->|no| H["The loop is wrong: find the round that changes nothing, and repair it"]
  B -->|"the task does not say it"| I["Leave the build red and ask"]
  C --> J["Run npx ttsc check"]
  E --> J
  G --> J
  H --> J
```

Whether work is meant to go on stands in the task and not in the code. An agent that cannot find it there asks, and does not choose `runForever` to get a green build: a loop that hangs by mistake then hangs without a message.

## Work that goes on

`runForever` of `@easter-proven-ts/types` calls a function, waits for its `Promise` and calls it again:

```ts
export async function takeOrders(
  nextOrder: () => Promise<Order>,
  book: (order: Order) => Promise<void>,
): Promise<never> {
  return await runForever(async (): Promise<void> => {
    await book(await nextOrder());
  });
}
```

- **It adds no pause.** Each path on which a round ends needs an `await` of something from outside: the next order, a request, a timer. Without one the next round starts before a timer or a request gets its turn, and the rest of the program stands still. The build reports it: [A round of `runForever` waits for nothing](https://github.com/EggProject/easter-proven-ts/wiki/Reading-an-Error#a-round-of-runforever-waits-for-nothing).
- **It handles no error.** When a round throws, no further round runs, and the `Promise` of `runForever` is rejected with the same error. This is the only way in which it ends.
- **A round has to end** like every other function: a loop in it needs its own proof.
- **No code runs behind it,** so write `return await runForever(...)` in a function that returns a value. A call that is only awaited is `TS2355` or `TS2366` there, and `TS2534` in a function that returns `Promise<never>`.

The other names of the library are types and vanish from the JavaScript. `runForever` is a function, so the program loads the library when it runs: without a bundler the library belongs into `dependencies`. It has one file for `import` and one for `require`, so every setting of `module` works, in a package with `"type": "module"` and in one without it.

## Work that goes on after an error

The first error ends `runForever`. When the work has to go on, the round catches the error, reports it and waits:

```ts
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
```

Without the timer, a queue that refuses at once gets the next request at once, as often as the processor can.

## A loop that waits for something from outside

Nobody can prove that a stream, a queue or a server ever says that it is done, because its answers can go on without an end. So the loop counts its rounds, and an `Error` stands behind it:

```ts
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
```

Take a limit that correct work never reaches. A `break` at the limit in place of the `Error` hides that the work is not complete.

## An order service whose build stops

A shop has a service that takes orders from a queue for as long as it runs. Its main loop is a `for (;;)`:

```ts
export async function takeOrders(
  nextOrder: () => Promise<Order>,
  book: (order: Order) => Promise<void>,
): Promise<void> {
  for (;;) {
    await book(await nextOrder());
  }
}
```

The build stops:

```text
[CP200] Contract not proven for end of the for loop in takeOrders.
  at:          src/endless-service.ts:14
  function:    takeOrders
  obligation:  end of the for loop
  condition:   that every run of the loop ends
  hypotheses:  (none)
  reason:      every round waits for something outside the loop, and nothing shows that it comes: the input can be endless
  suggestion:  limit the rounds, for example: for (let parts = 0; parts < 1000; parts++) { ... } throw new Error("The work did not end within 1000 parts."); work that is endless on purpose is written with runForever of @easter-proven-ts/types
```

It stops at a second loop too, which reads one order in parts until the last one. The steps of the person who has to decide:

1. **Open the line behind `at` in the message.** `reason` says why the end is not proven, and `suggestion` names both forms.
2. **Decide for each loop whether it is meant to go on.** The main loop is: the service has to take every order that will ever come. The reading of one order is not: an order has a last part.
3. **The main loop:** move its body into the callback of `runForever`, as in `takeOrders` above.
4. **Decide what an error does to the service.** Either the service ends, and what started it starts it again. Or the round reports the error and goes on after a pause.
5. **The reading of one order:** decide how many parts an order can have at most, and write this limit into the loop, with an `Error` behind it.
6. **Run `npx ttsc check`.** Exit code 0 is a success. The warning [CP201](https://github.com/EggProject/easter-proven-ts/wiki/Reading-an-Error#cp201) at each `await` stays, because the queue may never answer; nobody has to do anything for it.

When step 2 or step 5 has no answer, the build stays red until somebody knows it.

## What does not help

- A limit that is not finite, such as `Infinity`.
- A flag that is changed only by code that runs later, in a loop without an `await`: that code never gets its turn.
- `await undefined` or `await Promise.resolve()` in a round: they let no timer and no request run, so the round is [`CP200`](https://github.com/EggProject/easter-proven-ts/wiki/Reading-an-Error#a-round-of-runforever-waits-for-nothing). The same holds for `await source.next?.()` where `next` can be missing, so write `await (source.next?.() ?? sleep(10))`, and for a `Promise` that was made in front of the rounds, also one in a parameter: after the first round it is settled. Ask for a new one in each round, as `nextOrder()` does.
- A round that waits for another `runForever`: it never ends. One `runForever` for each piece of work, started beside each other, passes.
- `runForever` handed to another function, or a round that is given by its name: the round has to stand in the call.
- A function of your own with the name `runForever`: only the one of the library counts.

Sources: [the wrong service](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/endless-service.ts), [the repaired one](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/endless-service.ts), [a run of `runForever`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/termination-run-forever-runtime/expect.json), its code for [`import`](https://github.com/EggProject/easter-proven-ts/blob/main/packages/types/index.mjs) and for [`require`](https://github.com/EggProject/easter-proven-ts/blob/main/packages/types/index.js).
