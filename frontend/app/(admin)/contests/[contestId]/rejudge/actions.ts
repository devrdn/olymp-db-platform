"use server";

import { enumFromForm, versionFromForm } from "@/lib/api/contests";
import { isId } from "@/lib/api/ids";
import { changedPlanOf, rejudgePlanSchema, type RejudgePlan } from "@/lib/api/rejudge";
import { serverAction, serverRequest, type ActionState } from "@/lib/api/server";

import { contestChanged } from "../revalidation";
import { scopeFromForm, type RejudgeScope } from "./scope";

export type RejudgeState = ActionState & {
  /**
   * The plan to show: a preview's, what an apply wrote (`applied`), or, when
   * an apply is refused as `rejudge_plan_changed`, the plan as it is now,
   * which the refusal carries.
   */
  plan?: RejudgePlan;
  /** The scope `plan` is of. */
  scope?: RejudgeScope;
  applied?: boolean;
};

const INTENTS = ["preview", "apply"] as const;

/**
 * Previews or applies a rejudge of the scope the form sent, by the button
 * pressed. An apply sends the version and digest of the preview it confirms,
 * so a plan that moved since is refused rather than written.
 */
export async function rejudgeAction(_previous: RejudgeState, form: FormData): Promise<RejudgeState> {
  const contestId = form.get("contestId");
  if (!isId(contestId)) return { code: "invalid_contest_id" };
  const intent = enumFromForm(form.get("intent"), INTENTS);
  const scope = scopeFromForm(form);
  if (!intent || !scope) return { code: "invalid_request" };

  const path = `/contests/${contestId}/rejudge`;
  if (intent === "preview") {
    return serverAction(() => serverRequest(`${path}/preview`, { method: "POST", body: { ...scope } }), {
      success: (answer) => ({ ok: true as const, plan: rejudgePlanSchema.parse(answer), scope }),
    });
  }

  const expectedVersion = versionFromForm(form.get("expectedVersion"));
  const planDigest = form.get("planDigest");
  if (expectedVersion === undefined || typeof planDigest !== "string" || planDigest === "") {
    return { code: "invalid_request" };
  }
  const body = {
    ...scope,
    expected_version: expectedVersion,
    plan_digest: planDigest,
    confirm_losses: form.get("confirmLosses") === "true",
  };
  return serverAction<unknown, RejudgeState, RejudgeState>(() => serverRequest(path, { method: "POST", body }), {
    revalidate: contestChanged(contestId),
    success: (answer) => ({ ok: true, plan: rejudgePlanSchema.parse(answer), scope, applied: true }),
    failure: ({ code, data }) => {
      const fresh = code === "rejudge_plan_changed" ? changedPlanOf(data) : undefined;
      return fresh ? { code, plan: fresh, scope } : { code };
    },
  });
}
