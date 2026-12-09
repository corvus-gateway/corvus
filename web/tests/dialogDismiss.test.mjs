import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { dialogDismissProps, escapeNotTaken, keepOpenForPopup } from "../src/lib/dialogDismiss.ts";

function fakeEvent(extra = {}) {
  let prevented = false;
  return {
    get defaultPrevented() { return prevented; },
    preventDefault() { prevented = true; },
    ...extra,
  };
}

describe("dialogDismissProps", () => {
  it("prevents Escape and outside dismissal and omits the Escape fallback when dismissible is false", () => {
    let closed = false;
    const props = dialogDismissProps(false, () => { closed = true; });

    const esc = fakeEvent({ target: null });
    props.onEscapeKeyDown(esc);
    assert.equal(esc.defaultPrevented, true);

    const pointer = fakeEvent();
    props.onPointerDownOutside?.(pointer);
    assert.equal(pointer.defaultPrevented, true);

    const interact = fakeEvent();
    props.onInteractOutside?.(interact);
    assert.equal(interact.defaultPrevented, true);

    assert.equal(props.onKeyDown, undefined);
    assert.equal(closed, false);
  });

  it("allows normal Escape and outside dismissal when dismissible is true", () => {
    let closed = false;
    const props = dialogDismissProps(true, () => { closed = true; });

    assert.equal(props.onEscapeKeyDown, keepOpenForPopup);
    assert.equal(props.onPointerDownOutside, undefined);
    assert.equal(props.onInteractOutside, undefined);

    const esc = fakeEvent({ key: "Escape" });
    props.onKeyDown?.(esc);
    assert.equal(esc.defaultPrevented, true);
    assert.equal(closed, true);
  });
});

describe("escapeNotTaken", () => {
  it("closes on an unhandled Escape key and prevents default", () => {
    let closed = 0;
    const handler = escapeNotTaken(() => { closed += 1; });

    const esc = fakeEvent({ key: "Escape" });
    handler(esc);
    assert.equal(esc.defaultPrevented, true);
    assert.equal(closed, 1);
  });

  it("ignores already-prevented Escape and non-Escape keys", () => {
    let closed = 0;
    const handler = escapeNotTaken(() => { closed += 1; });

    const already = fakeEvent({ key: "Escape" });
    already.preventDefault();
    handler(already);

    const enter = fakeEvent({ key: "Enter" });
    handler(enter);

    assert.equal(enter.defaultPrevented, false);
    assert.equal(closed, 0);
  });
});

describe("IME composition", () => {
  // The three signals a browser uses to report a composition, as the Issue lists them.
  const composingSignals = [
    ["isComposing on the event", { key: "Escape", isComposing: true }],
    ["isComposing on nativeEvent", { key: "Escape", nativeEvent: { isComposing: true } }],
    ["keyCode 229", { key: "Escape", keyCode: 229 }],
  ];

  for (const [label, extra] of composingSignals) {
    it(`escapeNotTaken keeps the dialog open and leaves the event alone (${label})`, () => {
      let closed = 0;
      const handler = escapeNotTaken(() => { closed += 1; });

      const esc = fakeEvent({ ...extra });
      handler(esc);

      assert.equal(closed, 0);
      assert.equal(esc.defaultPrevented, false);
    });

    it(`keepOpenForPopup prevents the dialog from closing (${label})`, () => {
      const esc = fakeEvent({ ...extra, target: null });
      keepOpenForPopup(esc);

      assert.equal(esc.defaultPrevented, true);
    });
  }

  it("a plain Escape after the composition ended still closes the dialog", () => {
    let closed = 0;
    const handler = escapeNotTaken(() => { closed += 1; });

    handler(fakeEvent({ key: "Escape", isComposing: false, keyCode: 0 }));
    assert.equal(closed, 1);

    handler(fakeEvent({ key: "Escape", nativeEvent: { isComposing: false } }));
    assert.equal(closed, 2);
  });
});

describe("keepOpenForPopup", () => {
  it("prevents Escape when the target is inside an expanded combobox", () => {
    const FakeElement = class {
      constructor(match) { this.match = match; }
      closest(sel) { return sel === '[role="combobox"][aria-expanded="true"]' && this.match ? this : null; }
    };
    const prev = globalThis.Element;
    globalThis.Element = FakeElement;
    try {
      const inCombo = fakeEvent({ target: new FakeElement(true) });
      keepOpenForPopup(inCombo);
      assert.equal(inCombo.defaultPrevented, true);

      const outsideCombo = fakeEvent({ target: new FakeElement(false) });
      keepOpenForPopup(outsideCombo);
      assert.equal(outsideCombo.defaultPrevented, false);

      const noTarget = fakeEvent({ target: null });
      keepOpenForPopup(noTarget);
      assert.equal(noTarget.defaultPrevented, false);
    } finally {
      globalThis.Element = prev;
    }
  });
});
