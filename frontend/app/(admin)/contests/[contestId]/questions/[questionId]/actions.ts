"use server";

import { savedAnswersSchema } from "@/lib/api/content";
import { isId } from "@/lib/api/ids";
import type { ActionState } from "@/lib/api/server";

import { saveAtVersion } from "../../save-at-version";
import { answersFrom, questionFrom } from "./question-form";

/**
 * The editor's state after a save of either kind; `choiceCapExceeded` comes
 * only with answers saved after the start.
 */
export type QuestionState = ActionState & { choiceCapExceeded?: boolean };

type Ids = { contestId: string; questionId: string };

function ids(form: FormData): Ids | null {
  const contestId = form.get("contestId");
  const questionId = form.get("questionId");
  return isId(contestId) && isId(questionId) ? { contestId, questionId } : null;
}

/**
 * Saves the whole question in one request, written in one transaction, so no
 * half-saved state is possible and a change of kind moves with its options and
 * answers. Parsing lives in `question-form.ts`.
 */
export async function saveQuestionAction(
  _previous: QuestionState,
  form: FormData,
): Promise<QuestionState> {
  const at = ids(form);
  if (!at) return { code: "invalid_question_id" };

  const parsed = questionFrom(form);
  if (!parsed.ok) return { code: parsed.code };

  return saveAtVersion(at.contestId, form, `/contests/${at.contestId}/questions/${at.questionId}`, {
    method: "PUT",
    body: parsed.body,
  });
}

/**
 * Saves the reference answers alone, the one part of a question that stays
 * open once the contest has started (`answersEditable`). It regrades nothing:
 * a rejudge does.
 */
export async function saveAnswersAction(
  _previous: QuestionState,
  form: FormData,
): Promise<QuestionState> {
  const at = ids(form);
  if (!at) return { code: "invalid_question_id" };

  const parsed = answersFrom(form);
  if (!parsed.ok) return { code: parsed.code };

  return saveAtVersion(
    at.contestId,
    form,
    `/contests/${at.contestId}/questions/${at.questionId}/answers`,
    { method: "PUT", body: { answers: parsed.answers } },
    { success: (body) => savedAnswersSchema.parse(body) },
  );
}
