import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { describe, it } from "node:test";

const src = (rel) => readFileSync(new URL(`../src/${rel}`, import.meta.url), "utf8");

function functionBody(fileSrc, name) {
  const start = fileSrc.indexOf(`export function ${name}(`);
  assert.notEqual(start, -1, `missing export function ${name}`);
  const next = fileSrc.indexOf("\nexport ", start + 1);
  return fileSrc.slice(start, next === -1 ? undefined : next);
}

describe("Modal Enter submission", () => {
  it("gives Modal an optional onSubmit that wraps children and footer in a form", () => {
    const overlay = src("components/ui/overlay.tsx");
    const modal = functionBody(overlay, "Modal");
    assert.match(modal, /onSubmit\?:\s*\(\)\s*=>\s*void/, "Modal must accept optional onSubmit");
    assert.match(modal, /<form onSubmit=\{\(e:\s*FormEvent\)\s*=>\s*\{\s*e\.preventDefault\(\);\s*onSubmit\(\);\s*\}\}>\{inner\}<\/form>/, "Modal must wrap inner (children and footer) in a form when onSubmit is set");
    assert.match(modal, /:\s*inner\}/, "Modal must keep non-form rendering when onSubmit is omitted");
  });

  it("keeps Button defaulting to type=\"button\" so Cancel, Generate, and Copy do not submit", () => {
    const button = src("components/ui/button.tsx");
    assert.match(button, /type = "button"/, "Button must default to type=\"button\"");
  });

  it("submits Reset password on Enter and guards against short passwords or duplicate submits", () => {
    const users = src("pages/Users.tsx");
    assert.match(
      users,
      /<Modal open=\{!!pw\} onOpenChange=\{\(o\) => !o && setPw\(null\)\} onSubmit=\{resetPw\}/,
      "Reset password Modal must pass onSubmit={resetPw}",
    );
    assert.match(
      users,
      /<Button onClick=\{\(\) => setPw\(null\)\}>\{t\("cancel"\)\}<\/Button><Button type="submit" variant="primary" loading=\{pwSub\.busy\} disabled=\{!pw \|\| pw\.value\.length < 10\}>/,
      "Reset password primary button must be type=\"submit\" with disabled/loading guards",
    );
    assert.match(
      users,
      /if \(!pw \|\| pw\.value\.length < 10 \|\| pwSub\.busy \|\| resetPwRef\.current\) return;/,
      "resetPw must return early when password is under 10 chars or a reset is already running",
    );
    // PasswordField Generate and Copy buttons must not specify type="submit".
    const pwField = users.slice(users.indexOf("function PasswordField("));
    assert.doesNotMatch(pwField, /type="submit"/, "PasswordField buttons must not be submit buttons");
  });

  it("submits Turn off two-step verification on Enter and guards against incomplete input or duplicate submits", () => {
    const account = src("pages/Account.tsx");
    assert.match(
      account,
      /<Modal open=\{disabling\} onOpenChange=\{setDisabling\} onSubmit=\{disable\}/,
      "Turn off two-step verification Modal must pass onSubmit={disable}",
    );
    assert.match(
      account,
      /<Button onClick=\{\(\) => setDisabling\(false\)\}>\{t\("cancel"\)\}<\/Button><Button type="submit" variant="danger" loading=\{off\.busy\} disabled=\{!dis\.password \|\| dis\.code\.length < 6\}>/,
      "Turn off two-step verification primary button must be type=\"submit\" with disabled/loading guards",
    );
    assert.match(
      account,
      /if \(!dis\.password \|\| dis\.code\.length < 6 \|\| off\.busy \|\| disableRef\.current\) return;/,
      "disable must return early unless password and >=6 char code are present and not already busy",
    );
  });
});
