import { expect, type Locator, type Page } from "@playwright/test";

import { readSeed, type Account } from "./api";
import { REJUDGE, type QuestionRef } from "./seed-features";
import {
  answerFields,
  capture,
  cellUnder,
  nameOf,
  openPlay,
  openSideTab,
  pointsOf,
  savePanel,
  signedInPage,
  signIn,
  submitAnswer,
  test,
} from "./support";

/**
 * A rejudge while the contest runs, end to end: participants answer, the
 * organiser corrects a question's reference answers on its own screen,
 * follows its "Rejudge this question" to the preview and applies it, and the
 * standings and each participant's play screen show the new grades. The
 * rejudge contest is these checks' alone, and each regrades a question and
 * participants of its own, so neither reads what the other changed.
 */

test.use({ viewport: { width: 1600, height: 900 } });

const seed = () => readSeed().features;
const contestId = () => seed().contests.rejudge.id;

/** Opens the play screen afresh, so what shows is what the server holds now. */
async function questionsOf(page: Page): Promise<Locator> {
  await openPlay(page, contestId());
  return openSideTab(page, "Questions");
}

/**
 * Opens `question` as the organiser after the start, where only its answers
 * can change; returns its answer fields, the spare empty one last.
 */
async function answersOf(page: Page, question: QuestionRef): Promise<Locator> {
  await signIn(page, seed().accounts.organiser);
  await page.goto(`/contests/${contestId()}/questions/${question.id}`);
  const main = page.getByRole("main");
  await expect(main.getByText("only the reference answers can still change", { exact: false })).toBeVisible();
  return main.getByRole("textbox", { name: "Answer", exact: true });
}

/**
 * Saves the answers, follows the link the save offers, and previews the
 * rejudge it opens on: every participant, and only this question.
 */
async function saveAndPreview(page: Page, question: QuestionRef): Promise<Locator> {
  const main = page.getByRole("main");
  await expect(main.getByRole("link", { name: "Rejudge this question" })).toHaveCount(0);
  await savePanel(main);
  await main.getByRole("link", { name: "Rejudge this question" }).click();
  await expect(page).toHaveURL(new RegExp(`/contests/${contestId()}/rejudge\\?question=${question.id}$`));

  await expect(main.getByText(/^Everyone is ticked: /)).toBeVisible();
  await expect(main.getByRole("radio", { name: "Chosen questions" })).toBeChecked();
  await expect(main.getByRole("button", { name: /^Q\d+$/, pressed: true })).toHaveText([`Q${question.ord}`]);
  await main.getByRole("button", { name: "Preview", exact: true }).click();
  return main;
}

/**
 * One participant's change in the plan, under the heading of the group it
 * falls in. A grade reads as its word and its points ("wrong 0"), which the
 * cell draws side by side with no space between.
 */
async function expectChange(
  main: Locator,
  group: string,
  account: Account,
  change: { before: string; after: string; total: string },
): Promise<void> {
  const grade = (text: string) => new RegExp(`^${text.replace(" ", "\\s*")}$`);
  const table = main.getByRole("region", { name: group }).getByRole("table");
  // Rooted at the page: an inner locator of `filter({ has })` is searched for
  // inside each row, and a row holds no `main`.
  const row = table
    .getByRole("row")
    .filter({ has: main.page().getByRole("rowheader", { name: nameOf(account), exact: true }) });
  await expect(row).toHaveCount(1);
  await expect(await cellUnder(table, row, "Before")).toHaveText(grade(change.before));
  await expect(await cellUnder(table, row, "After")).toHaveText(grade(change.after));
  await expect(await cellUnder(table, row, "Total")).toHaveText(change.total);
}

/** A participant's row in the rejudge's participants table, found by its checkbox. */
function participantRow(main: Locator, account: Account): Locator {
  // Rooted at the page, as in `expectChange`.
  return main
    .getByRole("group", { name: "Participants" })
    .getByRole("listitem")
    .filter({ has: main.page().getByRole("checkbox", { name: nameOf(account), exact: true }) });
}

/** Applies the plan on screen and opens the standings from the summary. */
async function applyAndOpenStandings(main: Locator): Promise<Locator> {
  await main.getByRole("button", { name: "Apply rejudge" }).click();
  const applied = main.getByRole("status").filter({ hasText: "Rejudge applied." });
  await expect(applied).toBeVisible();
  await capture(main.page(), "staff-rejudge-applied");
  await applied.getByRole("link", { name: "Open the leaderboard" }).click();
  return main.page().getByRole("table", { name: "Standings" });
}

test("an answer the reference answers missed is graded right once the organiser adds it and rejudges", async ({
  page,
  browser,
}) => {
  test.setTimeout(150_000);
  const { accounts, questions } = seed();
  const { grace } = accounts;

  // Each of the contest's questions is open to Grace, in their order.
  const missing = questions.missing.ord - 1;

  let gracePage: Page | undefined;
  try {
    gracePage = await signedInPage(browser, grace);
    const graces = await questionsOf(gracePage);
    // Right, but not a spelling the question accepts yet.
    await submitAnswer(graces, REJUDGE.variant, missing);
    await expect(graces.getByRole("status").filter({ hasText: "Not correct." })).toBeVisible();

    const answers = await answersOf(page, questions.missing);
    await expect(answers).toHaveCount(2);
    await expect(answers.first()).toHaveValue(questions.missing.answer);
    await answers.last().fill(REJUDGE.variant);
    const main = await saveAndPreview(page, questions.missing);
    await expectChange(main, "Gaining: 1 participant", grace, {
      before: "wrong 0",
      after: "correct 10",
      total: "0 → 10",
    });
    await expect(main.getByRole("region", { name: /^Losing:/ })).toHaveCount(0);
    // Nobody loses, so nothing asks to be accepted first.
    await expect(main.getByRole("checkbox", { name: /^I understand that / })).toHaveCount(0);
    await expect(main.getByRole("button", { name: "Apply rejudge" })).toBeEnabled();
    await capture(page, "staff-rejudge-gaining");

    const standings = await applyAndOpenStandings(main);
    await expect(await pointsOf(standings, grace.login)).toHaveText("10");

    const now = await questionsOf(gracePage);
    await expect(now.getByRole("status").filter({ hasText: "Correct! +10 points." })).toBeVisible();
    await expect(now.getByText("accepted", { exact: true })).toHaveCount(1);
    await capture(now.page(), "play-rejudge-solved");
  } finally {
    await gracePage?.context().close();
  }
});

