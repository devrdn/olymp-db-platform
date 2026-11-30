import {
  test as base,
  expect,
  type Browser,
  type BrowserContext,
  type BrowserContextOptions,
  type Locator,
  type Page,
} from "@playwright/test";

import type { Account } from "./api";

/** How Chromium words a refusal under the content policy, whichever directive refused. */
const POLICY_VIOLATION = /Content Security Policy/;
const VIOLATED = "the browser refused something under the content policy";

/** The current test's violations, while one runs. */
let violations: string[] | null = null;

function watch(context: BrowserContext, into: string[]): void {
  context.on("console", (message) => {
    if (POLICY_VIOLATION.test(message.text())) into.push(`${message.page()?.url() ?? "a page"}: ${message.text()}`);
  });
}

/**
 * A browser context watched for content policy violations, for a spec that
 * needs one beside its own. In a test the test fails on one. In a hook, where
 * no test can, closing the context fails the hook instead.
 */
export async function newContext(browser: Browser, options?: BrowserContextOptions): Promise<BrowserContext> {
  const context = await browser.newContext(options);
  if (violations) {
    watch(context, violations);
    return context;
  }
  const seen: string[] = [];
  watch(context, seen);
  const close = context.close.bind(context);
  context.close = async (closeOptions) => {
    await close(closeOptions);
    expect(seen, VIOLATED).toEqual([]);
  };
  return context;
}

/**
 * Every spec's `test`: it fails on a content policy violation in any watched
 * context, since a page whose scripts were refused still shows its HTML.
 */
export const test = base.extend<{ contentPolicy: void }>({
  // `run` rather than Playwright's usual `use`, which the React hooks rule
  // would take for the hook.
  contentPolicy: [
    async ({}, run) => {
      const seen: string[] = [];
      violations = seen;
      try {
        await run();
      } finally {
        violations = null;
      }
      expect(seen, VIOLATED).toEqual([]);
    },
    { auto: true },
  ],
  // Depends on `contentPolicy` so that its check runs after this context closes.
  context: async ({ context, contentPolicy }, run) => {
    void contentPolicy;
    watch(context, violations!);
    await run(context);
  },
});

/** Signs in through the form, as a person would, and waits to leave it. */
export async function signIn(page: Page, account: Account): Promise<void> {
  await page.goto("/login");
  await page.getByLabel("Login").fill(account.login);
  await page.getByLabel("Password").fill(account.password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page).not.toHaveURL(/\/login(\?|$)/);
}

/**
 * A page in a browser of its own beside the test's, signed in as `account`.
 * It takes the project's connection settings, so it cannot drift from the
 * first, at the side column's default width. The caller closes its context
 * once it has the page; a sign-in that fails closes it here.
 */
export async function signedInPage(browser: Browser, account: Account): Promise<Page> {
  const { baseURL, ignoreHTTPSErrors, locale } = test.info().project.use;
  const context = await newContext(browser, { baseURL, ignoreHTTPSErrors, locale, viewport: { width: 1600, height: 900 } });
  try {
    const page = await context.newPage();
    await signIn(page, account);
    return page;
  } catch (error) {
    await context.close();
    throw error;
  }
}

/** What a form says once its save worked. */
export const SAVED = "Saved.";

/** The answer to the next server action the page sends, which may be asked for only after a confirmation. */
export function actionAnswered(page: Page): Promise<unknown> {
  return page.waitForResponse(
    (response) => response.request().method() === "POST" && response.request().headers()["next-action"] !== undefined,
  );
}

/**
 * Presses a form's save and returns once its server action has settled. The
 * button reads its label again only then, so an outcome left on screen by an
 * earlier save is never taken for this one's.
 */
export async function press(button: Locator): Promise<void> {
  const page = button.page();
  const label = ((await button.textContent()) ?? "").trim();
  const answered = actionAnswered(page);
  await button.click();
  // The answer has arrived, so the action is pending; its body streams on,
  // and only the action's settling gives the button its label back.
  await answered;
  await expect(button).toHaveText(label);
  await expect(button).toBeEnabled();
}

