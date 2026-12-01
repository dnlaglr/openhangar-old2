import { expect, it } from "vitest";
import { writer } from "./writer";

it("sends input in order, batching what arrives while a write is in flight", async () => {
  const sent: string[] = [];
  const write = writer(async (data) => {
    sent.push(new TextDecoder().decode(data));
  });

  const first = write("l");
  write("s");
  write(" -la\r");
  await first;

  expect(sent).toEqual(["l", "s -la\r"]);
});
