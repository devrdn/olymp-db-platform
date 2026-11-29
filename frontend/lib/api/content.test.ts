import { describe, expect, test } from "vitest";

import { questionSchema, savedAnswersSchema, schemaNotesSchema, storySchema } from "./content";
import { answerable, untranslated } from "./content-terms";

const question = {
  id: "5f1a8c22-1b4e-4a77-9f0d-2c5b8e91a4d6",
  ord: 1,
  kind: "choice",
  points: 10,
  max_attempts: 3,
  penalty_pct: 0,
  is_visible: true,
  choice_ids: ["a", "b", "c"],
  texts: {
    en: {
      title: "The greenhouse",
      body_md: "Who was in the greenhouse?",
      choices: { a: "The butler", b: "The gardener" },
    },
    ro: { title: "", body_md: "Cine era în seră?", choices: { a: "Majordomul", b: "Grădinarul" } },
  },
  answers: [{ id: "9f1a8c22-1b4e-4a77-9f0d-2c5b8e91a4d6", match_kind: "exact", value: "a" }],
};

describe("questionSchema", () => {
  test("parses a question with its texts and reference answers", () => {
    const parsed = questionSchema.parse(question);

    expect(parsed).toMatchObject({
      kind: "choice",
      points: 10,
      maxAttempts: 3,
      penaltyPct: 0,
      isVisible: true,
    });
    expect(parsed.choiceIds).toEqual(["a", "b", "c"]);
    expect(parsed.texts.en.bodyMd).toBe("Who was in the greenhouse?");
    expect(parsed.texts.en.title).toBe("The greenhouse");
    expect(parsed.texts.ro.title).toBe("");
    expect(parsed.answers[0]).toMatchObject({ matchKind: "exact", value: "a" });
  });

  test("carries whether the question is a bonus, and reads an omitted flag as not", () => {
    expect(questionSchema.parse({ ...question, is_bonus: true }).isBonus).toBe(true);
    expect(questionSchema.parse(question).isBonus).toBe(false);
  });

  /** Go writes a nil `*int` as null, and a number input would show "null". */
  test("reads a null attempt limit as no limit", () => {
    expect(questionSchema.parse({ ...question, max_attempts: null }).maxAttempts).toBeUndefined();
  });

  /** Only the single-question endpoint carries reference answers. */
  test("reads an omitted answer list as an empty one, not as undefined", () => {
    const listed = questionSchema.parse({ ...question, answers: undefined });

    expect(listed.answers).toEqual([]);
  });

  test("reads a text with no choices as having none", () => {
    const parsed = questionSchema.parse({
      ...question,
      kind: "text",
      choice_ids: [],
      texts: { en: { body_md: "Name the hour." } },
    });

    expect(parsed.texts.en.choices).toEqual({});
  });

  /** An API older than titles sends none; the editor then shows an empty field. */
  test("reads a text with no title as an empty one", () => {
    const parsed = questionSchema.parse({ ...question, texts: { en: { body_md: "Name the hour." } } });

    expect(parsed.texts.en.title).toBe("");
  });
});

describe("untranslated", () => {
  test("names the declared languages the question has no text for", () => {
    expect(untranslated(questionSchema.parse(question), ["en", "ro", "ru"])).toEqual(["ru"]);
  });

  /** An empty body is not a translation; the publish gate does not accept one. */
  test("counts a present but empty body as missing", () => {
    const blank = questionSchema.parse({
      ...question,
      texts: { ...question.texts, ru: { body_md: "" } },
    });

    expect(untranslated(blank, ["en", "ro", "ru"])).toEqual(["ru"]);
  });

  test("is empty when every declared language has text", () => {
    expect(untranslated(questionSchema.parse(question), ["en", "ro"])).toEqual([]);
  });
});

describe("answerable", () => {
  test("is false for a question nothing could mark", () => {
    expect(answerable(questionSchema.parse({ ...question, answers: [] }))).toBe(false);
    expect(answerable(questionSchema.parse(question))).toBe(true);
  });
});

describe("storySchema", () => {
  test("parses the story as one body per language", () => {
    const parsed = storySchema.parse({
      id: "7f1a8c22-1b4e-4a77-9f0d-2c5b8e91a4d6",
      translations: { en: "The greenhouse was locked from the inside." },
      updated_at: "2026-10-02T08:00:00Z",
    });

    expect(parsed.translations.en).toContain("greenhouse");
    expect(parsed.updatedAt).toBe("2026-10-02T08:00:00Z");
  });
});

describe("schemaNotesSchema", () => {
  test("parses the table descriptions as one body per language", () => {
    expect(
      schemaNotesSchema.parse({ translations: { ro: "Tabelul `suspects`." }, updated_at: "2026-10-02T08:00:00Z" }),
    ).toEqual({ translations: { ro: "Tabelul `suspects`." }, updatedAt: "2026-10-02T08:00:00Z" });
  });

  test("parses a contest with none, which has no time of writing", () => {
    expect(schemaNotesSchema.parse({ translations: {} })).toEqual({ translations: {}, updatedAt: undefined });
  });
});

// The editor re-reads the question after a save; of the answer it keeps only the warning.
describe("savedAnswersSchema", () => {
  test("reads the warning that the attempt limit no longer stops anybody trying every option", () => {
    expect(savedAnswersSchema.parse({ id: "q1", answers: [], choice_cap_exceeded: true })).toEqual({
      choiceCapExceeded: true,
    });
    expect(savedAnswersSchema.parse({ choice_cap_exceeded: false })).toEqual({ choiceCapExceeded: false });
  });

  // Read after the save was written, so an answer it cannot read must not
  // turn a stored correction into a reported failure.
  test.each([
    ["without it", { id: "q1" }],
    ["not a boolean", { choice_cap_exceeded: "yes" }],
    ["no object at all", undefined],
  ])("reads an answer %s as no warning, never throwing", (_name, body) => {
    expect(savedAnswersSchema.parse(body)).toEqual({ choiceCapExceeded: false });
  });
});
