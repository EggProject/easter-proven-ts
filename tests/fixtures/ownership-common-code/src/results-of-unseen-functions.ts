import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Question {
  url: string;
  headers: string[];
}
interface Answer {
  status: number;
}
interface Client {
  send(question: Question): Answer;
  later(question: Question): Promise<Answer>;
}

export function status(client: Client): number {
  const question: Question = { url: "a", headers: [] };
  const answer = client.send(question);
  return answer.status;
}

export async function statusLater(
  client: Client,
  question: Question,
): Promise<number> {
  const answer = await client.later(question);
  return answer.status;
}

// The closest wrong program: the argument itself is used after the call that
// could keep it.
export function asked(client: Client): number {
  const question: Question = { url: "a", headers: [] };
  const answer = client.send(question);
  return answer.status + question.headers.length;
}

interface Priced {
  price: PositiveOrZeroNumber;
}
interface Shop {
  same(priced: Priced): Priced;
}

// The result can be the argument, so nothing is known about its field.
export function resultRead(shop: Shop): PositiveOrZeroNumber {
  const priced: Priced = { price: 5 };
  return shop.same(priced).price - 5;
}
