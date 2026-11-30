import { Band } from "@/components/layout/band";
import { ContestWindow } from "@/components/product/contest-window";
import { Tag } from "@/components/ui/tag";
import { clarificationQueueSchema } from "@/lib/api/clarifications";
import { questionListSchema } from "@/lib/api/content";
import { untranslated } from "@/lib/api/content-terms";
import { publishCheckSchema, titleIn } from "@/lib/api/contests";
import { contentEditable, rejudgeable, rejudgeHref } from "@/lib/api/contests-terms";
import { PUBLISH_PROBLEMS } from "@/lib/api/publish-gate";
import { activeDictionary, activeLocale } from "@/lib/i18n/server";

import { ContestCrumbs } from "./contest-crumbs";
import { ContestNav, type NavGroup } from "./contest-nav";
import { loadContest, loadContestResource } from "./contest";
import { TitleEditor } from "./title-editor";
import { CONTEST_STATUS_TONE } from "@/lib/api/contests-terms";

export async function generateMetadata(props: LayoutProps<"/contests/[contestId]">) {
  const [{ contestId }, locale] = await Promise.all([props.params, activeLocale()]);
  const contest = await loadContest(contestId);

  return { title: titleIn(contest, locale) };
}

/**
 * The frame of one contest's screens: the contest, its state, what it still
 * owes, and the sections. The heading and the page read the contest through
 * `loadContest`, and `readPage`'s per-render memo gives them one request and
 * the same revision. The publish gate marks each section that holds blocking work.
 */
export default async function ContestLayout(props: LayoutProps<"/contests/[contestId]">) {
  const [{ contestId }, locale, dict] = await Promise.all([
    props.params,
    activeLocale(),
    activeDictionary(),
  ]);

  // Independent requests, run concurrently; the overview's own gate request
  // shares this one through `readPage`'s memo.
  const [contest, check] = await Promise.all([
    loadContest(contestId),
    loadContestResource(contestId, "/publish-check", (payload) => publishCheckSchema.parse(payload), {
      bestEffort: true,
    }),
  ]);
  const t = dict.workspace;
  const base = `/contests/${contest.id}`;
  // The server decides contest.monitor and contest.clarify with the routes'
  // own authoriser.
  const groups = await navigation(
    contestId,
    base,
    contest.languages.map((l) => l.code),
    dict,
    check,
    {
      monitor: contest.mayMonitor,
      clarify: contest.mayClarify,
      running: contest.status === "running",
      rejudge: rejudgeable(contest.status) ? rejudgeHref(contest.id) : undefined,
    },
  );

  return (
    <>
      <Band className="gap-6 pt-9 pb-7">
        <ContestCrumbs
          label={t.breadcrumb}
          register={{ href: "/contests", label: dict.contests.heading }}
          contestHref={base}
          title={titleIn(contest, locale) || t.untitled}
          sections={{
            story: t.tabs.story,
            questions: t.tabs.questions,
            people: t.tabs.people,
            settings: t.tabs.settings,
            game: t.tabs.game,
            databases: t.tabs.databases,
            standings: t.tabs.leaderboard,
            rejudge: t.tabs.rejudge,
            monitor: t.tabs.monitor,
            clarifications: t.tabs.clarifications,
          }}
        />

        <div className="flex min-w-0 flex-col gap-3">
          <div className="flex flex-wrap items-baseline gap-3">
            <h1 className="max-w-head text-h2 text-balance text-ink">
              {/* A draft may have no title yet. */}
              {titleIn(contest, locale) || <span className="text-ink-3">{t.untitled}</span>}
            </h1>

            {/* Edited here, where every screen of the contest shows it (see
               `title-editor.tsx`). */}
            <TitleEditor
              contest={contest}
              editable={contentEditable(contest.status)}
              dict={{ workspace: dict.workspace, chrome: dict.chrome, errors: dict.errors }}
            />
          </div>

          <div className="flex flex-wrap items-center gap-3">
            <Tag tone={CONTEST_STATUS_TONE[contest.status]}>{dict.contests.status[contest.status]}</Tag>
            <span className="font-mono text-data text-ink-3">
              {dict.contests.mode[contest.questionMode]}
            </span>
            <span aria-hidden className="h-3 w-px bg-line-2" />
            <span className="font-mono text-data text-ink-2">
              <ContestWindow
                startsAt={contest.startsAt}
                endsAt={contest.endsAt}
                locale={locale}
                unscheduled={dict.contests.unscheduled}
                until={dict.contests.until}
              />
            </span>
          </div>
        </div>
      </Band>

      {/* The rule is a 1px grid track, so it runs the full height of the taller
         side and never collapses. */}
      <Band fill className="grid content-start gap-x-9 gap-y-8 py-9 wide:grid-cols-[13rem_1px_minmax(0,1fr)] wide:content-stretch">
        <ContestNav groups={groups} label={t.sections} />
        <div aria-hidden className="hidden bg-line wide:block" />
        <div className="flex min-w-0 flex-col">{props.children}</div>
      </Band>
    </>
  );
}

