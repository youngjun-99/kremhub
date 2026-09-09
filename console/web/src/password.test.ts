import { describe, expect, it } from "vitest";
import { validConsolePassword } from "./password";

describe("console password policy", () => {
  it.each([
    ["Example!Password42", true],
    ["short!A1", false],
    ["alllowercase!42", false],
    ["ALLUPPERCASE!42", false],
    ["NoNumber!Password", false],
    ["NoSymbolPassword42", false],
  ])("validates %s", (password, expected) => {
    expect(validConsolePassword(password)).toBe(expected);
  });
});
