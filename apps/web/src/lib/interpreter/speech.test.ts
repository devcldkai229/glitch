import assert from "node:assert/strict";
import { test } from "node:test";

import { guessLanguage, pickVoice, speakableText } from "./speech.ts";

test("guessLanguage: diacritics mean Vietnamese, otherwise the fallback", () => {
  assert.equal(guessLanguage("Tối nay họp nhé"), "vi");
  assert.equal(guessLanguage("see you tonight"), "en");
  assert.equal(guessLanguage("toi nay hop nhe", "vi"), "vi");
});

test("speakableText: mentions become names, links and markdown marks are dropped", () => {
  const id = "0190c3a2-1111-7000-8000-000000000001";
  assert.equal(speakableText(`hi <@${id}> see **this** https://x.io/a`, (u) => (u === id ? "Lan" : undefined)), "hi Lan see this");
  assert.equal(speakableText("   "), "");
});

test("pickVoice: exact locale first, then the same language, local voices preferred", () => {
  const voices = [
    { lang: "en-GB", localService: true },
    { lang: "vi-VN", localService: false },
    { lang: "en-US", localService: false },
    { lang: "en-US", localService: true },
  ];
  assert.deepEqual(pickVoice(voices, "en"), { lang: "en-US", localService: true });
  assert.deepEqual(pickVoice(voices, "vi"), { lang: "vi-VN", localService: false });
  assert.equal(pickVoice([{ lang: "fr-FR" }], "vi"), null);
});
