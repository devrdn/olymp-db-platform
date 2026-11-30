import { expect } from "@playwright/test";

import { readSeed, withSession } from "./api";
import {
  capture,
  cellUnder,
  openPlay,
  openSideTab,
  pointsOf,
  signedInPage,
  signIn,
  standingsRow,
  submitAnswer,
  test,
} from "./support";

/**
 * The bonus question, last of the post-beta checks because it ends the
 * features contest: Alice's correct bonus gives back the points her wrong
 * attempt cost, in the standings and on her report once the contest is over.
 *
 * Last by its name: one worker runs the files in name order
 * (playwright.config.ts), and `features-results` sorts after every other
 * `features-*` spec. A spec that reads the features contest running must keep
 * a name that sorts before this one.
 */

test.use({ viewport: { width: 1600, height: 900 } });

test("a correct bonus answer gives back the penalty, in the standings and on the participant's report", async ({
  page,
  browser,
}) => {
  const seed = readSeed();
  const { accounts, contests, questions } = seed.features;
  const id = contests.features.id;
  await signIn(page, accounts.alice);
  await openPlay(page, id);

  const own = (await openSideTab(page, "Table")).getByRole("table");
  const points = await pointsOf(own, accounts.alice.fullName!);
  await expect(points).toHaveText("7");

  const panel = await openSideTab(page, "Questions");
  // The bonus is the second question, the only one titled "The locked room",
  // and the first Alice can still answer.
  const bonusTitle = panel.getByRole("heading", { level: 2, name: questions.bonus.title });
  await expect(bonusTitle).toBeVisible();
  await expect(panel.getByText("up to 5 pts back")).toBeVisible();
  // At the side column's default width the whole tag must show.
  await expect(panel.getByText("up to 5 pts back"), "the bonus tag is cut off").toBeInViewport({ ratio: 1 });
  await submitAnswer(panel, "Library", 0);
  await expect(panel.getByRole("status").filter({ hasText: "Not correct." })).toBeVisible();
  await submitAnswer(panel, questions.bonus.answer, 0);
  await expect(
    panel.getByRole("status").filter({ hasText: "Correct! Up to 5 lost points are given back." }),
  ).toBeVisible();
  await capture(page, "play-bonus-correct");

  // Seven points and three lost to the penalty; the bonus of five gives the
  // three back and no more. The wrong bonus attempt cost nothing.
  await openSideTab(page, "Table");
  await expect(points).toHaveText("10", { timeout: 20_000 });
  await capture(page, "play-bonus-standings");

  const desk = await signedInPage(browser, seed.admin);
  await desk.goto(`/contests/${id}/standings`);
  const table = desk.getByRole("table", { name: "Standings" });
  const alice = standingsRow(table, accounts.alice.login);
  await expect(await pointsOf(table, accounts.alice.login)).toHaveText("10");
  await expect(await cellUnder(table, alice, "Prize")).toContainText("Second prize");
  await desk.context().close();

  // The report opens once the contest is over for the participant.
  await withSession(seed.admin, (operator) => operator.call("POST", `/contests/${id}/status`, { status: "finished" }));
  await page.goto(`/profile/contests/${id}`);
  // The report names questions by number: the second is the bonus.
  const report = page.getByRole("table", { name: "By question" });
  const row = (cell: string) => report.getByRole("row").filter({ has: page.getByRole("cell", { name: cell, exact: true }) });
  await expect(row("2 bonus").getByRole("cell").last()).toHaveText("3");
  await expect(row("1").getByRole("cell").last()).toHaveText("7");
  const result = page.getByRole("region", { name: "Your result" });
  await expect(result.getByRole("definition").first()).toHaveText("10");
  await expect(page.getByText("A bonus row shows the lost points it gave back", { exact: false })).toBeVisible();
  await capture(page, "profile-report-bonus");
  await page.setViewportSize({ width: 768, height: 900 });
  await capture(page, "profile-report-bonus-at-768");
});
