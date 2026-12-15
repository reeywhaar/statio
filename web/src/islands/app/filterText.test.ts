import { describe, expect, it } from "vitest";

import { textView, tokens, viewText } from "@app/islands/app/filterText";
import { defaultView } from "@app/islands/app/route";

describe("the filters as text", () => {
  it("quotes a value with a space or a quote, and splits a word at its first colon only", () => {
    const view = {
      ...defaultView,
      filters: {
        name: ["/a b", "/x:y", 'say "hi"', "c:\\d"],
        referrer: ["direct"],
      },
      not: { tag: ["two words"] },
    };
    const text = viewText(view);
    expect(text).toBe(
      'name:"/a b" name:/x:y name:"say \\"hi\\"" name:c:\\d referrer:direct !tag:"two words"',
    );
    expect(textView(defaultView, text, [])).toEqual({
      ...defaultView,
      filters: view.filters,
      not: view.not,
    });
  });

  it("keeps a quoted part with its spaces as one word", () => {
    expect(tokens('name:"/a b" country:DE').map((t) => t.value)).toEqual([
      "/a b",
      "DE",
    ]);
  });
});