/** Saves one form with its save button, "Save" unless named, and expects "Saved.", never a refusal. */
export async function savePanel(form: Locator, save = "Save"): Promise<void> {
  await press(form.getByRole("button", { name: save, exact: true }));
  await expect(form.getByRole("alert")).toHaveCount(0);
  await expect(form.getByRole("status").filter({ hasText: SAVED })).toBeVisible();
}

/**
 * Replaces the console's text with `sql` and runs it; the caller asserts what
 * came back. The editor is a plain textarea until CodeMirror has loaded and
 * takes its place; waiting for the editable element keeps the text from
 * landing in the one about to go.
 */
export async function runQuery(page: Page, sql: string): Promise<void> {
  const editor = page.getByRole("textbox", { name: "Your query" });
  await expect(editor).toHaveAttribute("contenteditable", "true");
  // Focused rather than clicked: a completion popup left open by the last
  // query can lie over the editor's text.
  await editor.focus();
  await page.keyboard.press("ControlOrMeta+a");
  await page.keyboard.insertText(sql);
  await expect(editor).toHaveText(sql);

  await page.getByRole("button", { name: "Run", exact: true }).click();
}

/** Opens a participant's play screen and waits for the console to be usable. */
export async function openPlay(page: Page, contestId: string): Promise<void> {
  await page.goto(`/contests/${contestId}/play`);
  await expect(page.getByRole("textbox", { name: "Your query" })).toHaveAttribute("contenteditable", "true");
}

/** The answer fields in `scope`, one for each question still taking answers, in the questions' order. */
export function answerFields(scope: Page | Locator): Locator {
  return scope.getByRole("textbox", { name: "Your answer" });
}

/**
 * Types `value` into the answer field of an open question in `scope` and
 * submits it; the caller reads the verdict. `question` counts from 0 among the
 * questions still taking answers, so a closed one is not counted; without it
 * there must be exactly one.
 */
export async function submitAnswer(scope: Page | Locator, value: string, question?: number): Promise<void> {
  const fields = answerFields(scope);
  if (question === undefined) {
    await expect(fields, "exactly one question must take answers here, or the caller says which").toHaveCount(1);
  }
  const at = question ?? 0;
  await fields.nth(at).fill(value);
  await scope.getByRole("button", { name: "Submit", exact: true }).nth(at).click();
}

/** The editor's text with its line breaks, as the browser lays it out. */
export async function editorText(page: Page): Promise<string> {
  return page.getByRole("textbox", { name: "Your query" }).evaluate((editor) => (editor as HTMLElement).innerText);
}

/** The side column's tab, scrolled into its strip and chosen; returns the panel it shows, which the tab names. */
export async function openSideTab(page: Page, name: string | RegExp): Promise<Locator> {
  const exact = typeof name === "string";
  const tab = page.getByRole("tab", { name, exact });
  await tab.click();
  await expect(tab).toHaveAttribute("aria-selected", "true");
  return page.getByRole("tabpanel", { name, exact });
}

type Theme = "light" | "dark";

/** Presses the app bar's theme toggle until the page wears `theme`. */
export async function chooseTheme(page: Page, theme: Theme): Promise<void> {
  const html = page.locator("html");
  for (let press = 0; press < 3; press++) {
    if ((await html.getAttribute("data-theme")) === theme) return;
    await page.getByRole("button", { name: /^(Switch to the (light|dark) theme|Follow the system theme)$/ }).first().click();
  }
  await expect(html).toHaveAttribute("data-theme", theme);
}

/**
 * Saves a screenshot of the page in each theme under E2E_SCREENS_DIR, for a
 * person to look at; does nothing when the variable is not set. The theme is
 * set on the page directly, since a modal dialog makes the app bar's toggle
 * unreachable, and put back afterwards.
 */