/**
 * The sections with their notes from the publish gate, which answers 200 with
 * every problem. `check` is fetched by the caller concurrently with the
 * contest. An unreachable gate leaves the notes empty rather than failing.
 */
async function navigation(
  contestId: string,
  base: string,
  languages: string[],
  dict: Awaited<ReturnType<typeof activeDictionary>>,
  check: ReturnType<typeof publishCheckSchema.parse> | null,
  offers: { monitor: boolean; clarify: boolean; running: boolean; rejudge?: string },
): Promise<NavGroup[]> {
  const t = dict.workspace;

  const problems = check?.problems ?? [];
  const has = (code: string) => problems.some((p) => p.code === code);

  const storyNote = has(PUBLISH_PROBLEMS.noStory)
    ? t.notes.none
    : countLanguages(problems, PUBLISH_PROBLEMS.missingStoryTranslation, languages);

  const [questionNote, waiting] = await Promise.all([
    has(PUBLISH_PROBLEMS.noQuestions) ? t.notes.none : questionNoteFor(contestId, languages),
    offers.clarify && offers.running ? waitingNoteFor(contestId) : undefined,
  ]);

  return [
    { items: [{ href: base, label: t.tabs.overview, exact: true }] },
    {
      label: t.groups.content,
      items: [
        { href: `${base}/story`, label: t.tabs.story, note: storyNote },
        { href: `${base}/questions`, label: t.tabs.questions, note: questionNote },
        // Content: the game sits behind the same edit gate as the story and the
        // questions.
        { href: `${base}/game`, label: t.tabs.game },
      ],
    },
    {
      label: t.groups.setup,
      items: [
        { href: `${base}/people`, label: t.tabs.people },
        { href: `${base}/settings`, label: t.tabs.settings },
        // Read while the contest runs, so it follows people and settings. No
        // note: notes come from the publish gate, and the participants' copies
        // never block publishing.
        { href: `${base}/databases`, label: t.tabs.databases },
        // Read during and after the contest.
        { href: `${base}/standings`, label: t.tabs.leaderboard },
        // Beside the table it rewrites, while a rejudge is possible.
        ...(offers.rejudge ? [{ href: offers.rejudge, label: t.tabs.rejudge }] : []),
        // Only for holders of contest.monitor.
        ...(offers.monitor ? [{ href: `${base}/monitor`, label: t.tabs.monitor }] : []),
        // Only for holders of contest.clarify; the note is how many questions
        // wait, read only while the contest runs.
        ...(offers.clarify ? [{ href: `${base}/clarifications`, label: t.tabs.clarifications, note: waiting }] : []),
      ],
    },
  ];
}

/** How many participants' questions wait for an answer, or nothing when none do. */
async function waitingNoteFor(contestId: string): Promise<string | undefined> {
  const queue = await loadContestResource(
    contestId,
    "/clarifications?state=open&limit=1",
    (payload) => clarificationQueueSchema.parse(payload),
    { bestEffort: true },
  );
  const open = queue?.counts.open ?? 0;
  return open > 0 ? `${open}` : undefined;
}

/** How many declared languages a per-language problem names. */
function countLanguages(
  problems: { code: string; lang?: string }[],
  code: string,
  languages: string[],
): string | undefined {
  const named = new Set(
    problems.filter((p) => p.code === code && p.lang).map((p) => p.lang as string),
  );
  const missing = languages.filter((lang) => named.has(lang)).length;

  return missing > 0 ? `${missing}` : undefined;
}

/**
 * Counts incomplete questions rather than the gate's per-question-per-language
 * entries, so the number matches the list.
 */
async function questionNoteFor(
  contestId: string,
  languages: string[],
): Promise<string | undefined> {
  const list = await loadContestResource(contestId, "/questions", (payload) => questionListSchema.parse(payload), {
    bestEffort: true,
  });

  if (!list) return undefined;

  const incomplete = list.items.filter(
    (question) => untranslated(question, languages).length > 0,
  ).length;

  return incomplete > 0 ? `${incomplete}` : undefined;
}
