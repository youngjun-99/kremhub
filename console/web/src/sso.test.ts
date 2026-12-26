import { expect, test } from "vitest";
import { ssoResult } from "./sso";

test("reads the single sign-on result from the query", () => {
  expect(ssoResult("")).toBeNull();
  expect(ssoResult("?q=web")).toBeNull();
  expect(ssoResult("?sso=linked")).toEqual({ ok: true, message: "ssoLinked" });
  expect(ssoResult("?sso=denied")).toEqual({ ok: false, message: "ssoDenied" });
  expect(ssoResult("?sso=<b>")).toEqual({ ok: false, message: "ssoFailed" });
});
