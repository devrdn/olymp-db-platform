import { questionListSchema } from "@/lib/api/content";
import { rejudgeable, showsPoints } from "@/lib/api/contests-terms";
import { messageForCode } from "@/lib/i18n/errors";
import { activeDictionary, activeLocale } from "@/lib/i18n/server";

import { loadContest, loadContestResource } from "../contest";
import { fetchResultsAction } from "../results";
import { RejudgeForm } from "./rejudge-form";

/**
 * Grading the stored answers again by the reference answers as they are now,
 * while the contest runs or once it has finished, for the participants ticked
 * in the table of results read with the contest. `?question=` preselects the
 * question the editor's "Rejudge this question" came from.
 */
export default async function RejudgePage(props: PageProps<"/contests/[contestId]/rejudge">) {
  const [{ contestId }, search, locale, dict] = await Promise.all([
    props.params,
    props.searchParams,
    activeLocale(),
    activeDictionary(),
  ]);

  // The results are read whatever the status, so the three reads stay parallel.
  const [contest, list, results] = await Promise.all([
    loadContest(contestId),
    loadContestResource(contestId, "/questions", (payload) => questionListSchema.parse(payload)),
    fetchResultsAction(contestId),
  ]);
  const t = dict.workspace.rejudge;
  const questions = list.items.map((question) => ({ id: question.id, ord: question.ord }));
  // Only a question of this contest; anything else in the address is ignored.
  const initialQuestion = questions.find((question) => question.id === search.question)?.id;

  return (
    <div className="flex flex-col gap-8">
      <div className="flex flex-col gap-3">
        <h2 className="text-h3 text-ink">{t.heading}</h2>
        <p className="max-w-body text-body text-ink-2">{t.lede}</p>
      </div>

      {rejudgeable(contest.status) ? (
        <RejudgeForm
          contestId={contest.id}
          running={contest.status === "running"}
          questions={questions}
          showPoints={showsPoints(contest.scoring)}
          initialQuestion={initialQuestion}
          results={results}
          locale={locale}
          dict={{
            leaderboard: dict.leaderboard,
            workspace: { rejudge: t, reload: dict.workspace.reload },
            errors: dict.errors,
          }}
        />
      ) : (
        // The API's own refusal says why, so the screen says it in the same words.
        <p className="max-w-body text-body text-ink-3">{messageForCode("rejudge_not_available", dict.errors)}</p>
      )}
    </div>
  );
}