export async function capture(page: Page, name: string, themes: Theme[] = ["light", "dark"]): Promise<void> {
  const dir = process.env.E2E_SCREENS_DIR;
  if (!dir) return;
  // A play screen's clock gets its first sync about a second after load.
  const clock = page.getByRole("timer");
  if ((await clock.count()) > 0) {
    await expect(clock).toHaveText(/\d:\d\d/, { timeout: 5_000 }).catch(() => undefined);
  }
  const html = page.locator("html");
  const was = await html.getAttribute("data-theme");
  for (const theme of themes) {
    // data-theme-swap holds transitions off, as the toggle does.
    await html.evaluate((root, value) => {
      root.setAttribute("data-theme-swap", "");
      root.setAttribute("data-theme", value);
    }, theme);
    await page.screenshot({ path: `${dir}/${name}-${theme}.png`, animations: "disabled" });
  }
  await html.evaluate((root, value) => {
    if (value === null) root.removeAttribute("data-theme");
    else root.setAttribute("data-theme", value);
    root.removeAttribute("data-theme-swap");
  }, was);
}

/**
 * The scroll offset of the nearest box around `inner` that scrolls; with
 * `top`, scrolls it there first.
 */
export async function scrollWithin(inner: Locator, top?: number): Promise<number> {
  return inner.evaluate((element, to) => {
    let box: HTMLElement | null = element as HTMLElement;
    while (box && !(box.scrollHeight > box.clientHeight + 1 && /auto|scroll/.test(getComputedStyle(box).overflowY))) {
      box = box.parentElement;
    }
    if (!box) throw new Error("nothing around this element scrolls");
    if (to !== undefined) box.scrollTop = to;
    return box.scrollTop;
  }, top);
}

/** Opens a fresh SQL tab and returns its name, for `closeSqlTab`. */
export async function newSqlTab(page: Page): Promise<string> {
  const tabs = page.getByRole("tablist", { name: "SQL tabs" }).getByRole("tab");
  const count = await tabs.count();
  await page.getByRole("button", { name: "New tab" }).click();
  await expect(tabs).toHaveCount(count + 1);
  const tab = tabs.last();
  await expect(tab).toHaveAttribute("aria-selected", "true");
  // The tab's text ends with its close mark.
  return (await tab.textContent())!.replace(/[^\p{L}\p{N}]+$/u, "").trim();
}

/** Closes a SQL tab, confirming the loss of its text. */
export async function closeSqlTab(page: Page, name: string): Promise<void> {
  page.once("dialog", (dialog) => void dialog.accept());
  await page.getByRole("button", { name: `Close ${name}` }).click();
  await expect(page.getByRole("tablist", { name: "SQL tabs" }).getByRole("tab", { name })).toHaveCount(0);
}

/**
 * The cell of `row` that sits under the column heading `column`, so a spec does
 * not count columns and survives a new one. Counts only the headings and cells
 * on screen: a column folded away at this width is not counted by either. A
 * row's own header counts as one of its cells, since it sits under a heading.
 */
export async function cellUnder(table: Locator, row: Locator, column: string): Promise<Locator> {
  await expect(table.getByRole("columnheader").first()).toBeVisible();
  const headings = (await table.getByRole("columnheader").allTextContents()).map((text) => text.trim());
  const index = headings.indexOf(column);
  expect(index, `the table has no "${column}" column; it has ${headings.join(", ")}`).toBeGreaterThanOrEqual(0);
  // `or` keeps the document's order, so the header stays where it is drawn.
  return row.getByRole("cell").or(row.getByRole("rowheader")).nth(index);
}

/**
 * The name a contest's screens give a participant, the play tab's table and a
 * rejudge's plan among them: the full name, which the seed records only for
 * the feature accounts.
 */
export function nameOf(account: Account): string {
  if (!account.fullName) throw new Error(`the seed recorded no full name for ${account.login}`);
  return account.fullName;
}

/**
 * One standings row, found by what it shows of the participant: the staff
 * table their login, the play tab their name.
 */
export function standingsRow(table: Locator, name: string): Locator {
  return table.getByRole("row").filter({ hasText: name });
}

/** The Points cell of the standings row `standingsRow` finds. */
export async function pointsOf(table: Locator, name: string): Promise<Locator> {
  return cellUnder(table, standingsRow(table, name), "Points");
}
