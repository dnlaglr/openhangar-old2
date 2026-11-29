import { describe, expect, it } from "vitest";
import { projectNameFromUrl, workspaceNameFromPrompt } from "./format";

describe("projectNameFromUrl", () => {
  it.each([
    ["https://github.com/dnlaglr/openhangar", "dnlaglr/openhangar"],
    ["https://github.com/dnlaglr/openhangar.git/", "dnlaglr/openhangar"],
    ["git@github.com:dnlaglr/openhangar.git", "dnlaglr/openhangar"],
    ["ssh://git@gitlab.example.com:2222/team/api.git", "team/api"],
  ])("names %s as %s", (url, name) => {
    expect(projectNameFromUrl(url)).toBe(name);
  });
});

describe("workspaceNameFromPrompt", () => {
  it("uses the first line and cuts long prompts at a word boundary", () => {
    expect(workspaceNameFromPrompt("  Fix the flaky   auth test\nmore detail")).toBe("Fix the flaky auth test");
    expect(workspaceNameFromPrompt("Refactor the subscription layer so reconnects resume from the last event id")).toBe(
      "Refactor the subscription layer so reconnects",
    );
  });
});