test("a rejudge that takes a solve away lists the loser first and waits for the loss to be accepted", async ({
  page,
  browser,
}) => {
  test.setTimeout(150_000);
  const { accounts, questions } = seed();
  const { heidi, ivan } = accounts;
  // Each of the contest's questions is open to both of them, in their order.
  const narrowed = questions.narrowed.ord - 1;

  let heidiPage: Page | undefined;
  let ivanPage: Page | undefined;
  try {
    heidiPage = await signedInPage(browser, heidi);
    ivanPage = await signedInPage(browser, ivan);
    const heidis = await questionsOf(heidiPage);
    const ivans = await questionsOf(ivanPage);
    await submitAnswer(heidis, REJUDGE.dropped, narrowed);
    await expect(heidis.getByRole("status").filter({ hasText: "Correct! +20 points." })).toBeVisible();
    await submitAnswer(ivans, REJUDGE.added, narrowed);
    await expect(ivans.getByRole("status").filter({ hasText: "Not correct." })).toBeVisible();

    const answers = await answersOf(page, questions.narrowed);
    await expect(answers).toHaveCount(3);
    await expect(answers.nth(1)).toHaveValue(REJUDGE.dropped);
    // A cleared answer is removed on the save.
    await answers.nth(1).fill("");
    await answers.last().fill(REJUDGE.added);
    const main = await saveAndPreview(page, questions.narrowed);

    const groups = main.getByRole("region", { name: /^(Losing|Gaining): / });
    await expect(groups).toHaveCount(2);
    await expect(groups.first()).toHaveAccessibleName("Losing: 1 participant");
    await expect(groups.last()).toHaveAccessibleName("Gaining: 1 participant");
    await expectChange(main, "Losing: 1 participant", heidi, {
      before: "correct 20",
      after: "wrong 0",
      total: "20 → 0",
    });
    await expectChange(main, "Gaining: 1 participant", ivan, {
      before: "wrong 0",
      after: "correct 20",
      total: "0 → 20",
    });
    // The plan's changes reach the table's rows by registration.
    await expect(participantRow(main, heidi).getByText("loses", { exact: true })).toBeVisible();
    await expect(participantRow(main, ivan).getByText("gains", { exact: true })).toBeVisible();

    // A preview of the ticked rows alone lists only what they change.
    const ivansTick = participantRow(main, ivan).getByRole("checkbox");
    await ivansTick.click();
    await expect(ivansTick).not.toBeChecked();
    await expect(main.getByText(/^The choice changed since this preview\./)).toBeVisible();
    await main.getByRole("button", { name: "Preview", exact: true }).click();
    await expect(groups).toHaveCount(1);
    await expect(groups.first()).toHaveAccessibleName("Losing: 1 participant");
    await expectChange(main, "Losing: 1 participant", heidi, {
      before: "correct 20",
      after: "wrong 0",
      total: "20 → 0",
    });
    await expect(participantRow(main, heidi).getByText("loses", { exact: true })).toBeVisible();
    await expect(participantRow(main, ivan).getByText("gains", { exact: true })).toHaveCount(0);

    // Everyone again, previewed again, before the apply.
    await ivansTick.click();
    await expect(main.getByText(/^Everyone is ticked: /)).toBeVisible();
    await main.getByRole("button", { name: "Preview", exact: true }).click();
    await expect(groups).toHaveCount(2);
    await expect(participantRow(main, ivan).getByText("gains", { exact: true })).toBeVisible();

    const apply = main.getByRole("button", { name: "Apply rejudge" });
    const accept = main.getByRole("checkbox", { name: "I understand that 1 participant will lose points or a solve" });
    await expect(accept).not.toBeChecked();
    await expect(apply).toBeDisabled();
    await accept.check();
    await expect(apply).toBeEnabled();
    await accept.uncheck();
    await expect(apply).toBeDisabled();
    await accept.check();
    await capture(page, "staff-rejudge-losing");

    const standings = await applyAndOpenStandings(main);
    await expect(await pointsOf(standings, heidi.login)).toHaveText("0");
    await expect(await pointsOf(standings, ivan.login)).toHaveText("20");

    const ivansNow = await questionsOf(ivanPage);
    await expect(ivansNow.getByRole("status").filter({ hasText: "Correct! +20 points." })).toBeVisible();

    // The contest still runs, so the question Heidi lost is open to her again.
    const heidisNow = await questionsOf(heidiPage);
    await expect(heidisNow.getByText("accepted", { exact: true })).toHaveCount(0);
    await expect(answerFields(heidisNow)).toHaveCount(2);
    await submitAnswer(heidisNow, questions.narrowed.answer, narrowed);
    await expect(heidisNow.getByRole("status").filter({ hasText: "Correct! +20 points." })).toBeVisible();
    await capture(heidisNow.page(), "play-rejudge-reopened");
  } finally {
    await heidiPage?.context().close();
    await ivanPage?.context().close();
  }
});
