/**
 * English is the source dictionary: its shape is the contract every other
 * locale must satisfy, so a missing translation is a type error before it is
 * a runtime one. Adding a language means adding a file and a row in config,
 * never touching a component.
 *
 * Text around a form comes in two kinds, and the key says which. A `hint` (or
 * `…Hint`) is a short rule that stays on screen under its field — a format, a
 * limit, what an empty field means — because it is what somebody needs before
 * they get it wrong. A `help` (or `…Help`) is an explanation, read once, and
 * sits behind a "?" (`components/ui/tooltip.tsx`). The split is the client's
 * own decision; a string that carried both was cut in two, the rule keeping
 * the old key. A new string that is unsure which it is stays a `hint`: hiding
 * something needed is worse than showing something extra.
 */
const en = {
  chrome: {
    product: "OlympDB Platform",
    signOut: "Sign out",
    language: "Language",
    /** The bar's burger wherever its destinations are folded, named for what a press does. */
    menu: {
      open: "Menu",
      close: "Close menu",
    },
    /** The accessible name of every "?" that opens a `help` text. */
    helpLabel: "Hint",
    /** The button that sends nothing, in every question asked before a step that cannot be taken back. */
    cancel: "Cancel",
    theme: {
      system: "Follow the system theme",
      light: "Switch to the light theme",
      dark: "Switch to the dark theme",
    },
  },
  auth: {
    signIn: {
      title: "Sign in",
      lede: "Sign in to take part in a contest or to run one.",
      login: "Login",
      password: "Password",
      submit: "Sign in",
      submitting: "Signing in",
      aside: "A crime, a database and a deadline. Write SQL, read the evidence, name who did it.",
      passwordChanged: "Your password has been changed. Sign in with the new one.",
      forgot: "Forgot password?",
      noAccount: "No account yet?",
      signUp: "Create an account",
      or: "or",
      continueWith: "Continue with {name}",
    },
    changePassword: {
      title: "Change your password",
      lede: "This account still uses a one-time password. Pick your own to continue.",
      current: "One-time password",
      next: "New password",
      confirm: "Repeat the new password",
      submit: "Save and continue",
      submitting: "Saving",
      note: "Changing it signs this account out everywhere. You will sign in again with the new password.",
    },
    signUp: {
      title: "Create an account",
      lede: "Sign up with your email address. A {signupCodeDigits}-digit code sent there confirms it.",
      fullName: "Full name",
      fullNameHint: "Letters, spaces, hyphens, apostrophes and periods.",
      fullNameTooLong: "That name is too long. Shorten it.",
      login: "Login",
      loginHint:
        "{signupLoginMin} to {signupLoginMax} characters: lowercase Latin letters, digits, _ and -, starting with a letter or a digit. Capitals become lowercase as you type.",
      email: "Email",
      emailHint: "The code that confirms the account is sent here.",
      password: "Password",
      passwordHint: "At least {passwordMin} characters.",
      confirm: "Repeat the password",
      submit: "Create the account",
      submitting: "Sending the code",
      haveAccount: "Already have an account?",
      signIn: "Sign in",
    },
    confirm: {
      title: "Confirm your email",
      lede: "Check the inbox of {email}. Enter the {signupCodeDigits}-digit code from the message here, in this browser.",
      code: "Code",
      codeHint: "{signupCodeDigits} digits.",
      submit: "Confirm",
      submitting: "Confirming",
      resend: "Send a new code",
      resendIn: "Send a new code in {seconds} s",
      resending: "Sending",
      resent: "A new code is on its way.",
      note: "No message? Look in the spam folder, or ask for a new code once a minute has passed.",
      startOver: "Sign up again",
      nothingToConfirm: "No sign-up is waiting for a code in this browser. Sign up to get one.",
    },
    forgot: {
      title: "Forgot your password?",
      lede: "Type your login or your email. If it matches an account with an email address, a link to set a new password is sent there.",
      login: "Login or email",
      submit: "Send the link",
      submitting: "Sending",
      sentTitle: "Check your email",
      sent: "If what you typed matches an account with an email address, a link to set a new password is on its way there. The link works once, for a limited time.",
      unavailable: "Password recovery by email is not available here. Ask the organisers to reset your password.",
      staff: "Organiser and administrator accounts are not reset by email: an administrator resets them.",
      backToSignIn: "Back to sign in",
    },
    reset: {
      title: "Set a new password",
      lede: "Choose a new password for your account. Every session of the account ends, and you sign in again with the new password.",
      next: "New password",
      confirm: "Repeat the new password",
      submit: "Save the password",
      submitting: "Saving",
      requestNew: "Ask for a new link",
    },
  },
  /**
   * The front page, which is the first thing a visitor handed a link sees.
   *
   * It is the one screen written for somebody who does not yet know what this
   * is, so its words explain rather than instruct. The installation's own name
   * and contact are not here: they come from its settings and are not
   * translated.
   */
  home: {
    lede: "A place to hold SQL olympiads. A real database, a real question, and an answer checked the moment it is sent — for a university course and for a school round alike.",
    hero: {
      signIn: "Sign in",
      mine: "My contests",
      browse: "See the contests",
    },
    how: {
      heading: "How it works",
      live: "A query is written against a live database, not against a description of one.",
      checked: "The answer is checked at once, and what did not match is named.",
      own: "Every participant gets their own copy of the database and their own clock.",
    },
    /**
     * The words around the still of the console. The statement itself, the
     * column names and the rows under them are the database's own content and
     * are not translated — what a reader in any language is owed is a name for
     * the frame and a plain sentence saying what the query asks.
     */
    console: {
      heading: "What a participant sees",
      lede: "A query written against a live database, and its answer directly beneath. This is that screen, standing still.",
      /** The title on the editor's tab, which says what the query asks. */
      tab: "who has no alibi",
      /** The accessible name of the statement, for a reader who is not looking at it. */
      queryLabel: "The example query: everyone with no alibi, most recently seen first",
    },
    /** The four figures. Captions only: the numbers come from the API. */
    numbers: {
      contests: "Contests held",
      participants: "Participants",
      queries: "Queries run",
      solved: "Questions solved",
    },
    contests: {
      heading: "Coming up and recently run",
      /** The link to a contest's public table, on the rows that have one. */
      table: "Results",
      /** The same link's accessible name, which carries the contest. */
      tableOf: "Results of {title}",
      /** The link to the whole archive, shown when the installation has it on. */
      archive: "The whole archive",
      /**
       * The alternative text of an uploaded cover.
       *
       * Only the uploaded one has any: a drawn cover is decoration, and the
       * title is printed over it either way, so naming the drawing would say
       * to a reader using their ears exactly what the line beneath already
       * says.
       */
      coverOf: "Cover of {title}",
      empty: {
        title: "Nothing to show yet",
        body: "No contest is open to the public here just now. The catalogue lists everything this installation runs.",
        action: "Open the catalogue",
        actionSignedOut: "Sign in to see the catalogue",
      },
    },
    organisers: {
      line: "Teaching a course, or running a round of your own?",
      link: "Sign in to organise",
    },
  },
  contests: {
    heading: "Contests",
    countLabel: "in the register",
    columns: {
      index: "no.",
      contest: "Contest",
      state: "State",
      enrollment: "Enrollment",
      starts: "Starts",
      mode: "Format",
    },
    status: {
      draft: "draft",
      published: "published",
      running: "running",
      finished: "finished",
      archived: "archived",
    },
    enrollment: {
      open: "open",
      invite_only: "by invitation",
    },
    mode: {
      single: "single question",
      multi: "question set",
    },
    until: "to",
    untitled: "Untitled contest",
    unscheduled: "not scheduled",
    empty: {
      title: "No contests yet",
      body: "Create the first one. It appears here and reaches participants once published.",
    },
    emptyFiltered: {
      title: "Nothing matched",
      body: "No contest fits the conditions you picked.",
      reset: "Clear filters",
    },
    loading: "Loading the contest list",
    failed: {
      title: "Could not load the contest list",
      body: "The server did not answer. Check the connection and try again.",
      retry: "Try again",
      reference: "Reference",
    },
  },
  /** The contest workspace: everything an author does to one contest. */
  profile: {
    heading: "Your account",
    lede: "Who you are signed in as, and what this account may do.",
    login: "Login",
    email: "Email",
    noEmail: "not set",
    roles: "Roles",
    noRoles: "none",
    changePassword: "Change password",
    signOut: "Sign out",
    signOutNote: "Ends this session on this device only.",
    failed: {
      title: "Could not load your account",
      body: "The server did not answer. Your session is still good — this is not a sign-out.",
    },
    /** The four numbers, and what to say when they alone did not arrive. */
    summary: {
      heading: "Your record",
      contests: "Contests",
      finished: "Finished",
      queries: "Queries run",
      solved: "Questions solved",
      failed: "Your numbers could not be loaded. Everything else on this page is unaffected.",
    },
    contests: {
      heading: "Your contests",
      failed: "Your contests could not be loaded. Reload the page to try again.",
      empty: {
        title: "You have not taken part yet",
        body: "A contest appears here as soon as you enrol in one, with your own result once it has ended.",
        action: "Find a contest",
      },
      truncated: "Showing your {count} most recent contests.",
      /** The one thing a running contest offers: the way back into it. */
      enter: "Enter the contest",
      starts: "Starts {when}",
      report: "Open your report on {title}",
      disqualified: "Disqualified",
      points: "points",
      solved: "solved",
      penalty: "penalty",
      /**
       * Said rather than left as a gap. The place is in the report, and the
       * report has one only once the table is open — a frozen table is not a
       * missing result, it is a result that is not public yet.
       */
      placePending: "Your place appears once the organiser opens the table.",
      /**
       * A different thing from a frozen table, and it needs a different
       * sentence: nothing is about to be revealed, because the contest never
       * opened. It is what somebody disqualified before the start is left
       * with, and the row still shows them their own work.
       */
      placeNotStarted: "This contest has not opened yet, so there is no table to place you on.",
    },
    /**
     * The report of one finished contest (design §2.2): four tabs in the
     * address, and the words each of them is written in.
     *
     * The queries and the answers say the same things the organiser's own
     * screens say, in the second person and without the address column: this
     * is a student reading what they themselves did, not staff reading what
     * somebody else did.
     */
    report: {
      back: "← Your profile",
      tabsLabel: "What you did in this contest",
      tabs: {
        summary: "Result",
        queries: "My queries",
        answers: "My answers",
        notes: "My notes",
      },
      csv: "CSV",
      csvHeading: "Download",
      csvLabel: "Download everything you ran in this contest, as CSV",
      /**
       * Said plainly and without the reason. The reason is the organiser's
       * note in the audit trail, which has access rules of its own.
       */
      disqualified: "You were disqualified from this contest. What you did is still yours to read.",
      result: {
        heading: "Your result",
        points: "Points",
        solved: "Solved",
        penalty: "Penalty",
        worked: "Time worked",
        noWorked: "not recorded",
        queries: "Queries",
        successful: "Successful",
        place: "Place",
        placeOf: "of {n}",
        placePending: "Your place appears once the organiser opens the table.",
        placeNotStarted: "This contest has not opened yet, so there is no table to place you on.",
        outsideTable: "This contest's published table does not carry your row, so there is no standing to show. What you did is below.",
        unplaced: "This contest gives a place to its winner and to nobody else.",
        unanswered: "You did not answer any question, so the table gives you no place.",
        winner: "You won this contest.",
        truncated: "Counted among the first {n} rows of the table.",
        notStarted: "You never started the clock in this contest.",
      },
      questions: {
        heading: "By question",
        empty: "This contest had no questions.",
        truncated: "You made more attempts than this report carries; the first {n} are counted here.",
        bonus: "bonus",
        bonusNote: "A bonus row shows the lost points it gave back, so the points add up to your total.",
        columns: {
          question: "Question",
          verdict: "Result",
          attempts: "Attempts",
          firstSolved: "First solved",
          points: "Points",
          penalty: "Penalty",
        },
        solved: "solved",
        unsolved: "not solved",
        never: "—",
      },
      queries: {
        status: "Status",
        anyStatus: "Any status",
        search: "Search your SQL",
        searchPlaceholder: "Text in the query",
        searchTooLong: "A search is at most {n} characters.",
        empty: "You ran no queries in this contest.",
        noMatch: "No query of yours matches these filters.",
        loadMore: "Load more",
        loading: "Loading…",
        durationMs: "{n} ms",
        rows: "{n} rows",
        show: "Show the query",
        hide: "Hide the query",
        copy: "Copy",
        copied: "Copied",
        copyFailed: "Could not copy",
        shortened: "The statement is shortened; the CSV has it whole.",
      },
      answers: {
        empty: "You answered nothing in this contest.",
        truncated: "Only your first {n} attempts are shown.",
        question: "Question {n}",
        attempt: "Attempt {n}",
        correct: "correct",
        wrong: "wrong",
        afterSolve: "after the solve, not counted",
        points: "{n} pts",
        queriesToggle: "Queries that led to it: {n}",
        noQueries: "No queries since your previous attempt.",
        moreQueries: "{n} later queries of this stretch are not shown; “My queries” and the CSV have them.",
        window: "Your queries after the previous attempt, on any question, and before this one.",
      },
      notes: {
        notes: "Notes",
        emptyNotes: "You left no notes.",
        tabs: "SQL tabs",
        noTabs: "You left no SQL tabs.",
        empty: "You left no notes and no SQL tabs in this contest.",
        asLeft: "Shown as you left them at the end. Nothing here is saved any more.",
      },
      problems: {
        forbidden: "This report is no longer yours to read.",
        tooOften: "Too many reads. Try again in {seconds} s.",
        failed: "Could not load. Try again.",
      },
    },
  },
  workspace: {
    backToRegister: "← All contests",
    untitled: "Untitled contest",
    breadcrumb: "Breadcrumb",
    /** The accessible name of the list of the workspace's sections. */
    sections: "Contest sections",
    /**
     * The name, edited from the heading rather than hunted for in settings.
     * One field is open by default — the language the contest falls back
     * to, which is what an author reaches for almost every time — and every
     * other declared language sits one click away, behind `otherLanguages`,
     * rather than crowding the short path.
     */
    titleEditor: {
      edit: "Edit title",
      heading: "Title and description",
      help: "How the contest is named wherever it appears, in each declared language.",
      title: "Title",
      description: "Short description",
      otherLanguages: "Other languages",
      cancel: "Cancel",
      close: "Close",
    },
    tabs: {
      overview: "Overview",
      story: "Story",
      questions: "Questions",
      people: "People",
      settings: "Settings",
      game: "Database",
      databases: "Databases",
      leaderboard: "Leaderboard",
      monitor: "Monitoring",
      clarifications: "Participant questions",
      rejudge: "Rejudge",
    },
    /**
     * The organiser's monitoring screen: the participants table and the live
     * feed of the whole contest. Flags and browser signals are named as hints
     * throughout, never as findings — the screen decides nothing for anybody.
     */
    /**
     * The staff desk for participants' questions and announcements
     * (ARCHITECTURE §6.5). A participant sees only their own questions, the
     * answers published for everyone, and the announcements.
     */
    clarifications: {
      lede: "Questions participants ask while the contest runs, and announcements to all of them. A participant sees only their own questions and the answers you publish for everyone.",
      states: "Which questions",
      waiting: "Waiting ({n})",
      answered: "Answered ({n})",
      emptyOpen: "No questions are waiting.",
      emptyAnswered: "Nothing has been answered yet.",
      asker: "{name} ({login})",
      askedAt: "Asked at {time}",
      general: "About the contest in general",
      about: "About question {n}",
      aboutTitled: "About question {n}: {title}",
      answerLabel: "Answer",
      counter: "{n} / {max}",
      visibility: "Who sees the answer",
      private: "Only the participant who asked",
      public: "Every participant",
      publicNote: "Publishing shows the question's text to every participant too, never who asked it.",
      decline: "Decline to answer",
      declineNote: "The participant is told you declined; a reply is optional.",
      markdownNote: "Answers and announcements are Markdown.",
      send: "Send answer",
      save: "Save changes",
      sending: "Sending…",
      sent: "Answer sent.",
      edit: "Edit answer",
      cancel: "Cancel",
      answeredBy: "Answered by {login} at {time}",
      answeredAt: "Answered at {time}",
      edited: "edited",
      declined: "declined",
      visibilityTag: { private: "private", public: "public" },
      announcements: "Announcements",
      announcementLabel: "New announcement",
      announcementNote: "Every participant sees it at once.",
      post: "Post announcement",
      posting: "Posting…",
      posted: "Announcement posted.",
      noAnnouncements: "No announcements yet.",
      postedAt: "Posted at {time}",
      older: "Show older",
      closed: "The contest is not running, so answers and announcements would reach nobody. The questions stay readable.",
      pollFailed: "Could not refresh the questions; trying again.",
      forbidden: "You may not answer this contest's questions.",
    },
    monitor: {
      lede: "What every participant is doing while it happens: the table adds it up, the feed lists it line by line.",
      notes: {
        hints: "Flags are hints, not verdicts. Absences and pastes are reported by the participant's own browser, which can be wrong or stay silent.",
        delay: "The feed runs about {feedSettleSeconds} seconds behind, so that nothing recorded late is ever skipped.",
        absenceAtEnd: "An absence is written when the participant comes back, so one still going on when the contest ends is not recorded.",
      },
      export: {
        heading: "Download",
        label: "Download everything the participants did, as CSV",
      },
      problems: {
        forbidden: "You no longer have access to monitoring on this contest. Live updates have stopped.",
        tooOften: "Too many refreshes. Live updates resume in {seconds} s.",
        failed: "Could not refresh. Trying again.",
      },
      table: {
        heading: "Participants",
        truncated: "Only the first {n} registrations are shown.",
        empty: "Nobody is registered yet.",
        noMatch: "No participant matches these filters.",
        count: "{shown} of {total}",
        never: "—",
        sortBy: "Sort by {column}",
        columns: {
          name: "Participant",
          status: "Status",
          flags: "Flags",
          queries: "Queries",
          queryErrors: "Errors",
          queryRejected: "Refused",
          correct: "Correct",
          wrong: "Wrong",
          pageLeft: "Absences",
          awayMs: "Away",
          pastes: "Pastes",
          ipChanges: "IP changes",
          parallelSessions: "Sessions",
          lastActivity: "Last seen",
        },
        filters: {
          flaggedOnly: "Flagged only",
          status: "Status",
          anyStatus: "Any status",
          search: "Search",
          searchPlaceholder: "Name or login",
        },
      },
      flags: {
        help: "What the flags mean",
        notProof: "A flag is a reason to look, not proof. The absence and paste flags rest on what the participant's browser reported.",
        multipleIps: {
          label: "IP",
          explain: "Several addresses: queries came from more than one address, or the address changed during the contest.",
        },
        parallelSessions: {
          label: "2 sessions",
          explain: "Parallel sessions: a second session used the same registration while the first was active.",
        },
        longAbsence: {
          label: "Away",
          explain: "Long absences: more than {longAbsenceMinutes} minutes away from the page in total, or more than {longAbsenceCount} absences. Reported by the browser.",
        },
        answerWithoutQueries: {
          label: "No query",
          explain: "Answer without queries: a correct answer with no successful query since the previous attempt.",
        },
        largePaste: {
          label: "Paste",
          explain: "Large paste: more than {largePasteChars} characters pasted into the SQL editor or an answer. Reported by the browser.",
        },
        identicalQueries: {
          label: "Same SQL",
          explain: "Identical queries: a successful query of at least {identicalQueryMinChars} characters matching another participant's, ignoring spaces and case.",
        },
      },
      feed: {
        heading: "Live feed",
        kindsLabel: "Show",
        all: "All",
        groups: {
          queries: "Queries",
          answers: "Answers",
          absences: "Absences",
          pastes: "Pastes",
          network: "Network",
          sessions: "Sign-ins",
          tabs: "Tabs",
          clock: "Clock",
        },
        empty: "Nothing has happened yet.",
        loadOlder: "Load older",
        loadingOlder: "Loading…",
        start: "This is the beginning.",
        newItems: "{n} new",
        toLatest: "Back to the latest",
        gap: "At least {n} events were not kept while this page was not being watched. The table counts them all; each participant's page and the CSV have them.",
        kind: {
          query: "query",
          answer: "answer",
          page_left: "away",
          paste: "paste",
          ip_changed: "address",
          parallel_session: "session",
          sign_in: "sign-in",
          sign_out: "sign-out",
          sign_in_failed: "sign-in",
          disqualified: "disqualified",
          started: "start",
          finished: "finish",
          tab_created: "tab",
          tab_renamed: "tab",
          tab_deleted: "tab",
        },
        queryStatus: {
          running: "running",
          ok: "ok",
          error: "error",
          rejected: "refused",
          timeout: "timeout",
        },
        describe: {
          answerCorrect: "Question {n}, attempt {attempt}: correct",
          answerWrong: "Question {n}, attempt {attempt}: wrong",
          answerAfterSolve: "Question {n}, attempt {attempt}: after the solve, not counted",
          pageLeft: "Away from the page for {duration}",
          paste: "Pasted {chars} characters into {target}",
          pasteRepeated: "Pasted {chars} characters into {target}, {count} times in a row",
          pasteTarget: { editor: "the SQL editor", answer: "an answer", notes: "the notes" },
          ipChanged: "Address changed: {from} → {to}",
          parallelSession: "A second session from {ip}",
          signIn: "Signed in",
          signInFrom: "Signed in from {ip}",
          signOut: "Signed out",
          signInFailed: "Failed sign-in",
          disqualified: "Disqualified",
          started: "Started the clock",
          finished: "Finished",
          tabCreated: "Opened tab “{title}”",
          tabRenamed: "Renamed tab “{from}” to “{to}”",
          tabDeleted: "Closed tab “{title}”",
          unknown: "Something this screen cannot describe yet",
        },
      },
      /**
       * One participant's page: the heading and five tabs, each a view of
       * the same record the contest screen adds up.
       */
      participant: {
        back: "All participants",
        csvLabel: "Download everything this participant did, as CSV",
        status: "Status",
        clock: "Clock",
        started: "Started {time}",
        notStarted: "Has not started",
        finished: "Finished {time}",
        notFinished: "Not finished",
        flags: "Flags",
        noFlags: "No flags",
        tabsLabel: "What this participant did",
        tabs: {
          timeline: "Timeline",
          queries: "SQL queries",
          answers: "Answers",
          workspace: "Workspace",
          sessions: "Sign-ins and networks",
        },
        range: {
          label: "Time range",
          from: "From",
          until: "Until",
          apply: "Show",
          clear: "Any time",
          invalid: "The end of the range must come after its beginning.",
        },
        queries: {
          status: "Status",
          anyStatus: "Any status",
          search: "Search the SQL",
          searchPlaceholder: "Text in the query",
          searchTooLong: "A search is at most {n} characters.",
          count: "{n} shown",
          empty: "No queries yet.",
          noMatch: "No query matches these filters.",
          loadMore: "Load more",
          loading: "Loading…",
          failed: "Could not load the queries.",
          retry: "Try again",
          durationMs: "{n} ms",
          rows: "{n} rows",
          noAddress: "no address",
          show: "Show the query",
          hide: "Hide the query",
          copy: "Copy",
          copied: "Copied",
          copyFailed: "Could not copy",
          shortened: "The statement is shortened; the CSV has it whole.",
        },
        answers: {
          empty: "No answers yet.",
          truncated: "Only the first {n} attempts are shown.",
          question: "Question {n}",
          attempt: "Attempt {n}",
          correct: "correct",
          wrong: "wrong",
          afterSolve: "after the solve, not counted",
          points: "{n} pts",
          queriesToggle: "Queries that led to it: {n}",
          noQueries: "No queries since the previous attempt.",
          moreQueries: "{n} later queries of this stretch, the ones closest to the attempt, are not shown; the queries tab and the CSV have them.",
          window: "Queries after the previous attempt, on any question, and before this one.",
        },
        workspace: {
          now: "Now",
          notes: "Notes",
          emptyNotes: "The notes are empty.",
          tabs: "SQL tabs",
          noTabs: "No tabs open.",
          history: "History",
          noHistory: "Nothing has been saved yet.",
          truncated: "Only the newest {n} revisions are listed.",
          closedTab: "closed tab",
          revision: "{from} – {to}, {size}",
          pick: "Choose a revision to see it and what changed since the one before.",
          loading: "Loading…",
          failed: "Could not load this revision.",
          body: "This revision",
          changes: "Changes from the previous revision",
          first: "The first revision of this document: every line is new.",
          identical: "Same text as the previous revision.",
          summary: "+{added} −{removed}",
          notExact: "Too much changed to compare line by line; the changed part is shown whole.",
          unchanged: "{n} unchanged lines",
          showMore: "Show more",
          added: "added, line {n}",
          removed: "removed, line {n}",
        },
        sessions: {
          addresses: "Addresses seen",
          noAddresses: "No address recorded yet.",
          empty: "No sign-ins, address changes or parallel sessions yet.",
          columns: { when: "When", event: "Event", address: "Address", browser: "Browser" },
          events: {
            sign_in: "Signed in",
            sign_out: "Signed out",
            sign_in_failed: "Failed sign-in",
            ip_changed: "Address changed",
            parallel_session: "Second session",
          },
        },
      },
    },
    game: {
      heading: "Game database",
      lede: "The SQL an olympiad's database is built from: the schema, the data, the clues. Every participant gets their own copy of this template, so rebuilding replaces everybody's copy — which is why it is refused once the contest is running.",
      label: "The game's SQL",
      placeholder: "CREATE TABLE guests (\n  id uuid PRIMARY KEY,\n  full_name text NOT NULL\n);",
      save: "Save and build",
      saving: "Saving…",
      saved: "Saved. The build has started.",
      frozen: "This contest's game can no longer be replaced.",
      size: "{n} KiB of {max} KiB",
      tooLong: "The script is longer than allowed and cannot be saved.",
      version: "version",
      database: "database",
      buildError: "The build failed",
      buildErrorLede: "These are PostgreSQL's own words. Fix the script and save again.",
      unavailable: "This installation has no game cluster configured, so there is nowhere to build a game database. Set GAME_PROVISIONER_DSN and restart the API.",
      sourceFile: "The active game was built from an uploaded file, not from the script below. Saving this script replaces it.",
      sourceBuilder: "The active game was described with the table builder below, not written as a script. Saving this script replaces it.",
      status: {
        absent: "no game",
        pending: "waiting to build",
        building: "building",
        ready: "ready",
        failed: "build failed",
        dropped: "removed",
      },
      // Asking for the game to be built again once its data has moved on —
      // game-build.tsx's own screen. `needs_build`'s three refusal codes
      // (game_not_editable, build_in_progress, no_game_yet) already have
      // their own sentences in `errors`; this is only the notice and the
      // button around them.
      build: {
        notice: "The data has changed since this game was built",
        // Its own sentence rather than `notice`: a game that failed to build
        // is not out of date, it does not exist, and telling an organiser
        // their data "has changed" would explain the wrong thing. The
        // failure's own words are `GameEditor`'s to show; this only says why
        // the button is here.
        failed: "The last build failed, so no database was made from this game",
        action: "Build again",
        building: "Building…",
      },
      // The second way to build this contest's game: a finished dump
      // instead of a script typed into the editor above. The twelve
      // refusals this feature can hand back (game_upload_* and
      // game_uploads_disabled) already have their own sentences in
      // `errors` — this is only the interface's own words around them.
      upload: {
        heading: "Load a finished dump",
        lede: "A finished dump instead of a script typed above — the schema, the data, everything already prepared. It is sent in pieces, so even a file of several gigabytes never has to fit in the browser's memory at once, and an interrupted upload can continue where it left off.",
        limitHint: "Up to {max}.",
        pick: "Choose file",
        resumeHeading: "An unfinished upload",
        resumeBody: "{filename}: {received} of {total} received. Choose the same file again to continue — this browser does not keep files between visits.",
        resumePick: "Choose the file again",
        resumeMismatch: "That is not the file the unfinished upload is waiting for: {filename}. Choose it again, or cancel it and start over.",
        resumeCancel: "Cancel it and start over",
        uploading: "Uploading…",
        progress: "{sent} of {total} ({percent}%)",
        rate: "{rate}/s",
        eta: "~{time} left",
        cancel: "Cancel",
        cancelConfirm: "Cancel this upload? What has been received so far is discarded.",
        keepUploading: "Keep uploading",
        retry: "Retry",
        completing: "Finishing…",
        done: "File received. The build has started.",
        sourceNote: "This is the file the active game was built from.",
        replace: "Upload a different file",
        viewHeading: "The file's contents",
        gotoLabel: "Line",
        gotoButton: "Go",
        prev: "Previous",
        next: "Next",
        jumpToError: "Jump to the failing line",
        totalLines: "{n} lines",
        windowTruncated: "This window hit its byte limit; the last line shown may be cut off.",
        windowError: "Could not load this part of the file.",
        loading: "Loading…",
      },
      // The third way to build this contest's game: tables and columns
      // described directly, filled with data as CSV or one row at a time,
      // with no SQL at all. The twenty-seven refusals this feature can hand
      // back (game_definition_* and game_table_*) already have their own
      // sentences in `errors`; several of them name a row or a column the
      // server found at fault, and `detailLabel` below is what introduces
      // that specific text.
      builder: {
        heading: "Table builder",
        lede: "A third way to build this contest's game, alongside the script above and a finished dump: describe its tables and columns directly, then fill them in — a CSV file at a time, or one row typed by hand. No SQL required.",
        structureHeading: "Structure",
        addTable: "Add table",
        removeTable: "Remove table",
        removeTableConfirm: 'Remove the table "{name}"? Any data already loaded into it stays on the server but is no longer part of this game.',
        tableNameLabel: "Table name",
        columnsHeading: "Columns",
        columnNameLabel: "Column name",
        columnTypeLabel: "Type",
        nullableLabel: "May be empty (NULL)",
        addColumn: "Add column",
        removeColumn: "Remove",
        primaryKeyLabel: "Primary key",
        emptyTables: "No tables yet. Add one to start describing this game's data.",
        limitTables: "{n} of {max} tables",
        limitColumns: "{n} of {max} columns",
        sizeHint: "{n} of {max} bytes",
        tooLarge: "The definition is larger than this installation allows and cannot be saved.",
        lockedTable: "This table already has {n} row(s). Remove them first to change its name, columns or primary key.",
        save: "Save structure",
        saving: "Saving…",
        saved: "Saved. The build has started.",
        columnTypes: {
          integer: "Integer",
          text: "Text",
          date: "Date",
          timestamp: "Timestamp",
          numeric: "Numeric",
          boolean: "Boolean",
        },
        detailLabel: "Details:",
        // The data half: one table's rows, viewed a page at a time, added by
        // hand or loaded from a CSV file — the same chunked, resumable-in-tab
        // upload the dump above uses, scoped to one table instead of the
        // whole game.
        data: {
          heading: "Data",
          noTables: "Describe at least one table above before adding its data.",
          dataDisabled: "This installation has no volume configured for table data, so rows can only be written in the SQL editor above.",
          selectTable: "Table",
          rowsHeading: "This table's rows",
          emptyRows: "This table has no rows yet.",
          gotoLabel: "Row",
          gotoButton: "Go",
          prev: "Previous",
          next: "Next",
          totalRows: "{n} row(s)",
          windowTruncated: "This window hit its byte limit; the last row shown may be cut off.",
          windowError: "Could not load this part of the table.",
          loading: "Loading…",
          addRowHeading: "Add a row",
          addRowButton: "Add row",
          adding: "Adding…",
          added: "Row added.",
          nullPlaceholder: "empty = NULL",
          deleteRow: "Delete",
          deleteRowConfirm: "Delete row {row}? This cannot be undone.",
          csvHeading: "Load rows from a CSV file",
          csvLede: "The file's first line must name this table's own columns, in order: {columns}.",
          pick: "Choose file",
          limitHint: "Up to {max}.",
          resumeHeading: "An unfinished upload",
          resumeBody: "{received} of {total} received. Choose the same file again to continue — this browser does not keep files between visits.",
          resumePick: "Choose the file again",
          resumeMismatch: "That file is not the size the unfinished upload is waiting for ({total}). Choose the right one, or cancel it and start over.",
          resumeCancel: "Cancel it and start over",
          uploading: "Uploading…",
          progress: "{sent} of {total} ({percent}%)",
          rate: "{rate}/s",
          eta: "~{time} left",
          cancel: "Cancel",
          cancelConfirm: "Cancel this upload? What has been received so far is discarded.",
          keepUploading: "Keep uploading",
          retry: "Retry",
          completing: "Finishing…",
          done: "File received.",
          replace: "Load a different file",
        },
      },
    },
    // The databases the game has produced, split from `game` into a section
    // of its own — see the `databases` route. `game` is what an author
    // writes; this is what running the contest does with it, which is why it
    // reads as a sibling of `game` rather than a field on it.
    databases: {
      heading: "The databases that exist",
      lede: "The spare pool and the copy each participant works in. Dropping one takes the database and nothing else: their answers, their score and their clock are kept elsewhere, and their next query rebuilds the database under the same name.",
      empty: "This contest has no databases yet. They are made once the game is built.",
      reclaimed: "This contest has ended, and its databases were removed once the time set for keeping them ran out. Answers, scores and every participant's log are kept.",
      unreachable:
        "The list of databases could not be read just now. This does not mean the contest has none — the game cluster did not answer. Reload in a moment; if it keeps happening, check that pg-game is running.",
      spare: "spare",
      formerParticipant: "the account was deleted",
      drop: "Drop",
      confirm:
        "Drop the database of “{who}”? Any query they are running right now is lost, and a fresh copy is made the next time they act. Their answers, their score and their clock are not touched.",
      sizeUnknown: "unknown",
      overQuota: "over size limit",
      overQuotaSince: "since {time}",
      truncated: "There are more databases than this list shows.",
      columns: {
        database: "Database",
        holder: "Held by",
        version: "Version",
        status: "State",
        size: "Size",
        created: "Made",
      },
      status: {
        provisioning: "being made",
        ready: "ready",
        failed: "failed",
        dropped: "removed",
      },
    },
    groups: {
      content: "Content",
      setup: "Setup",
    },
    notes: {
      none: "none",
    },
    timing: {
      fixed: "Shared window",
      individual: "Own time each",
    },
    progression: {
      free: "Any order",
      sequential: "In order",
    },
    scoring: {
      points: "Points",
      winner: "First to solve",
      icpc: "ICPC",
    },
    status: {
      terminal: "This contest has reached its final state.",
      move: {
        draft: "Return to draft",
        published: "Publish",
        running: "Start",
        finished: "Finish",
        archived: "Archive",
      },
    },
    /**
     * The contest as a file (docs/ARCHITECTURE.md §9.1, "A contest package, as JSON"). The lede
     * says what is in it and, in the same breath, why the control is on a
     * page only editors reach: it is the answer key.
     */
    export: {
      heading: "Export",
      lede: "The whole contest as one file: its languages and titles, the story in each of them, every question with its choices and reference answers, the SQL policy and the game script. It is a full answer key, so it is offered only to those who may edit the contest.",
      label: "Download the contest package as JSON",
    },
    gate: {
      heading: "Ready to publish",
      ready: "Everything the gate asks for is in place.",
      readyBadge: "ready",
      blocked: "Publishing is held until the following is done.",
      blockedBadge: "not ready",
      unavailable: "The remaining work could not be checked right now.",
      done: "done",
      missing: "missing",
      notStarted: "not started",
      questionsMissing: "{n} without text",
      columns: {
        language: "Language",
        title: "Title",
        story: "Story",
        questions: "Questions",
      },
      problems: {
        no_languages: "The contest declares no language.",
        missing_contest_translation: "A title is missing in a declared language.",
        no_story: "There is no story yet.",
        missing_story_translation: "The story is missing in a declared language.",
        no_questions: "There are no questions yet.",
        single_mode_needs_one_question: "A single-question contest must have exactly one question.",
        missing_question_translation: "A question has no text in a declared language.",
        missing_choice_label: "A choice has no label in a declared language.",
        no_reference_answer: "A question has no reference answer, so nothing could mark it.",
        no_schedule: "The contest has no start, or no end. An end is needed even when each participant is timed individually and no shared start matters: a participant's own timer ends their work, but the contest's end is the only thing that finishes the contest, freezes the leaderboard and releases the game databases.",
        choice_needs_attempt_limit: "A choice question has no attempt limit, or one above its number of options minus its number of correct options, so the options could be sent one after another until a correct one comes up. Set that question's attempt limit to at most its number of options minus its number of correct options.",
        sequential_needs_max_attempts: "A question has no attempt limit, so a participant stuck on it in sequential order could never move on.",
        sequential_hides_question: "A hidden question in sequential order has another question after it, which could never be reached.",
        winner_needs_final: "Scoring is first to solve, but no question is a final one, so nobody could win.",
        winner_final_hidden: "Scoring is first to solve, but every final question is hidden. A hidden question can never be answered, so nobody could win. Show at least one final question to participants.",
        every_question_hidden: "Every question is hidden. A hidden question can never be answered, so participants would have nothing to do. Show at least one question to participants.",
        bonus_needs_points: "A question is marked as a bonus, but only Points scoring has bonus questions. Untick it or switch the scoring to Points.",
        no_regular_question: "Every question is a bonus, so nobody could score: a bonus only gives back points lost on regular questions.",
        winner_final_needs_attempt_limit: "A final question has no attempt limit while scoring is first to solve, so the contest could be won by trying candidates one after another.",
        leaderboard_freeze_exceeds_window: "The leaderboard freeze starts before the contest does, or the contest has no end to count it back from.",
        staff_registered: "A participant's account administers every contest, so it already reads this contest's reference answers and its unfrozen leaderboard. Remove them from the roster before publishing, or take the permission away from the account.",
        cover_needs_attribution: "The uploaded cover has no line saying whose picture it is. Add one, or remove the cover and let the contest wear its drawn one.",
        no_game: "The olympiad's database is not built yet, is still building, or its last build failed, so no participant would have a database to query. Build it on the Database tab and wait for the build to finish.",
      },
    },
    story: {
      heading: "The crime story",
      lede: "What a participant reads before they open the database. Every declared language needs one.",
      fallback: "default",
      placeholder: "The greenhouse was locked from the inside…",
      unavailable: "This browser cannot run the formatted editor, so the story is shown as Markdown. Everything still saves; only the preview is missing. Safari needs version 16.4 or newer.",
      expand: "Open full screen",
      collapse: "Close full screen",
      preview: "Preview",
      previewEmpty: "Nothing to show yet.",
      save: "Save the story",
      saving: "Saving",
      saved: "Saved.",
      noLanguages: "This contest declares no language yet. Choose one in Settings first.",
      pdf: "Download PDF",
      pdfMaking: "Making the PDF…",
      pdfUnsaved: "The file is made from the saved text. Save your changes first.",
      pdfEmpty: "Nothing is saved in this language yet.",
      pdfFailed: "The PDF could not be made. Try again.",
    },
    // The table descriptions, edited on the story's page and shown to
    // participants on a tab of their own.
    schemaNotes: {
      heading: "Table descriptions",
      lede: "Optional. Participants read it on a Tables tab beside the story, in their own language or, where that one is empty, in the default language. With every box empty, the tab is not shown.",
      catalogueHint: "Turning off “May read the system catalog” hides the schema panel, not this document: it is your own contest content. If working out the tables is part of the puzzle, leave it empty.",
      placeholder: "`suspects` — one row per person of interest…",
      unavailable: "This browser cannot run the formatted editor, so the descriptions are shown as Markdown. Everything still saves; only the preview is missing. Safari needs version 16.4 or newer.",
      save: "Save the table descriptions",
      saving: "Saving",
      saved: "Saved.",
      empty: "Nothing written in this language.",
    },
    questions: {
      heading: "Questions",
      lede: "What the participant is asked, in the order they meet it.",
      single: "This contest is set to one question. The gate refuses a second.",
      add: "Add a question",
      adding: "Adding",
      empty: {
        title: "No questions yet",
        body: "Add the first one. A question needs text in every declared language and at least one reference answer before the contest can be published.",
      },
      columns: {
        ord: "no.",
        question: "Question",
        kind: "Kind",
        points: "Points",
        state: "State",
      },
      kind: {
        text: "typed answer",
        choice: "one of several",
        final: "the verdict",
      },
      hidden: "hidden",
      hiddenHint: "Exists in full, and is not shown. Working out what is being asked is part of the task.",
      bonus: "bonus",
      noAnswer: "no reference answer",
      missingText: "{n} without text",
      untitled: "Question without text",
      moveUp: "Move up",
      moveDown: "Move down",
      remove: "Delete",
      removing: "Deleting",
      confirmRemove: "Delete this question and its answers?",
      frozen: "The contest has started. Questions can no longer be changed.",
      frozenAnswersOpen: "The contest has started. Questions can no longer be changed, apart from their reference answers, which can still be corrected on each question's page.",
    },
    question: {
      back: "← All questions",
      heading: "Question {n}",
      save: "Save",
      saving: "Saving",
      saved: "Saved.",
      shape: {
        heading: "What kind of question",
        help: "How it is answered, what it is worth, and whether the participant sees it at all.",
        kind: "Kind",
        kindHint: {
          text: "the participant types the answer",
          choice: "the participant picks one of the options below",
          final: "the closing verdict: who did it",
        },
        points: "Points",
        pointsHelp: "What a correct answer is worth.",
        attempts: "Attempts",
        attemptsHint: "Leave empty for unlimited.",
        unlimited: "unlimited",
        sequentialNeedsAttempts: "This contest opens questions in order (Settings → Its shape). A question left unlimited here blocks publishing: a participant stuck on it would have nothing left to move on to.",
        sequentialIcpcUnlimited: "Scoring is ICPC, so publishing needs no attempt limit: a wrong attempt already costs penalty time. A participant who cannot solve this question stays on it and never reaches the ones after it.",
        winnerFinalNeedsAttempts: "Scoring is first to solve, and the first correct final answer wins outright while a wrong one costs nothing. A final question left unlimited here blocks publishing: it could be won by trying candidates one after another.",
        penalty: "Penalty per wrong attempt, %",
        penaltyHelp: "Percent of this question's own points, lost for every wrong attempt already made on it. Never takes the question below zero.",
        penaltyPreview: "Right now, a wrong attempt costs {n} of {points} points.",
        choices: "Option identifiers",
        choicesHint: "Short, stable, language-independent — a, b, c.",
        choicesHelp: "The answer is one of these, never a label, which is what keeps checking independent of the language read.",
        visible: "Show this question to participants",
        visibleHelp: "A hidden question exists in full — points, reference answers and all. Working out what is being asked becomes part of the task rather than a line of instructions.",
        hiddenLastVisible: "No other question is shown. Hidden, this one blocks publishing: participants would have nothing they could answer.",
        hiddenWinnerFinal: "Scoring is first to solve and no other final question is shown. Hidden, this one blocks publishing: a hidden question can never be answered, so nobody could win.",
        bonus: "Bonus question",
        bonusHint: "Answered correctly, it gives back up to its points from the penalty the participant's wrong attempts have cost, never more than that penalty. It earns nothing else, a wrong answer to it costs nothing, and the attempt limit still applies.",
        bonusPointsOnly: "Only Points scoring has bonus questions: under First to solve or ICPC there is no penalty for one to give back.",
        bonusNoPenalty: "Not used for a bonus question: a wrong answer to it costs nothing.",
      },
      texts: {
        heading: "What it asks",
        help: "The question in every declared language — a short title, its wording — and a label for each option.",
        placeholder: "Who was in the greenhouse at midnight?",
        choiceLabel: "Label for option",
        title: "Title",
        titleHint: "Optional, one line. Participants see it first, with the wording folded under it. It is saved only with a wording in the same language.",
        // The bound is 200, which takes the plural in every locale.
        titleCounter: "{n} of {max} characters",
        body: "Wording",
      },
      answers: {
        heading: "What counts as right",
        help: "Reference answers have no language: the game database is English throughout, so an answer read out of it is English whatever language the story was told in. A transliterated spelling is simply another row.",
        value: "Answer",
        pick: "Pick an option",
        matchKind: "Comparison",
        match: {
          exact: "exactly",
          exact_ci: "ignoring case",
          regex: "regular expression",
        },
        addRow: "Another answer",
        removeHint: "Clear an answer and save to remove it.",
        regexHint: "A regular expression must match the whole answer, as if written between ^ and $: (?i)john\\s+smith accepts \"John Smith\" but not a list that merely contains it. Spaces around the submitted answer are ignored.",
        afterStart: "The contest has started, so only the reference answers can still change. Saving them changes no score by itself: a rejudge regrades the answers already given.",
        rejudge: "Rejudge this question",
        choiceCapExceeded: "With these answers the attempt limit no longer stops anybody trying the options one after another until a correct one comes up: the limit must be at most the number of options minus the number of correct options. It can no longer change, since the contest has started, so the answers are saved all the same.",
      },
    },
    /**
     * Grading the answers already given again, by the reference answers as
     * they are now: a preview of who gains and who loses, then the apply.
     * "Losing" covers points and, where the contest scores none, the solve.
     */
    rejudge: {
      heading: "Rejudge",
      lede: "Grade the answers already given again, by the reference answers as they are now. The preview shows who gains and who loses; nothing changes until you apply it.",
      participants: {
        legend: "Participants",
        axis: { all: "All participants", chosen: "Chosen participants" },
        search: "Add a participant",
        placeholder: "Login or name",
        help: "Each participant you choose joins the list below.",
        none: "Nobody is chosen yet.",
        remove: "Remove",
        removeNamed: "Remove {name} from the list",
        full: "One rejudge names at most {rejudgeMaxRegistrations} participants. To rejudge more, choose all of them.",
        everyone: "Everyone",
        everyoneNote: "Everyone is ticked: the rejudge also covers anyone who registers after this table was loaded.",
        tickShown: "Tick every row shown",
        after: "After preview",
        marks: { loses: "loses", gains: "gains", changes: "changes" },
      },
      questions: {
        legend: "Questions",
        axis: { all: "All questions", chosen: "Chosen questions" },
        chip: "Q{n}",
        none: "Choose at least one question.",
      },
      preview: "Preview",
      previewing: "Previewing…",
      scopeChanged: "The choice changed since this preview. Preview again to see what the rejudge would change now.",
      previewAgain: "Preview again to see what the rejudge would change now.",
      facts: {
        examined: "Participant and question pairs examined",
        changed: "Pairs that change",
        reopened: "Reopened during the contest",
        net: "Net change in points",
      },
      nothing: "Nothing would change: every answer in this choice is already graded by the reference answers as they are.",
      losing: { one: "Losing: {n} participant", few: "Losing: {n} participants", many: "Losing: {n} participants", other: "Losing: {n} participants" },
      gaining: { one: "Gaining: {n} participant", few: "Gaining: {n} participants", many: "Gaining: {n} participants", other: "Gaining: {n} participants" },
      neither: "Changed without gaining or losing",
      movedSolve: {
        losing: "A row whose grade reads the same before and after loses by its solve, which now comes at a later attempt.",
        gaining: "A row whose grade reads the same before and after gains by its solve, which now comes at an earlier attempt.",
      },
      columns: { participant: "Participant", question: "Question", before: "Before", after: "After", total: "Total" },
      correct: "correct",
      wrong: "wrong",
      total: "{from} → {to}",
      unnamed: "Unnamed participant",
      truncated: "The list shows the first {shown} of {total} changes; every count above covers them all.",
      confirm: {
        one: "I understand that {n} participant will lose points or a solve",
        few: "I understand that {n} participants will lose points or a solve",
        many: "I understand that {n} participants will lose points or a solve",
        other: "I understand that {n} participants will lose points or a solve",
      },
      apply: "Apply rejudge",
      applying: "Applying…",
      applied: "Rejudge applied. The leaderboard and the participants' results show the new grades.",
      standings: "Open the leaderboard",
    },
    people: {
      heading: "People",
      lede: "Who runs this contest, and who takes part in it.",
      noAccess: "You do not have the rights to see the people on this contest.",
      columns: {
        person: "Person",
        role: "Role",
        state: "State",
        started: "Started",
        score: "Score",
      },
      role: {
        owner: "owner",
        manager: "manager",
      },
      registration: {
        registered: "enrolled",
        active: "in progress",
        finished: "finished",
        disqualified: "disqualified",
      },
      managers: {
        heading: "Staff",
        help: "A manager may edit the contest and its content. The owner is not granted or revoked here: handing a contest over is a separate act, not a side effect of editing a list.",
        add: "Appoint a manager",
        addAction: "Appoint",
        adding: "Appointing",
        revoke: "Remove",
      },
      // Shared by the manager picker and the one-person participant picker
      // below — one vocabulary for one control, used in two places.
      picker: {
        placeholder: "Search by login, name or email…",
        helpText: "Type to search. Arrow keys move through the results, Enter chooses one, Escape closes the list.",
        searching: "Searching…",
        noResults: "No matches",
        searchFailed: "The search could not be reached. Try again.",
        change: "Change",
        selected: "Selected: {name} ({login})",
      },
      participants: {
        heading: "Participants",
        help: "Everybody enrolled, and where each of them has got to.",
        countLabel: "enrolled",
        notStarted: "not started",
        untrustedEmail: "not a verified @{domain} address",
        remove: "Remove",
        disqualify: "Disqualify",
        confirmDisqualify: "Disqualify this participant? Everything they have done stays on the record.",
        confirmRemoveEnded: "Remove “{name}” from a contest that is over?",
        confirmRemoveEndedBody: "They never started, but their registration will disappear from the contest's record.",
        empty: {
          title: "Nobody is enrolled yet",
          body: "Paste a list of logins below, or leave enrolment open and let participants sign themselves up.",
        },
      },
      addOne: {
        heading: "Add one participant",
        help: "Search for somebody by login, name or email, then choose them from the list. To add many at once, use the list below instead.",
        action: "Add",
        adding: "Adding",
      },
      import: {
        heading: "Add participants",
        hint: "One login per line, or separated by commas.",
        help: "For adding many at once. A line that cannot be added is reported with its reason; the rest still go in.",
        placeholder: "st12345\nst12346\nst12347",
        action: "Add them",
        importing: "Adding",
        added: "{n} added.",
        reason: {
          unknown_account: "no such account",
          already_enrolled: "already enrolled",
          account_blocked: "account is blocked",
          staff_member: "is or was on this contest's staff",
        },
      },
    },
    /** Re-reads the page, offered under a refusal that a fresh copy answers. */
    reload: "Reload the page",
    settings: {
      heading: "Settings",
      lede: "Everything about this contest that is configuration rather than content.",
    save: "Save",
      saving: "Saving",
      saved: "Saved.",
      schedule: {
        heading: "When it runs",
        help: "The window stays editable while the contest is running: extending it after a power cut is exactly what a running contest needs.",
        startsAt: "Starts",
        endsAt: "Ends",
        endsAtIndividualHint: "Optional for individual timing. Left empty, the contest stays running until you finish it yourself — nothing ends it automatically.",
        enrollmentDeadline: "Enrolment closes",
        enrollmentDeadlineHint: "Optional. Left empty, enrolment stays open until the contest starts — under individual timing, until it finishes.",
        grace: "Databases kept after the end, minutes",
        graceHelp: "How long each participant's copy of the game database is kept after the contest finishes, before it is deleted. 0 means the installation's default. It gives no extra time to answer.",
        timezone: "Times are the university's local time (Europe/Chisinau).",
      },
      shape: {
        heading: "Its shape",
        help: "These stop being editable when the contest starts: people are already answering under them.",
        format: "Question format",
        timing: "Timing",
        duration: "Minutes per participant",
        durationHint: "Counted from the moment each participant first opens the contest, and never past the contest's end.",
        order: "Question order",
        orderHelp: "Any order lets a participant answer any open question whenever they like. In order opens the next question only once the previous one is closed — answered correctly, or every attempt spent.",
        sequentialWarning: "In order needs every question to have an attempt limit. A question left unlimited traps a stuck participant with nothing left to do, so publishing is refused until every one has a limit.",
        sequentialIcpcNote: "Under ICPC scoring an attempt limit is optional, since a wrong attempt already costs penalty time. A question left unlimited keeps a participant who cannot solve it on that question; publishing is not blocked.",
        scoring: "Scoring",
        scoringHelp: "Points sums every question's own points, penalty included. First to solve has only a winner: whoever is first to answer the final question correctly. ICPC ranks by how many questions are solved and, at a tie, by penalty time — a question's own points are not used.",
        winnerIgnoresPenalty: "The per-attempt penalty set on each question is ignored while scoring is first to solve.",
        icpcPenalty: "Penalty per wrong attempt, minutes",
        icpcPenaltyHint: "Added to a registration's penalty time for every wrong attempt made on a question it later solves. From 0 to {icpcPenaltyMaxMin}; cannot change once the contest starts.",
      },
      leaderboard: {
        heading: "Leaderboard",
        help: "Participants and anyone with the public link see the table. The staff always see it live.",
        freeze: "Freeze",
        freezeNone: "No freeze",
        freezeBefore: "Before the end",
        freezeHelp: "From this moment until you reveal the results, everybody but the staff sees the table as it stood. Answers still count as usual. Cannot change once the contest starts.",
        freezeAmount: "How long before the end",
        unitMinutes: "minutes",
        unitHours: "hours",
        names: "Name participants by",
        namesLogin: "Login",
        namesFullName: "Full name",
        namesPublicHint: "The table is open to anyone with the link, so full names become visible to them.",
      },
      prizes: {
        heading: "Prize places",
        help: "How many places down the standings earn each prize. Everybody else shows a dash. Only what the table shows changes, so this stays open while the contest runs and after it ends, until it is archived.",
        first: "First prizes",
        second: "Second prizes",
        third: "Third prizes",
        hint: "From 0 to {prizePlacesMax} each. Ties share a place, so a tie on a boundary takes the better prize. A participant who scored nothing gets no prize. With all three at 0 nobody gets a prize.",
        winnerHint: "In winner mode these counts do not apply: the one winner holds the first prize.",
      },
      grace: {
        heading: "Keep the databases longer",
        help: "Participants' databases are deleted when the grace period after the end runs out. A longer period counts again from the moment you save it.",
        inForce: "In force: {n} minutes",
        inForceDefault: "In force: the installation's default",
        label: "Keep for, minutes from now",
        hint: "Longer than the period in force, and at most {gracePeriodMaxMin} minutes ({gracePeriodMaxDays} days). Databases already deleted do not come back.",
      },
      deleteDraft: {
        heading: "Delete this draft",
        body: "Deletes the draft with its story, questions, roster and databases. This cannot be undone. A contest that was ever published can only be archived.",
        action: "Delete draft",
        confirm: "Delete the draft \"{title}\" and everything in it? This cannot be undone.",
      },
      archive: {
        heading: "Archive",
        help: "Whether this contest appears in the archive once it ends. Results open by direct link either way.",
        visibility: "After the contest ends",
        visibilityOpen: "Open: listed in the archive and on the front page",
        visibilityClosed: "Closed: in no list; results by direct link only",
        selfRegistrationOpen: "A contest with self-registration is always open.",
        tasks: "Show the tasks in the archive",
        tasksHint: "Off by default. On, the archive shows the story and the visible questions as participants saw them; reference answers never appear.",
        switchedOff: "The archive is switched off on this installation. These choices take effect when an administrator turns it on.",
      },
      access: {
        heading: "Who may enter, and from where",
        help: "Checked on every attempt, against the address the trusted proxy reports — never against a header. An address that cannot be read is refused rather than allowed.",
        enrollment: "Enrolment",
        network: "Allowed networks",
        networkHint: "CIDR ranges, separated by commas. Empty means anywhere.",
        rate: "Queries per minute",
        rateHint: "SQL queries each participant may run per minute. 0 means the installation's limit; a value above that limit has no effect.",
        resultDownload: "Participants may download a result as CSV",
        resultDownloadHint: "On by default. A change reaches a page a participant already has open when they next reload it. Switching it off only hides the “Download CSV” button: the rows can still be selected and copied from the table.",
        schemaDiagram: "Participants may open the schema as a diagram",
        schemaDiagramHint: "On by default. A change reaches a page a participant already has open when they next reload it. Switching it off only removes the “Diagram” button: the tables, columns and foreign keys stay listed in the schema panel.",
        trustedDomainOnly: "Only verified @{domain} addresses",
        trustedDomainOnlyNoDomain: "Only verified addresses in the site's own domain",
        trustedDomainOnlyHint: "Applies when participants join by themselves: the account needs a confirmed address in this domain or one of its subdomains. People you add here, one by one or from a list, are not checked.",
        trustedDomainUnset: "This site has no email domain set, so while this is on nobody can join the contest by themselves.",
      },
      languages: {
        heading: "Languages",
        help: "Every declared language needs a full set of texts before the contest can be published. The title itself is edited at the top of this workspace now — this is only where a language enters or leaves the set.",
        fallback: "default",
        warning: "Dropping a language drops its titles, its story and its question texts with it.",
      },
      policy: {
        heading: "SQL access",
        help: "What participants may do to their own copy of the game database. It freezes with the content: a policy that moved mid-contest would give participants different rights depending on when they connected.",
        mode: "Mode",
        modes: {
          read_only: "read only",
          read_write: "reading and writing",
        },
        tables: "Writable tables",
        tablesHint: "Lowercase names of tables in schema public, separated by commas.",
        tablesHelp: "These become GRANT statements, so anything else is refused here rather than at the database.",
        createView: "May create views",
        ownTables: "May create their own tables",
        tempTables: "May create temporary tables",
        catalog: "May read the system catalog",
        quota: "Disk quota factor",
        quotaHint: "A multiple of the game database's own size.",
      },
      cover: {
        heading: "Cover",
        help: "The picture on this contest's card on the front page, and above its story. Whatever is uploaded is cropped to 16:9, resized and re-encoded, so what visitors receive is a file this service wrote — the location tag on a photograph, and anything else hiding in the original, does not travel with it.",
        hint: "JPEG, PNG or WebP, up to {coverMaxMb} MB and {coverMaxPixels} pixels on a side. SVG is not accepted, whatever is inside it.",
        file: "Picture",
        choose: "Choose a picture",
        currentAlt: "This contest's cover",
        drawnAlt: "The cover drawn for this contest",
        drawn: "Nothing uploaded. This contest wears the cover drawn for it — a cover of its own, not a gap where one should be.",
        notYetUploaded: "Chosen, not yet uploaded.",
        attribution: "Whose picture it is",
        attributionHint: "Required for an uploaded picture: the photographer or the source, and the licence. A contest wearing a picture with nobody credited is refused at publishing, not here.",
        attributionMissing: "Say whose picture this is before it goes up.",
        upload: "Upload",
        replace: "Replace",
        uploading: "Uploading",
        uploaded: "Uploaded.",
        remove: "Remove the picture",
        removing: "Removing",
        removed: "Removed — the drawn cover is back.",
      },
    },
    facts: {
      heading: "How it is set up",
      timing: "Timing",
      enrollment: "Enrollment",
      duration: "Each participant has",
      minutes: "{n} minutes",
      wholeWindow: "the whole window",
      languages: "Languages",
      none: "none",
      network: "Allowed network",
      anywhere: "anywhere",
      contentWindow: "Story and questions",
      open: "still editable",
      frozen: "frozen — the contest has started",
      updated: "Last changed",
    },
    create: {
      action: "New contest",
      heading: "A new contest",
      lede: "Only what has to be decided now. The schedule and the network rules stay editable later; these do not.",
      submit: "Create",
      submitting: "Creating",
      languages: {
        legend: "Languages",
        help: "The languages this contest is authored in. Every one of them needs a full set of texts before it can be published.",
        fallback: "default",
      },
      titles: {
        legend: "Title",
        hint: "The default language needs one; the others can be filled in later.",
        help: "How the contest is named wherever it appears.",
        title: "Title",
        description: "Short description",
        optional: "Optional",
      },
      format: {
        legend: "Question format",
        help: "A set of questions, or one question carrying the whole contest. This stops being editable once the contest starts.",
      },
      timingGroup: {
        legend: "Timing",
        help: "Everyone against one window, or each participant against their own clock.",
        duration: "Minutes per participant",
        durationHint: "Counted from the moment each participant first opens the contest, and never past the contest's end.",
      },
      enrollmentGroup: {
        legend: "Who may enter",
        help: "Open lets anyone sign themselves up. By invitation means you add the list.",
      },
    },
  },
  /** The participant's own screens. Staff words live under `contests`. */
  settings: {
    heading: "Installation",
    lede: "What this copy of the product calls itself. Changed here rather than in a deploy — everything on this screen is a decision about your organisation, not about how the server runs.",
    name: "Name",
    nameHelp: "Shown in the bar and on the sign-in screen.",
    contact: "Contact email",
    contactHint: "Shown to participants and in the email with their sign-in details. Left empty, no address is offered.",
    contactHelp: "Where a participant writes when something goes wrong.",
    feedback: "Feedback address",
    feedbackHint: "A full https address, such as a form. Left empty, no link is shown.",
    feedbackHelp: "Participants see a feedback link in their profile, and on the olympiad screen before it starts and once it is over — never while they can still act, where opening another tab would be reported to the organiser as leaving the page. It opens in a new tab.",
    mailLanguage: "Email language",
    mailLanguageHint: "The language of every email this installation sends, such as sign-in details.",
    mail: {
      heading: "Email",
      on: "Email: on, sending as {address}",
      off: "Email: off (SMTP is not configured)",
      hint: "The test message goes to the email address on your own account.",
      send: "Send a test message",
      sending: "Sending",
      sent: "Sent to {address}",
    },
    images: {
      heading: "Marks",
      hint: "PNG, JPEG, GIF or WebP, up to {imageMaxKb} KB and {imageMaxEdge} pixels on a side. SVG is not accepted.",
      help: "The format is read from the file itself, so renaming one does not change it. An .ico is not needed — every current browser takes a PNG as a tab icon. SVG is refused because it is an executable document: served from this address, it would run with an administrator's reach.",
      logo: "Logo",
      logoHelp: "In the bar and on the sign-in screen. A wide mark reads best.",
      logoDark: "Logo for the dark theme",
      logoDarkHelp: "Optional. Shown in the bar when the interface is dark; without it the logo above is used.",
      icon: "App icon",
      iconHelp: "Square, for a home screen or a bookmark tile.",
      favicon: "Tab icon",
      faviconHelp: "Square and small — it is read at 16 pixels.",
      faviconDark: "Tab icon for the dark theme",
      faviconDarkHelp: "Optional. The browser shows it when its own theme is dark; without it the tab icon above is used.",
      upload: "Choose a file",
      replace: "Replace",
      remove: "Remove",
      none: "Nothing uploaded — the product's own mark is used.",
      noneDark: "Nothing uploaded — the one above is used.",
    },
    save: "Save",
    saving: "Saving",
    saved: "Saved",
    loading: "Loading the settings",
    archive: {
      heading: "Contest archive",
      help: "A page, in every signed-in person's menu, listing the contests already held that their organisers left open. Off, it does not exist for anyone; what organisers chose is kept.",
      on: "On",
      off: "Off",
      switchOn: "Turn the archive on",
      switchOff: "Turn the archive off",
    },
    integrations: {
      heading: "Integrations",
      lede: "Sign-in services this installation is connected to. Their credentials stay in the server's environment; only the switch is kept here.",
      notConfigured: "Not configured",
      toConfigure: "Set these in the server's environment:",
      on: "On",
      off: "Off",
      redirectUri: "Redirect URI",
      copy: "Copy",
      copied: "Copied",
      copyFailed: "Could not copy",
      noPublicUrl: "Set PUBLIC_URL to see this address.",
      switchOff: "Switch off",
      switchOn: "Switch on",
      note: "Switched off, its button disappears and its sign-ins are refused. Links already made are kept, and switching it back on restores them. Someone who only ever signed in this way can set a password through password recovery when their account has an email address and mail is on; staff cannot, so reset theirs yourself. If you sign in only this way yourself, do not switch it off.",
    },
    failed: {
      title: "Could not load the settings",
      body: "The server did not answer. Check the connection and try again.",
      retry: "Try again",
      reference: "Reference",
    },
  },
  accounts: {
    heading: "Accounts",
    countLabel: "in the register",
    card: {
      profile: "Details",
      fullName: "Full name",
      email: "Email",
      roles: "Roles",
      rolesHint: "Changing them ends the account's open sessions.",
      rolesHelp: "What this account may do across the installation.",
      save: "Save",
      saving: "Saving",
      saved: "Saved",
      danger: "Access",
      block: "Block",
      unblock: "Unblock",
      blockNote: "A blocked account cannot sign in, and its open sessions end at once.",
      resetPassword: "Reset password",
      resetNote: "Issues a new one-time password and ends every session this account holds.",
      handover: "Hand this over to its owner. It is shown once and cannot be retrieved again.",
      unlockSignIn: "Clear sign-in lockout",
      unlockSignInNote:
        "Forgets the failed sign-in attempts counted against this account, so its owner can try again now instead of waiting up to {signInLockoutMinutes} minutes. Attempts counted against an address are kept.",
      unlockSignInConfirmTitle: "Clear the sign-in lockout for {login}?",
      unlockSignInConfirmBody:
        "Do this once you know it is the owner trying to sign in: anybody guessing the password gets their attempts back too.",
      unlockSignInConfirm: "Clear lockout",
      unlockSignInCancel: "Cancel",
      unlocked: "Sign-in lockout cleared",
      identities: "Sign-in services",
      identitiesHint: "Unlinking one ends every session this account holds.",
      identitiesEmpty: "This account signs in through no external service.",
      identityEmail: "Email at link time",
      identityNoEmail: "none given",
      identityLinked: "Linked",
      identityLastUsed: "Last used",
      unlinkIdentity: "Unlink",
      unlinkIdentityConfirmTitle: "Unlink the {provider} sign-in of {email}?",
      unlinkIdentityConfirmTitleNoEmail: "Unlink this {provider} sign-in?",
      unlinkIdentityConfirmBody:
        "Every session this account holds ends at once, and this {provider} account cannot sign in to or link with this account again until an administrator allows it.",
      unlinkIdentityLastWay:
        "The account has no password and no other sign-in service linked. The person can still get back in through a password reset — their own by email, or “{action}”.",
      unlinkIdentityConfirm: "Unlink",
      unlinkIdentityCancel: "Cancel",
      identitiesReload: "Reload the list",
      identityUnlinked: "Unlinked",
      unlinkedHeading: "Unlinked",
      unlinkedHint: "These cannot sign in to or link with this account until allowed again.",
      allowIdentity: "Allow again",
      allowIdentityConfirmTitle: "Allow the {provider} sign-in of {email} again?",
      allowIdentityConfirmTitleNoEmail: "Allow this {provider} sign-in again?",
      allowIdentityConfirmBody:
        "Its owner's next sign-in through this service can link it with this account again, as at a first sign-in.",
      allowIdentityConfirm: "Allow again",
      allowIdentityCancel: "Cancel",
      created: "Created",
      back: "← All accounts",
      delete: "Delete",
      deleteNote:
        "A deleted account cannot sign in, its open sessions end at once, and its login and email are released for reuse.",
      restore: "Restore",
      restoreNote:
        "Brings the account back to active. It fails if a live account has since taken its login or its email.",
      reasonLabel: "Reason",
      statusTitle: "Status note",
      changedBy: "Changed by {name}, {date}.",
      // A row backfilled without a timestamp: the sentence still names the
      // actor, without the date and the stranded punctuation it would leave
      // behind ("Changed by X, .").
      changedByNoDate: "Changed by {name}.",
      unknownActor: "an administrator no longer listed",
    },
    columns: {
      index: "no.",
      account: "Account",
      state: "State",
      roles: "Roles",
      lastSeen: "Last signed in",
    },
    status: { active: "active", blocked: "blocked", deleted: "deleted" },
    handoverPending: "handover password",
    never: "never",
    noRoles: "none",
    selection: {
      pickAccount: "Select {name}",
      pickPage: "Select the whole page",
      count: "{n} selected",
      // Shown next to the count whenever part of the selection was picked on
      // an earlier search or another page and is not among the rows on
      // screen right now — a selection that can now outlive a search must
      // say so plainly, since a bulk action below acts on all of it either way.
      offPage: "{n} not on this page",
      view: "View selection",
      viewTitle: "Selected accounts",
      unpick: "Remove {name} from the selection",
      clear: "Clear selection",
      /**
       * The actions a selection offers, and the outcome of running one.
       *
       * A skip reason is a closed vocabulary the server publishes
       * (`SKIP_REASONS` in `lib/api/accounts-terms.ts`); a code this build does
       * not name yet is shown as-is rather than dropped, which is why the
       * lookup that reads `reason` below falls back to the raw string.
       */
      bulk: {
        block: "Block",
        unblock: "Unblock",
        delete: "Delete",
        roles: "Roles",
        resetPassword: "Reset passwords",
        tooMany: "That is more than one operation can take (at most {n}). Narrow the selection.",
        cancel: "Cancel",
        // The corner X on a bulk dialog: a plain "close", never "cancel" —
        // once a result is on screen, "cancel" reads as undoing what already
        // happened.
        close: "Close",
        confirm: "Confirm",
        submitting: "Working",
        reasonLabel: "Reason",
        blockDialog: {
          title: "Block {n} accounts",
          description: "A blocked account cannot sign in, and its open sessions end at once.",
        },
        unblockDialog: {
          title: "Unblock {n} accounts",
          description: "Accounts that are not blocked are left untouched.",
        },
        deleteDialog: {
          title: "Delete {n} accounts",
          description:
            "The row stays for the record — results and the audit trail are untouched — and its login is freed at once.",
        },
        rolesDialog: {
          title: "Change roles for {n} accounts",
          description:
            "Replaces the role set on every selected account with exactly what is checked here.",
          submit: "Replace roles",
          // Shown only when the submit button is pressed with nothing
          // ticked — a legitimate way to strip every role, but never as an
          // accident behind a button that looks like it is only asking.
          confirmEmptyTitle: "Remove every role?",
          confirmEmptyBody:
            "No role is checked. Continuing will remove every role from all {n} selected accounts.",
          confirmEmptySubmit: "Remove all roles",
          back: "Go back",
        },
        resetDialog: {
          title: "Reset passwords for {n} accounts",
          description:
            "Issues a fresh one-time password for every selected account and ends its open sessions.",
          submit: "Issue passwords",
          issued: "New passwords",
          handover: "Hand each one over to its owner. Shown once and cannot be retrieved again.",
          copy: "Copy",
          copied: "Copied",
          none: "No password was reset.",
        },
        changed: "{n} changed",
        skipped: "{n} skipped",
        done: "Done",
        reason: {
          not_found: "no longer exists",
          self: "that is your own account",
          last_administrator: "the last administrator",
          already_in_status: "already in that state",
          deleted: "deleted",
          login_taken: "the login is now taken",
          email_taken: "the email is now taken",
        },
      },
    },
    search: "Login, name or email",
    filter: "Show",
    // Not "every account" — the backend reads an empty status as "every
    // account except the deleted ones" (`users.Filter`), so the label says
    // that rather than claiming "all" and quietly leaving a category out.
    anyStatus: "All except deleted",
    searching: "Searching",
    apply: "Search",
    empty: {
      title: "No account matches",
      body: "No account fits the conditions you picked.",
      reset: "Clear filters",
    },
    emptyAll: {
      title: "There are no accounts yet",
      body: "Create the first one, or import a group from a departmental roster.",
    },
    loading: "Loading accounts",
    failed: {
      title: "Could not load the accounts",
      body: "The server did not answer. Check the connection and try again.",
      retry: "Try again",
      reference: "Reference",
    },
    newerPage: "Newer",
    olderPage: "Older",
    /**
     * Adding an account to the installation: one person, or a whole roster.
     *
     * `roster.reason` is the closed vocabulary `POST /users/import` answers
     * with (`IMPORT_SKIP_REASONS` in `lib/api/accounts-terms.ts`) — a
     * smaller one than `selection.bulk.reason` above, because import can
     * only ever collide with an existing login or email, carry a login with
     * a dot, or carry a row that never made a usable account. A reason this
     * list does not name is shown raw rather than dropped, the same rule
     * that list follows.
     */
    create: {
      new: "New account",
      import: "Import a roster",
      cancel: "Cancel",
      close: "Close",
      done: "Done",
      one: {
        title: "New account",
        login: "Login",
        loginHint: "A login cannot contain a dot: use a hyphen or an underscore, as in ion-popescu.",
        fullName: "Full name",
        email: "Email",
        rolesLabel: "Roles",
        submit: "Create",
        creating: "Creating",
        createdTitle: "Account created",
        handover: "Hand this over to its owner. It is shown once and cannot be retrieved again.",
      },
      roster: {
        title: "Import a roster",
        hint: "One line per person: login, full name, and optionally email, separated by commas.",
        rosterLabel: "Roster",
        placeholder: "s-popescu, Sergiu Popescu\ni-ivanov, Ivan Ivanov, i@example.edu",
        rolesLabel: "Roles",
        submit: "Import",
        importing: "Importing",
        createdTitle: "Accounts created",
        handover: "Hand each one over to its owner. Shown once and cannot be retrieved again.",
        created: "{n} created",
        skipped: "{n} skipped",
        notImported: "{n} not imported — import these lines again in a moment",
        none: "Nothing was imported.",
        copy: "Copy",
        copied: "Copied",
        copyAll: "Copy all passwords",
        copiedAll: "Copied all",
        reason: {
          login_taken: "the login is already taken",
          email_taken: "the email is already in use",
          login_has_dot: "the login contains a dot — use a hyphen or an underscore instead",
          invalid_row: "not a usable row — check the login and the full name",
        },
      },
    },
    /**
     * Why an issued password was not also emailed although email was asked
     * for: the `email_skipped_reason` the four password-issuing routes answer
     * with. A reason this list does not name is shown raw.
     */
    emailSkipped: {
      no_address: "the account has no email address",
      not_active: "the account is not active",
    },
    /**
     * The option to email sign-in details, offered beside every action that
     * issues a one-time password while mail is on, and what it did. `queued`
     * and `minutes` take a plural form (`lib/i18n/plural.ts`); `group` heads
     * the accounts one reason left unemailed.
     */
    signInMail: {
      option: "Send sign-in details by email",
      optionHint:
        "Active accounts with an email address get their login and one-time password by email; blocked accounts and accounts without an address are not emailed. Every password is still shown here.",
      unknown: "Could not check whether email is on. Reload the page to try again.",
      queued: {
        one: "{n} sign-in email queued.",
        few: "{n} sign-in emails queued.",
        many: "{n} sign-in emails queued.",
        other: "{n} sign-in emails queued.",
      },
      etaOne: "It should go out within about {minutes}, later if other email is already waiting.",
      etaMany: "Sending them takes about {minutes}, longer if other email is already waiting.",
      minutes: { one: "{n} minute", few: "{n} minutes", many: "{n} minutes", other: "{n} minutes" },
      replaced: "Resetting a password again replaces its email if that has not gone out yet.",
      notEmailed: "Not emailed: {n}",
      group: "{n} — {reason}",
    },
  },
  participant: {
    /** The beta testers' way to the organisers' form; shown only when set. */
    feedback: {
      link: "Send feedback",
      newTab: "(opens in a new tab)",
    },
    console: {
      heading: "SQL console",
      label: "Your query",
      placeholder: "SELECT * FROM suspects",
      run: "Run",
      running: "Running…",
      hint: "One statement at a time.",
      rowCount: "{count} rows",
      meter: {
        ok: "ok",
        rows: "rows",
        time: "time",
        ms: "{n} ms",
      },
      truncated: "Showing the first {count} rows. The answer is longer than that.",
      affected: "{count} rows changed.",
      noRows: "The query ran and matched nothing.",
      reference: "If you report this, quote {id}.",
      null: "null",
    },
    play: {
      /** Read aloud while the workspace is still being built — the skeleton beside it is silent to a screen reader. */
      loading: "Loading the workspace",
      waiting: {
        body: "This screen updates on its own the moment the contest starts. Keep this tab open.",
        startsAt: "Scheduled to start at {time}.",
      },
      unavailable: {
        body: "This contest is not open for play right now.",
        retry: "Try again",
      },
      finishedTag: "finished",
      observed: "The organiser sees your queries, answers, notes and actions on this page.",
      clock: {
        waiting: "Not started yet",
        notStarted: "Your countdown starts as soon as the contest opens for you",
        syncing: "synchronising…",
        timeUp: "Time is up",
        // Announced once, to a screen reader only, the moment the countdown
        // crosses five minutes remaining — see PlayClock's own doc (finding
        // 7) for why five minutes and not some other threshold.
        fiveMinutesLeft: "Five minutes remaining.",
      },
      schema: {
        heading: "Schema",
        language: "english",
        search: "search the schema",
        searchLabel: "Search the database schema",
        nothingFound: "Nothing matches.",
        unavailable: "This olympiad does not show the schema.",
        empty: "This database has no tables.",
        truncated: "Not the whole schema is shown.",
        nullable: "may be NULL",
        foreignKey: "references {table}",
        foreignKeyCount: "foreign keys: {n}",
        expand: "Expand table {table}",
        collapse: "Collapse table {table}",
        /** A click on a table's name writes `SELECT * FROM <table> LIMIT 5;` into the open SQL tab, without running it. */
        query: "Insert a query on {table} into the editor",
        diagram: {
          /** The schema panel's button that opens the diagram. */
          open: "Diagram",
          openLabel: "Open the schema as a diagram",
          title: "Schema diagram",
          description: "Tables with their columns: PK marks a primary-key column, FK a foreign-key column. An arrow runs from a foreign key to the columns it references.",
          close: "Close the diagram",
          loading: "Drawing the diagram…",
          empty: "This database has no tables to draw.",
          /** Names the drawing for assistive technology; the keys are in `keys`. */
          canvas: "Schema diagram",
          keys: "Drag the background or use the arrow keys to move the diagram, the wheel or + and − to zoom, 0 to fit it to the window. Drag a table to move it, or reach it with Tab and move it with the arrow keys, further with Shift.",
          /** Says what a focused box in the drawing is, after its name: `rooms, table`. */
          table: "table",
          /** The button that undoes every table moved by hand. */
          arrange: "Arrange",
          arrangeHint: "Put every table back where the automatic layout places it",
          zoomIn: "Zoom in",
          zoomOut: "Zoom out",
          fit: "Fit to the window",
          relations: "Relations",
          /** One foreign key, e.g. `rooms (floor_id) references floors (id)`. */
          relation: "{table} ({columns}) references {target} ({targetColumns})",
          noRelations: "No table references another.",
          primaryKeys: "Primary keys",
          primaryKey: "{table}: {columns}",
        },
      },
      story: {
        heading: "The story",
      },
      questions: {
        heading: "Questions",
        empty: "There are no questions to answer yet.",
        points: "{n} pts",
        status: {
          accepted: "accepted",
          spent: "attempts spent",
          current: "current",
          open: "unanswered",
        },
        attemptsLeft: "{n} attempts left",
        noAttempts: "No attempts left",
        closed: "Closed.",
        locked: "Answer the earlier question first.",
        answerLabel: "Your answer",
        placeholder: "Type your answer",
        submit: "Submit",
        submitting: "Submitting…",
        correct: "Correct! +{n} points.",
        // ICPC scoring awards no points at all (submissions.points_awarded
        // is always 0 in this mode), so the verdict says nothing about them
        // rather than announcing "+0 points" as though that were a fact
        // worth stating.
        correctIcpc: "Correct!",
        bonus: "bonus",
        bonusPoints: "up to {n} pts back",
        bonusHint: "Answer it correctly to win back up to {n} of the points your wrong attempts have cost you. A wrong answer here costs nothing.",
        correctBonus: "Correct! Up to {n} lost points are given back.",
        incorrect: "Not correct.",
        // Shown once, under the whole list, rather than repeated on every
        // question — the penalty is a property of the contest, not of any
        // one question. `{n}` is the contest's own `icpc_penalty_min`.
        icpcPenalty: "+{n} min for a wrong attempt on a question you go on to solve.",
        reference: "If you report this, quote {id}.",
        // Read only by assistive technology, beside the visible "1." marker
        // (finding 6) — a sighted participant already reads the number, so
        // this exists solely for the reader that cannot see it.
        numberLabel: "Question {n}",
        // A titled question folds its wording under the title.
        details: "Details",
        openLarger: "Open larger",
        closeLarger: "Close",
        // Finding 6: a sequential contest's next question depends on this
        // re-read to unlock; a refusal here previously vanished silently,
        // leaving that question locked with no way to tell why.
        refreshFailed: "Could not check whether a new question opened. Reload the page to see the latest state.",
        // A sequential contest's questions not reached yet: the server sends
        // their numbers alone, so their numbers are all the screen can show.
        lockedList: "Questions not open yet",
        lockedItem: "Question {n} — opens after question {m}",
        lockedNotYet: "Question {n} — not open yet",
      },
      // The side panel's tab for questions to the organisers (ARCHITECTURE
      // §6.5). A participant's own text is shown as typed; the organisers'
      // answers and announcements as Markdown.
      clarifications: {
        tab: "Organisers",
        /** Read beside the tab's dot by assistive technology. */
        unread: "new",
        intro: "Ask the organisers about the contest. They answer you alone, or everyone when the answer matters to all.",
        privacy: "The organisers see who asked. If they publish an answer, everyone sees your question, never your name.",
        about: "About",
        general: "The contest in general",
        questionOption: "Question {n}",
        questionOptionTitled: "Question {n}: {title}",
        label: "Your question",
        counter: "{n} / {max}",
        open: "{n} of {max} waiting for an answer",
        atCap: "You have {openQuestionsMax} questions waiting for an answer. You can ask another once one is answered.",
        send: "Send question",
        sending: "Sending…",
        sent: "Your question was sent.",
        shortcut: "Ctrl/⌘+Enter sends it.",
        closed: "The contest is over for you, so no more questions can be asked. The answers stay here until you leave this page.",
        announcements: "Announcements",
        thread: "Questions and answers",
        empty: "No questions yet. Answers the organisers publish for everyone appear here too.",
        mine: "Your question",
        public: "Answer for everyone",
        published: "Published for everyone",
        aboutQuestion: "About question {n}",
        aboutQuestionTitled: "About question {n}: {title}",
        waiting: "Waiting for an answer",
        declined: "The organisers declined to answer.",
        edited: "edited",
        askedAt: "Asked at {time}",
        answeredAt: "Answered at {time}",
        postedAt: "Posted at {time}",
        loading: "Loading the questions to the organisers…",
        failed: "Could not load the questions to the organisers.",
        refreshFailed: "Could not check for new answers.",
        retry: "Try again",
        older: "Show older",
        loadingOlder: "Loading…",
      },
      // The full-screen workspace's own vocabulary (Task 3): the two tab
      // groups beside the console, the download, and the query log's own
      // table. Kept apart from `console` and the two panels above so a
      // translator can find "what does the workspace itself say" in one
      // place rather than scattered across the older story/questions keys.
      workspace: {
        tabs: {
          result: "Result",
          log: "Query log",
          story: "Story",
          questions: "Questions",
          notes: "Notes",
          tables: "Tables",
        },
        download: "Download CSV",
        // The first rows as tab-separated text with their header, so a paste
        // lands in a spreadsheet's columns. `all` replaces `first` when the
        // result is no longer than that.
        copyRows: {
          first: "Copy first 5 rows",
          all: "Copy all rows",
          copied: "Copied to the clipboard",
          failed: "Could not copy. Select the rows and copy them yourself.",
        },
        // The story tab's own two ways to take it away — the last export the
        // plan asks for. `export` names the Markdown file the same way
        // `log.export` names the query log's own; `print` is a button that
        // opens the browser's own print dialog on this same screen, not a
        // member of `ExportMenu`'s list — see side-panel.tsx's own doc —
        // which is why it reads as an instruction rather than a file format.
        story: {
          export: {
            heading: "Export",
            label: "Download the story as Markdown",
          },
          print: "Print or save as PDF",
          // The picture above the story, named for a reader using their ears
          // — and only when it is a photograph somebody chose. The drawn
          // cover a contest wears instead is scenery, and the title is
          // printed over it either way (design spec §10.3).
          coverOf: "Cover of {title}",
        },
        panes: {
          schema: "Width of the schema panel",
          side: "Width of the questions panel",
          /** The two horizontal edges (§7): a share of a column's height rather than a width. */
          editor: "Height of the editor",
          detail: "Height of the result table",
        },
        // The three panels a participant can collapse the way VS Code does
        // (§8): the schema on the left, the questions on the right, the
        // result below. The name is what a screen reader says and stays put
        // while `aria-pressed` carries the state; the shortcut rides in the
        // tooltip instead, so the keys are not read out after every panel.
        panels: {
          schema: "Schema panel",
          side: "Questions panel",
          sideMarked: "Something new from the organisers",
          bottom: "Result panel",
          shortcut: "{name} ({keys})",
          keys: {
            schema: "Ctrl/⌘+B",
            side: "Ctrl/⌘+Alt+B",
            bottom: "Ctrl/⌘+J",
          },
        },
        // The switch a phone gets instead of the three toggles: one pane on
        // screen at a time. `side` names the pane the questions open in.
        phone: {
          label: "Shown pane",
          editor: "Editor",
          result: "Result",
          schema: "Schema",
          side: "Questions",
          resultMarked: "A new result is ready",
        },
        // One row of the result, open in full under the table (§7). The
        // table clips a cell at its column's width, and a witness statement
        // is not something a `title` attribute is a way to read.
        row: {
          heading: "Row {n}",
          region: "Row {n} of the result",
          copyValue: "Copy value",
          /** What a screen reader hears, so fifteen buttons do not all read the same. */
          copyValueNamed: "Copy value: {column}",
          copyRow: "Copy row",
          close: "Close",
          copied: "Copied to the clipboard",
          copyFailed: "Could not copy. Select the text and copy it yourself.",
        },
        // The database reset a writing contest offers (docs/ARCHITECTURE.md
        // §4.1). The confirmation says plainly what is lost and what stays.
        reset: {
          open: "Reset database",
          title: "Reset your database?",
          body: "Every table goes back to how it was when the contest started. Everything you changed in the database is lost: rows you added, changed or deleted, and any tables or views you created.",
          kept: "Your answers, score, notes, SQL tabs and query log stay as they are.",
          cancel: "Cancel",
          confirm: "Reset",
          resetting: "Resetting…",
          done: "Your database is back to how the contest started it.",
          close: "Close",
        },
        resultEmpty: "Run a query to see its result here.",
        /** Which tab the result on screen came from — it stays while another tab is being typed in. */
        resultFrom: "From {tab}",
        // The SQL editor's own tabs (§5 of the workspace design): a strip
        // above the editor, each tab a document of its own that saves
        // itself. `local` names the single tab the editor falls back to
        // when the workspace could not be read, and `unsaved` says what
        // that costs.
        editor: {
          tablist: "SQL tabs",
          newTab: "New tab",
          close: "Close {tab}",
          closeConfirm: "Close “{tab}”? What you typed in it is lost.",
          keep: "Keep it",
          rename: "Rename {tab}",
          local: "Query",
          unsaved: "Your tabs could not be loaded, so nothing typed here is saved. Reload the page to try again.",
          status: {
            saved: "Saved",
            saving: "Saving…",
            retrying: "Not saved yet. Trying again shortly.",
            closed: "The contest is over, so this tab is no longer saved. What you typed last is kept in this browser.",
          },
        },
        // The notes tab (§6 of the workspace design): a plain field that
        // saves itself. `status` is the line under the field; `closed` is
        // shown once the contest has ended and nothing more is saved.
        notes: {
          label: "Your notes",
          placeholder: "Suspects, table names, half-finished ideas. Saved as you type.",
          failed: "Could not load your notes. Reload the page to try again.",
          counter: "{n} of {max} characters",
          status: {
            saved: "Saved",
            saving: "Saving…",
            retrying: "Not saved yet. Trying again shortly.",
            closed: "The contest is over, so your notes are no longer saved. What you typed last is kept in this browser.",
          },
          limitReached: "Your notes have reached the {notesMaxChars}-character limit.",
          observed: "The organiser can see your notes.",
        },
        log: {
          empty: "You have not run a query yet.",
          loadMore: "Load older",
          loadingMore: "Loading…",
          failed: "Could not load the query log.",
          retry: "Try again",
          durationMs: "{n} ms",
          // A row opens to its whole statement; a page carries only the start
          // of a long one, so that is read from the server on opening.
          show: "Show",
          hide: "Hide",
          statement: "The whole query",
          loadingStatement: "Loading the whole query…",
          copy: "Copy",
          copied: "Copied",
          copyFailed: "Could not copy",
          shortened: "Only the beginning of this query was kept.",
          /** The whole session as a file, beside the page of it on screen. */
          export: {
            heading: "Export",
            label: "Download your whole query log as CSV",
          },
          columns: {
            sql: "Query",
            status: "Status",
            duration: "Time",
            rows: "Rows",
            when: "When",
          },
          status: {
            running: "Running",
            ok: "OK",
            rejected: "Rejected",
            error: "Error",
            timeout: "Timed out",
          },
        },
      },
      // The print-only copy of the story (see print-view.tsx's own doc): the
      // contest, the story, and who printed it and when. Two sentences for
      // the byline rather than one with an empty `{name}`, because the
      // fallback is a rare edge (an identity this server could not read) and
      // a sentence built to hide that gap is a worse one than a sentence
      // that simply does not mention a name.
      print: {
        by: "Printed by {name} on {date}",
        byUnknown: "Printed on {date}",
      },
    },
    mine: {
      heading: "My contests",
      countLabel: "you are in",
      empty: {
        title: "You are not taking part in anything yet",
        body: "Contests you are enrolled in appear here. Some can be joined from the open list; the rest arrive by invitation from the organizers.",
        action: "See what is open",
      },
    },
    open: {
      heading: "Open contests",
      countLabel: "available to you",
      empty: {
        title: "Nothing is open for signup",
        body: "Contests open for self-signup appear here while they accept participants. An invitation-only contest arrives from its organizers instead.",
      },
      loading: "Loading open contests",
      failed: {
        title: "Could not load the open contests",
        body: "The server did not answer. Check the connection and try again.",
      },
    },
    columns: {
      action: "Taking part",
    },
    join: "Join",
    joining: "Joining",
    joined: "You are enrolled.",
    trustedDomain: "The accepted domain is {domain}.",
    trustedDomainReset: "If your account already has such an address, confirm it with a password reset link.",
    openConsole: "Open",
    waitingRoom: "Wait for the start",
    enrolled: "You are in",
    byInvitation: "By invitation",
    noAction: "Nothing to do yet",
    loading: "Loading your contests",
    failed: {
      title: "Could not load your contests",
      body: "The server did not answer. Check the connection and try again.",
      retry: "Try again",
      reference: "Reference",
    },
  },
  /** The contest archive: its menu label, list and contest screens. */
  archive: {
    heading: "Archive",
    lede: "Contests already held. Open one to see its results.",
    loading: "Loading the archive",
    failed: {
      title: "Could not load the archive",
      body: "The server did not answer. Check the connection and try again.",
      retry: "Try again",
      reference: "Reference",
    },
    search: { label: "Search by title", submit: "Search", reset: "Show all" },
    columns: { title: "Contest", window: "Dates", status: "Status", participants: "Participants", results: "Results" },
    resultsOf: "Results of {title}",
    empty: {
      title: "Nothing here yet",
      body: "Contests appear here once they end, when their organisers leave them open.",
    },
    noMatch: { title: "Nothing matches", body: "No contest in the archive has that in its title." },
    pastEnd: { title: "No such page", body: "The archive has fewer pages than that.", first: "Go to the first page" },
    pagination: { previous: "Previous", next: "Next", range: "{from}–{to} of {total}" },
    participants: { one: "{n} participant", few: "{n} participants", many: "{n} participants", other: "{n} participants" },
    provisional: "Results can still change until the contest is archived",
    results: "Results",
    tasks: {
      heading: "Tasks",
      story: "Story",
      notes: "The tables",
      questions: "Questions",
      points: { one: "{n} point", few: "{n} points", many: "{n} points", other: "{n} points" },
      bonus: "Bonus",
    },
    back: "The whole archive",
  },
  /** The two screens any route can end on, so they live outside every section. */
  audit: {
    heading: "Audit trail",
    loading: "Loading the audit trail",
    failed: {
      title: "Could not load the audit trail",
      body: "The server did not answer. Check the connection and try again.",
      retry: "Try again",
      reference: "Reference",
    },
    lede: "Who did what, from where and when. Written with the action itself and kept for a year.",
    empty: "No action matches these filters.",
    emptyAll: "Nothing has been recorded yet.",
    reset: "Clear the filters",
    olderPage: "Older",
    newerPage: "Newer",
    counted: "{n} recorded",
    system: "system",
    unchanged: "Saved without changes",
    unknownAction: "The action is recorded under a code this interface has no wording for yet.",
    filters: {
      action: "Action",
      anyAction: "Any action",
      entity: "About",
      anyEntity: "Anything",
      from: "From",
      to: "To",
      apply: "Filter",
    },
    columns: {
      when: "When",
      who: "Who",
      what: "What",
      about: "About",
      where: "From",
    },
    entities: {
      user: "Account",
      contest: "Contest",
    },
    actions: {
      "auth.login": "Signed in",
      "auth.login_failed": "Failed to sign in",
      "auth.logout": "Signed out",
      "user.create": "Created an account",
      "user.update": "Changed an account",
      "user.block": "Blocked an account",
      "user.unblock": "Unblocked an account",
      "user.delete": "Deleted an account",
      "user.restore": "Restored an account",
      "user.roles_change": "Changed an account's roles",
      "user.password_reset": "Reset a password",
      "user.password_change": "Changed their own password",
      "user.password_reset_by_link": "Set a new password through an emailed link",
      "user.sign_in_unlock": "Cleared a sign-in lockout",
      "user.sign_in_details_emailed": "Queued sign-in details by email",
      "user.external_sign_up": "Created an account at a first sign-in through an external service",
      "user.external_identity_link": "Linked their account to a sign-in through an external service",
      "user.external_identity_unlink": "Unlinked a sign-in through an external service from an account",
      "user.external_identity_allow": "Allowed an unlinked sign-in through an external service to link to an account again",
      "user.one_time_password_retire": "Signed in through an external service, which dropped an unused one-time password",
      "contest.create": "Created a contest",
      "contest.update": "Changed a contest",
      "contest.delete": "Deleted a contest",
      "contest.status_change": "Moved a contest to another state",
      "contest.start_blocked": "A contest did not start: it no longer passes the publication check",
      "contest.languages_change": "Changed a contest's languages",
      "contest.translations_change": "Changed a contest's titles",
      "contest.policy_change": "Changed the SQL policy",
      "contest.game_script_set": "Wrote the game database's SQL",
      "contest.game_built": "The game database was built",
      "contest.game_build_requested": "Asked for the game to be built again",
      "contest.upload_complete": "Uploaded a game database dump",
      "contest.upload_abort": "Cancelled a game database upload",
      "contest.game_definition_set": "Described the game database as tables",
      "contest.table_data_upload": "Uploaded rows for a game table",
      "contest.table_data_upload_abort": "Cancelled a game table upload",
      "contest.table_data_row_add": "Added a row to a game table",
      "contest.table_data_row_delete": "Removed a row from a game table",
      "contest.story_change": "Changed the story",
      "contest.schema_notes_change": "Changed the table descriptions",
      "contest.question_create": "Added a question",
      "contest.question_update": "Changed a question",
      "contest.question_delete": "Deleted a question",
      "contest.question_reorder": "Reordered the questions",
      "contest.answers_change": "Changed the reference answers",
      "contest.rejudge": "Rejudged the stored answers",
      "contest.package_export": "Exported the contest package",
      "contest.leaderboard_reveal": "Revealed the final standings",
      "contest.monitor_view": "Viewed participants' activity",
      "contest.monitor_export": "Exported participants' activity",
      "contest.results_export": "Exported the results",
      "contest.clarification_answer": "Answered a participant's question privately",
      "contest.clarification_publish": "Published an answer to every participant",
      "contest.clarification_edit": "Edited an answer to a participant's question",
      "contest.announcement_create": "Posted an announcement",
      "contest.manager_grant": "Appointed a manager",
      "contest.manager_revoke": "Removed a manager",
      "participant.add": "Added a participant",
      "participant.remove": "Removed a participant",
      "participant.disqualify": "Disqualified a participant",
      "participant.enroll": "Signed up for a contest",
      "participant.start": "Started work on a contest",
      "participant.finish": "A participation ended with its contest",
      "contest.access_denied": "Was refused by the network restriction",
      "contest.instance_reclaimed": "Removed a participant's database once the contest's grace period passed",
      "contest.template_reclaimed": "Removed a contest's template database once every participant's copy was already gone",
      "contest.instance_dropped": "Removed a participant's database at an organiser's request",
      "contest.instance_reset": "Reset their own database to the contest's starting state",
      "contest.instance_reset_failed": "Asked to reset their own database, but the copy failed; their next action makes a fresh one",
      "contest.instance_over_quota": "A participant's database reached its disk quota; writes that grow it are refused until space is freed",
      "contest.instance_within_quota": "A participant's database is back within its disk quota",
      "event_registration.check_in": "Marked or cleared a registered guest's arrival",
      "settings.change": "Changed the installation's settings",
      "settings.mail_test": "Sent themselves a test email",
      "settings.sign_in_provider": "Switched sign-in through an external service on or off",
      "settings.archive": "Switched the contest archive on or off",
    },
    // Why an auth.login_failed entry happened — the closed vocabulary
    // backend/internal/auth's Reason* constants declare. Never say more than
    // the endpoint itself discloses: which half of a wrong guess was wrong is
    // exactly what the endpoint never says, so neither does this.
    failureReasons: {
      invalid_credentials: "Wrong login or password",
      account_blocked: "The account is blocked",
      too_many_attempts: "Too many attempts",
    },
  },
  leaderboard: {
    heading: "Standings",
    tab: "Table",
    live: "Live",
    frozen: "Frozen at {time}",
    frozenBody: "Answers still count as usual. The table just stops showing them until the organiser reveals the results.",
    frozenOver: "The contest is over. The organiser will reveal the final standings.",
    final: "Final standings",
    notStarted: "The table appears once the contest starts.",
    empty: "Nobody is on the table yet.",
    columns: {
      place: "Place",
      prize: "Prize",
      participant: "Participant",
      points: "Points",
      solved: "Solved",
      last: "Last point",
      penalty: "Penalty",
    },
    cells: {
      solved: "{letter}: solved at minute {minute} on attempt {attempt}",
      solvedFirst: "{letter}: solved at minute {minute} on attempt {attempt}, first to solve",
      failed: "{letter}: failed, {n} wrong attempts",
      pending: "{letter}: {n} attempts after the freeze",
      pendingWrong: "{letter}: {n} attempts after the freeze, {w} wrong before it",
      untried: "{letter}: untried",
    },
    you: "You",
    winner: "Winner",
    deleted: "Deleted account",
    unplaced: "No place",
    prizes: {
      first: "First prize",
      second: "Second prize",
      third: "Third prize",
      none: "No prize",
    },
    podiumMore: "and {count} more",
    truncated: "Showing the first {count} rows.",
    updated: "Updated {time}",
    failed: "The table could not be refreshed. Showing the last copy.",
    open: "Table",
    openLabel: "Open the standings of {title}",
    publicTitle: "Standings",
    staff: {
      lede: "The live table, whatever everybody else is shown, with the disqualified on it.",
      shownLive: "Everybody sees the live table.",
      shownFrozen: "Everybody else sees the table as it stood at {time}.",
      shownFinal: "Everybody sees the final standings.",
      shownNotStarted: "Nobody else sees a table until the contest starts.",
      login: "Login",
      fullName: "Name",
      disqualified: "Disqualified",
      publicPage: "Public page",
      copy: "Copy link",
      copied: "Link copied",
      reveal: "Reveal the results",
      revealTitle: "Reveal the final standings?",
      revealBody: "Everybody will see the final table, including every answer given during the freeze. This cannot be undone.",
      revealConfirm: "Reveal",
      revealing: "Revealing",
      cancel: "Cancel",
      revealedAt: "Revealed at {time}",
      export: "Export",
    },
    export: {
      heading: "Export the results",
      lede: "Choose whom the file lists and what each row carries. The list is read once, when the page opens; refresh it to read it again.",
      back: "Back to the standings",
      asOf: "Data as of {time}",
      refresh: "Refresh",
      refreshing: "Refreshing",
      preliminary: "The contest has not ended: files are marked preliminary; the protocol is available after the end",
      notArchived: "Results can still change until the contest is archived",
      hiddenByFreeze: "The files contain results not yet shown to participants. Do not share them before the reveal.",
      whom: "Whom",
      from: "Places from",
      to: "to",
      tick: "Tick",
      prizeWinners: "Prize winners",
      all: "All",
      none: "None",
      search: "Search by name or login",
      ticked: "{selected} of {total} ticked",
      empty: "Nobody is registered for this contest.",
      noMatch: "Nobody matches the search.",
      format: "Format",
      formats: {
        csv: "CSV",
        table: "PDF table",
        protocol: "Protocol",
      },
      formatHints: {
        csv: "UTF-8, comma-separated, a header line first. The columns are described in the documentation.",
        table: "The standings with the chosen columns, ready to print.",
        protocol: "The official record: the rules, the places and prizes, the prize winners and the jury's signatures.",
      },
      protocolUnavailable: "Available once the contest has ended",
      detail: "Row content",
      details: {
        summary: "Summary",
        detailed: "Detailed",
      },
      detailHints: {
        summary: "Place, prize, solved, and penalty or points.",
        detailed: "The summary plus every question: solved or not, the minute or the points, and the attempts.",
      },
      identity: "Participant in the file",
      fields: {
        full_name: "Full name",
        login: "Login",
        email: "Email",
      },
      excel: "For Excel",
      excelHint: "A semicolon and a byte-order mark, for opening by hand in Excel. Leave it off for another system.",
      language: "PDF language",
      jury: "Jury",
      chair: "Chair of the jury",
      members: "Members of the jury",
      membersHint: "One name per line",
      download: {
        csv: "Download CSV · {n}",
        table: "Download PDF · {n}",
        protocol: "Download protocol · {n}",
      },
      preparing: "Preparing the file",
      tickOne: "Tick at least one participant",
      failed: "The file could not be made. Try again.",
      // The results PDFs, printed in the language chosen for them rather than the interface's.
      pdf: {
        table: "Results",
        protocol: "Results protocol",
        dates: "{start} – {end}",
        startsOnly: "From {start}",
        endsOnly: "Until {end}",
        preliminary: "Preliminary results, generated at {time} — may change",
        notArchived: "Results as of {time}. They may change until the contest is archived.",
        hiddenByFreeze: "Contains results not yet shown to participants",
        participants: "Participants: {selected} of {registered}",
        columns: {
          place: "Place",
          prize: "Prize",
          fullName: "Name",
          login: "Login",
          email: "Email",
          solved: "Solved",
          penalty: "Penalty",
          points: "Points",
          lastSolved: "Last point",
          bonusCredit: "Bonus",
        },
        disqualified: "Disqualified",
        deleted: "Deleted account",
        legendIcpc: "Under a question: “+” is a solve, “+N” a solve after N wrong attempts, with the minute of the solve below; “−N” is N wrong attempts without a solve. Penalty is in minutes.",
        legendPoints: "Under a question: the points it earned, and below them the attempts made.",
        legendBonus: "A bonus question earns nothing by itself: what it gives back is in the Bonus column.",
        rules: "Rules",
        scoring: {
          points: "Scoring by points: a participant's score is the sum of the points of their questions, penalties included.",
          winner: "Scoring by first to solve: the winner is whoever is first to answer the final question correctly.",
          icpc: "ICPC scoring: participants are ranked by the number of questions solved and, at a tie, by penalty time.",
        },
        icpcPenalty: {
          one: "Each wrong attempt on a question later solved adds {n} minute of penalty time.",
          few: "Each wrong attempt on a question later solved adds {n} minutes of penalty time.",
          many: "Each wrong attempt on a question later solved adds {n} minutes of penalty time.",
          other: "Each wrong attempt on a question later solved adds {n} minutes of penalty time.",
        },
        prizePlaces: "Places awarded each prize: first {first}, second {second}, third {third}.",
        prizePlacesWinner: "The winner holds the first prize; no other prize is awarded.",
        noPrizePlaces: "No prizes are awarded.",
        winners: "Prize winners",
        prizes: {
          first: "First prize",
          second: "Second prize",
          third: "Third prize",
        },
        noWinners: "Nobody listed here holds a prize.",
        chair: "Chair of the jury",
        members: "Members of the jury",
        signature: "signature",
        date: "Date",
        generatedAt: "Generated at {time}",
        fingerprint: "Fingerprint {fingerprint}",
      },
    },
  },
  registration: {
    title: "Event registration",
    lede: "Register to get the code you show at the entrance.",
    firstName: "First name",
    lastName: "Last name",
    email: "Email",
    emailHint: "Your code is sent to this address.",
    submit: "Register",
    submitting: "Registering…",
    copy: "Copy",
    copied: "Copied",
    signIn: "Sign in",
    created: {
      title: "You are registered",
      codeLabel: "Your code",
      codeHint: "Show it to the organisers at the entrance.",
      copyCode: "Copy the code",
      emailNotSent: "The email could not be sent. Keep this code: write it down or take a photo.",
      accountTitle: "Your account",
      login: "Login",
      password: "One-time password",
      copyLogin: "Copy the login",
      copyPassword: "Copy the password",
      passwordNote: "You will set your own password the first time you sign in.",
      accountExisting: "You already have an account here. Sign in with it.",
    },
    accepted: {
      title: "Check your email",
      body:
        "Your code is on its way to {email}. If this is a new account, its sign-in details come with it. If nothing arrives within a few minutes, check the spam folder. The organisers can also find you by name at the entrance.",
    },
    repeat: {
      title: "You are already registered",
      emailNotSent:
        "You registered with {email}. If you cannot find our email, the organisers will find you by name at the entrance.",
    },
    desk: {
      heading: "Registrations",
      loading: "Loading registrations",
      total: "Registered",
      arrived: "Arrived",
      search: "Search",
      searchHint: "Code, name or email",
      name: "Name",
      email: "Email",
      code: "Code",
      registered: "Registered",
      here: "Arrived",
      hereFor: "Arrived: {name}",
      empty: "Nobody has registered yet.",
      noMatch: "Nobody matches this search.",
      clear: "Clear the search",
      shown: "{shown} of {count} shown. Narrow the search to see the rest.",
    },
  },
  screens: {
    notFound: {
      title: "There is nothing at this address",
      body: "The page may have been moved, or the link may be wrong.",
      home: "Go to contests",
    },
    failure: {
      title: "Something went wrong",
      body: "The page could not be shown. Trying again often settles it.",
      retry: "Try again",
      reference: "Reference",
    },
  },
  errors: {
    fallback: "Something went wrong. Try again.",
    invalid_credentials: "Wrong login or password.",
    unauthenticated: "Your session expired. Sign in again.",
    account_blocked: "This account is blocked. Contact an administrator.",
    password_change_required: "Change the temporary password to continue.",
    too_many_attempts: "Too many attempts. Wait and try again.",
    sign_in_busy: "The system is busy checking passwords. Try again in a moment.",
    wrong_password: "The current password is wrong.",
    weak_password: "That password is too simple. Make it longer and more varied.",
    password_mismatch: "The two new passwords do not match.",
    same_password: "The new password matches the old one.",
    login_taken: "That login is already taken.",
    login_has_dot: "A login cannot contain a dot. Use a hyphen or an underscore instead, for example ion-popescu.",
    email_taken: "That email is already in use.",
    forbidden: "You do not have the rights for this action.",
    last_administrator: "This would leave the installation with nobody able to manage accounts. Give another account the administrator role first.",
    cannot_act_on_self: "This action cannot be applied to yourself.",
    account_deleted: "This account is deleted.",
    identity_not_found: "This sign-in service is no longer linked to the account.",
    unlinked_identity_not_found: "This sign-in service is already allowed again.",
    reason_required: "Enter a reason.",
    too_many_accounts: "That is more accounts than one operation can take. Narrow the selection.",
    unknown_role: "One of the roles does not exist. Reload the page and choose again.",
    owner_immutable: "A contest owner cannot be removed.",
    address_not_allowed: "Access is allowed only from the university network.",
    contest_trusted_email_required: "This contest is open only to people with a verified address in this site's own email domain. Sign up or sign in with such an address.",
    contest_trusted_domain_unset: "This site has no email domain of its own set, so a contest cannot be limited to it.",
    staff_cannot_participate: "This account is staff or former staff of this contest, so it cannot also register as a participant.",
    participant_cannot_be_staff: "This account already takes part in the contest, so it cannot also be appointed to its staff.",
    invalid_transition: "That transition is not possible from the current state.",
    status_changed: "Somebody else moved this contest while you were deciding. Reload to see where it is now — nothing you did was saved.",
    contest_changed: "This contest changed while you were deciding: somebody saved it, or it started or ended. Reload to see it as it is now — nothing you did was saved.",
    not_editable: "A contest in this state cannot be changed.",
    freeze_already_reached: "The leaderboard has already frozen, so the end date can only move later. Every other setting can still be saved.",
    icpc_start_locked: "The start date cannot change while ICPC scoring is running, since penalties are counted from it. Every other setting can still be saved.",
    bonus_needs_points: "A bonus question only works with Points scoring. Untick the bonus questions before switching the contest to First to solve or ICPC.",
    visibility_needs_invite_only: "A contest with self-registration is always open. Switch it to invite-only first.",
    not_publishable: "The contest is not ready to publish yet.",
    package_too_large: "The contest has more questions than one exported package holds.",
    no_reference_answer:
      "Once a contest has started, every question keeps at least one accepted answer. Add one before saving.",
    answers_saved_too_often: "You are saving reference answers too often. Wait a minute and save again.",
    answer_pattern_too_complex:
      "This pattern is too complex to check answers against quickly. Simplify it (shorten its repetitions, or narrow a case-insensitive character range), or split it into several answers: each one is checked on its own.",
    enrollment_closed: "Enrollment for this contest is closed.",
    already_enrolled: "You are already enrolled in this contest.",
    participant_started: "This participant has a record in this contest and can only be disqualified.",
    not_found: "Not found.",
    user_not_found: "User not found.",
    manager_not_found: "Manager not found.",
    participant_not_found: "Participant not found.",
    question_not_found: "Question not found.",
    story_not_found: "The story has not been written yet.",
    image_too_large:
      "That picture is too heavy or too large. Up to {imageMaxKb} KB, and no more than {imageMaxEdge} pixels on a side.",
    image_not_accepted:
      "That file is not a picture this installation stores. PNG, JPEG, GIF or WebP — the format is read from the file itself, not from its name. An .ico is not needed: every current browser takes a PNG as a tab icon.",
    cover_too_often:
      "Covers have been uploaded from this account too often. Wait a minute and try again.",
    cover_busy:
      "Several covers are being processed right now. Nothing was saved — try again in a few seconds.",
    cover_too_large:
      "That file is too heavy for a cover. Up to {coverMaxMb} MB.",
    cover_kind:
      "That file is not a picture this service accepts as a cover. JPEG, PNG or WebP — the format is read from the file itself, not from its name. An SVG is not accepted whatever is inside it: it is a document that can carry scripts, and the cover is shown to every visitor.",
    cover_dimensions:
      "That picture has too many pixels on a side for a cover. Up to {coverMaxPixels} by {coverMaxPixels}.",
    cover_attribution_required:
      "An uploaded cover needs a line saying whose picture it is. A contest without an uploaded cover gets a drawn one and needs none.",
    cover_attribution_too_long:
      "That credit line is too long. Up to {coverAttributionMax} characters.",
    not_a_participant:
      "You are not taking part in this contest.",
    contest_not_running:
      "The contest is not open right now. It may open later.",
    contest_ended:
      "The contest has ended, so it takes nothing more.",
    no_game_yet:
      "This contest's database has not been prepared yet. Nothing you did — try again shortly.",
    game_template_too_large:
      "The game database grew past the size one game may take on this installation, so the build was stopped and nothing of it was kept. Make the data smaller, or ask an administrator to raise the limit.",
    no_game_to_build:
      "This contest has no game stored, so there is nothing to build. Write its SQL, upload a ready-made dump, or describe its tables and save that — a build reads what is stored.",
    schema_hidden:
      "This olympiad does not show the database's structure. Finding it is part of the puzzle.",
    reset_read_only:
      "This contest is read-only: nothing you run can change your database, so there is nothing to reset.",
    reset_too_often:
      "You have reset your database several times in the last few minutes. Wait a little before resetting it again.",
    nothing_left_to_answer:
      "Every question here is either answered or out of attempts, so there is nothing left to work towards and the console has closed. The story, your answers and the results stay where they are.",
    game_script_empty:
      "The game's SQL is empty. An empty template builds an empty database, and every question would answer with a missing table.",
    game_script_too_long:
      "The game's SQL is longer than allowed. If it needs many rows, generate them with INSERT ... SELECT generate_series — shorter, and easier to review.",
    game_instance_not_found:
      "This contest has no database by that name. Reload the list: it has probably already been removed.",
    game_instance_already_dropped:
      "That database has already been removed — by the sweep after the contest ended, or by somebody else while this page was open. Nothing was changed.",
    game_not_editable:
      "This contest's game can no longer be replaced. Replacing it raises the template's version, which makes every participant's copy stale — they would be dropped and made again.",
    build_in_progress: "The game is already being built.",
    game_in_use:
      "One of this draft's databases is still in use, so the draft was not deleted, though some of its game databases may already be gone. Its open connections close on their own, within a few minutes at most; try again then. If you keep the draft instead, save its game again.",
    grace_not_longer:
      "Choose a longer period than the one in force: the contest's own, or the installation's default when the contest has none.",
    game_cluster_full:
      "There is no room left on the game cluster for another copy of this contest's database, so yours could not be made. This is a limit the installation sets on disk, not a mistake of yours — tell whoever is running the olympiad.",
    game_uploads_disabled:
      "This installation has no upload directory, so a game can only be written in the editor. Configuring one is a job for whoever runs the server.",
    game_definition_empty:
      "The game has no tables yet. An empty definition would build an empty database, and every question would answer with a missing table.",
    game_definition_too_large:
      "The definition has more tables or columns than this installation allows. Split the game into fewer, wider tables, or shorten it.",
    game_definition_invalid_name:
      "A table or column name is not a plain identifier. Use letters, digits and underscores, starting with a letter.",
    game_definition_duplicate_name:
      "The same table, or the same column within one table, is named twice. PostgreSQL folds unquoted names to lower case, so two names differing only in case are one name.",
    game_definition_invalid_type:
      "That column type is not one this platform offers. Pick one from the list.",
    game_definition_table_empty:
      "A table has no columns. Give it at least one, or remove the table.",
    game_definition_table_locked:
      "This table already has rows, so its name, columns and primary key are fixed until the rows are gone. The CSV holding them names those columns in its first line, and changing one here would leave the two describing different things. Clear the table first, or add a new one.",
    game_definition_invalid_primary_key:
      "The primary key names a column the table does not have, or names one twice.",
    game_table_unknown:
      "That is not a table of this game's current definition. Reload the page: it has probably been renamed or removed.",
    game_table_header_mismatch:
      "The file's header does not name, in order, exactly the columns this table declares. Fix the header, or change the table to match it.",
    game_table_row_field_count:
      "A row has a different number of fields than the table has columns. The message says which row.",
    game_table_value_invalid:
      "A value does not fit its column's type, is empty in a column that does not allow it, or the file is not UTF-8 (in Excel, save as “CSV UTF-8”). The message says which row and column.",
    game_table_field_too_long:
      "One field of the file is longer than this installation allows.",
    game_table_line_too_long:
      "One line of the file is longer than this installation allows. A missing line break turns a whole file into one line.",
    game_table_too_many_rows:
      "The file has more rows than this installation allows for one table.",
    game_table_row_not_found:
      "There is no such row. Reload the table: it has probably been deleted already.",
    game_table_row_already_deleted:
      "That row has already been deleted. Nothing was changed.",
    game_table_too_many_deleted_rows:
      "Too many rows have been deleted from this table for another deletion to be cheap. Upload the table again from a clean file.",
    game_table_data_disabled:
      "This installation has no volume configured for table data, so rows can only be written in the SQL editor. Configuring one is a job for whoever runs the server.",
    game_table_data_too_large:
      "That file is larger than this installation accepts for one table's data.",
    game_table_data_store_full:
      "The table-data volume is full. It frees up as other uploads finish or are removed.",
    game_table_data_in_progress:
      "This table already has an upload in progress. Finish or cancel it before starting another, or before adding a row by hand.",
    game_table_data_changed:
      "Somebody added another row to this table while you were typing, so yours was not stored — two forms cannot both write at the end of the same file. Reload the rows and add it again.",
    game_table_data_busy:
      "The server is receiving as much table data at once as it can hold. Nothing of this part was stored; the upload will continue if you try again in a moment.",
    game_table_data_damaged:
      "The server lost part of this table's stored data, so the table cannot be shown, built or added to. Upload the table's data again.",
    game_table_data_already_complete:
      "This upload is already finished or cancelled, so nothing more can be sent to it.",
    game_table_data_not_found:
      "No such upload for this table. Reload the page: it has most likely been completed or cancelled already.",
    game_table_data_chunk_out_of_order:
      "This piece does not continue where the server actually left off. Ask it how much it has received and resume from there.",
    game_table_data_chunk_too_large:
      "One piece of the file is larger than this installation accepts. Send it in smaller pieces.",
    game_table_data_chunk_incomplete:
      "The piece stopped arriving before the server had all of it. Nothing was kept, so send the same piece again.",
    game_table_data_length_mismatch:
      "Fewer or more bytes arrived than the upload declared, so it cannot be completed. Start it again.",
    game_upload_filename_invalid:
      "That filename is empty or longer than allowed. Rename the file and try again.",
    game_upload_too_large:
      "That file is larger than this installation accepts. A game database is copied once per participant, so the ceiling is about disk space rather than about the upload.",
    game_upload_store_full:
      "The upload directory is full. It frees up as other uploads finish or are removed.",
    game_upload_chunk_out_of_order:
      "This piece does not continue where the server actually left off. Ask it how much it has received and resume from there, rather than from where the browser thought it was.",
    game_upload_chunk_too_large:
      "One piece of the file is larger than this installation accepts. Send the file in smaller pieces.",
    game_upload_chunk_incomplete:
      "That piece did not arrive in full — the connection dropped, or the transfer was too slow. Nothing of it was kept, so sending it again is safe.",
    game_upload_busy:
      "The server is receiving as many pieces of files at once as it can hold. Nothing of this piece was stored; the upload will continue if you try again in a moment.",
    game_upload_length_mismatch:
      "Fewer or more bytes arrived than the upload declared, so it cannot be completed. Start the upload again.",
    game_upload_window_unreachable:
      "That line is too far past the file's nearest index mark to reach: the lines between are long enough that walking to it would read more of the file than a preview should. Ask for a line nearer the start of that block.",
    game_upload_not_found:
      "This contest has no upload by that identifier. Reload the page: it has most likely been completed or cancelled already.",
    game_upload_in_progress:
      "This contest already has an upload still receiving. Finish or cancel it before starting another.",
    game_upload_already_complete:
      "This upload is already finished or cancelled, so nothing more can be sent to it.",
    game_upload_incomplete:
      "This upload has not finished yet, so there is nothing to look inside. Wait until it completes.",
    game_upload_index_corrupt:
      "The stored copy of this upload no longer matches its own index, so it cannot be read. Upload the file again.",
    game_upload_too_often:
      "Uploads have been started too often. Wait a moment before starting another.",
    query_parse_error:
      "PostgreSQL could not read that query. Its own words are below.",
    query_not_one_statement:
      "Send one statement at a time.",
    query_statement_not_supported:
      "This contest does not allow that kind of statement.",
    query_construct_not_supported:
      "That construct is not supported here. Anything unrecognised is refused rather than guessed at.",
    query_function_not_supported:
      "That function is not available in this contest.",
    query_argument_not_bounded:
      "That function builds a value from a size, and the size written here is a fixed number far above what is allowed. A size that comes from a column or a subquery is fine — only a constant this large is refused. Lower it and run again.",
    query_catalog_not_readable:
      "That system catalogue describes the installation and other participants, and is never readable.",
    query_catalog_not_allowed:
      "This contest has turned off reading the system catalogues.",
    query_too_deep:
      "That query nests too deeply.",
    query_too_long:
      "That query is too long.",
    query_table_not_writable:
      "This contest did not open that table for writing.",
    query_not_permitted:
      "This contest's rules do not permit that.",
    query_timed_out:
      "The query ran too long and was stopped.",
    query_cancelled:
      "The query was cancelled before it finished.",
    query_busy:
      "The system is busy. Try again in a moment.",
    query_already_running:
      "One of your queries is still running. Wait for it to finish.",
    query_too_often:
      "You are sending queries too quickly. Wait a moment.",
    play_read_too_often:
      "Too many requests from this page. Wait a minute and try again.",
    query_disk_full:
      "Your database is at its size limit. Free some space — TRUNCATE a table you filled, or DROP one of your own — and carry on.",
    query_result_too_large:
      "The answer is too large to return. Narrow it with a WHERE or fewer columns.",
    contest_finished:
      "This contest has ended, and your participation with it. The console is closed for you.",
    answer_too_long:
      "That answer is longer than this installation accepts.",
    answer_too_often:
      "You are answering too quickly. Wait a minute before answering again; no attempt was used.",
    answer_not_a_choice:
      "That answer is not one of this question's options. Pick one of them; no attempt was used.",
    question_closed:
      "This question is already answered correctly, or every attempt is used.",
    deadline_passed:
      "Your own deadline for this contest has passed.",
    registration_busy:
      "Your answer could not be recorded just now. Try again in a moment.",
    rejudge_busy:
      "The rejudge could not be carried out just now, because another rejudge is running or participants are answering. Try it again in a moment.",
    rejudge_scope_too_large:
      "This rejudge covers too much at once. One rejudge can name up to {rejudgeMaxRegistrations} participants and {rejudgeMaxQuestions} questions, read up to {rejudgeMaxSubmissions} answers and change up to {rejudgeMaxChanges} of them. Rejudge fewer questions or participants at a time.",
    rejudge_losses_unconfirmed:
      "This rejudge takes points away from participants. Confirm that you understand this to apply it.",
    rejudge_not_available:
      "A contest can be rejudged only while it is running or after it has finished.",
    rejudge_plan_changed:
      "What this rejudge would change is no longer what the preview showed: an answer arrived, or the contest was saved. Nothing was changed. See what it would change now before you apply again.",
    rejudge_too_often:
      "Rejudges of this contest are being previewed or applied too often. Wait a minute and try again.",
    question_not_open:
      "This contest answers questions in order. Answer the earlier one first.",
    too_many_connections:
      "You already have as many live connections to this contest as this installation allows. Close another tab and try again.",
    too_many_exports:
      "As many downloads are being prepared at once as this installation allows. Nothing was downloaded — try again in a minute.",
    results_unknown_registration: "Someone in the selection is no longer in this contest. Refresh the list and try again.",
    results_email_forbidden: "Only account administrators can export email addresses.",
    results_too_many_rows: "This contest has more than {resultsMaxRows} participants, too many to export at once.",
    results_export_too_often: "Your previous export is still being prepared. Wait for it to finish.",
    query_database_error: "The database refused that query:",
    archive_too_often: "The archive is being opened too often. Wait a moment and try again.",
    leaderboard_too_often: "The table is being refreshed too often. It will update again in a moment.",
    leaderboard_not_revealable: "The results cannot be revealed yet: the contest has not finished, or it was never frozen.",
    query_declined:
      "The database refused that query. This contest hides its schema, so the reason is not shown — discovering the tables is part of it.",
    query_service_down:
      "The query service is not answering right now. Nothing to do with your query — try again in a moment.",
    invalid_request: "Check the fields you filled in.",
    invalid_cidr: "Wrong IP range format. Example: 10.24.0.0/16",
    invalid_feedback_url: "The feedback address must be a full https address in plain Latin characters, such as https://forms.gle/…, naming the site by its name rather than an IP address, with no spaces or backslashes and at most {feedbackUrlMax} characters. Leave it empty to show no link.",
    mail_off: "Email is off: SMTP is not configured on the server. Nothing was sent and nothing was changed.",
    mail_no_address: "Your account has no email address, so the test message has nowhere to go. Add one to your account on the Accounts screen.",
    mail_relay_failed: "The mail server could not be reached or refused the sending account. Check the SMTP settings and the mailbox's password and permissions.",
    mail_refused: "The mail server refused the message, most often because of the recipient's mailbox.",
    mail_test_too_often: "Too many test messages in a minute. Wait a minute and try again.",
    invalid_contest_id: "Wrong contest identifier.",
    invalid_question_id: "Wrong question identifier.",
    invalid_tab_id: "Wrong tab identifier.",
    invalid_user_id: "Wrong user identifier.",
    workspace_too_often:
      "Your notes and tabs are being saved too often. Saving will resume in a moment.",
    workspace_tab_limit: "You already have as many tabs as allowed. Close one to open another.",
    workspace_last_tab: "This is your only tab, so it cannot be closed.",
    workspace_tab_not_found: "That tab no longer exists. Reload the page to see your current tabs.",
    workspace_notes_too_long:
      "Your notes are too long. Shorten them to {notesMaxChars} characters to save them.",
    workspace_tab_too_long: "This tab's text is longer than a query may be. Shorten it to save it.",
    workspace_title_invalid: "A tab name must have 1 to {tabTitleMax} characters and no line breaks.",
    workspace_text_invalid:
      "The text contains a character that cannot be saved. Remove it and try again.",
    workspace_order_mismatch:
      "The tabs changed while you were moving them. Reload the page and try again.",
    signals_too_often: "Your page activity is being reported too often. It will be sent in a moment.",
    signals_batch_too_large: "Too much page activity was sent at once. It will be sent in smaller parts.",
    signals_too_many_stored:
      "As much of your page activity has been recorded as this contest keeps. Nothing you have done is lost.",
    clarification_too_long: "A question can be at most {questionMaxChars} characters. Shorten it or ask two.",
    clarification_answer_too_long: "An answer can be at most {answerMaxChars} characters.",
    announcement_too_long: "An announcement can be at most {announcementMaxChars} characters.",
    clarification_empty: "Write something first.",
    clarification_text_invalid:
      "The text contains a character that cannot be saved. Remove it and try again.",
    clarification_too_many_open:
      "You already have {openQuestionsMax} questions waiting for an answer. You can ask another once one is answered.",
    clarification_too_often: "You are asking questions too often. Wait a minute and try again.",
    clarification_not_found: "This question is not in this contest.",
    clarification_already_answered:
      "This question has just been answered, perhaps by another organiser. Read the answer and edit it if needed.",
    clarification_not_answered: "This question has no answer yet. Answer it first.",
    clarifications_closed:
      "The contest is not running, so participants would not see an answer or an announcement.",
    clarification_invalid_cursor: "The list could not be continued. Reload the page.",
    monitor_too_often: "You are refreshing the monitoring pages too often. Wait a minute and try again.",
    monitor_participant_not_found: "This participant is not in this contest.",
    monitor_revision_not_found: "This version of the notes or tab no longer exists.",
    monitor_invalid_cursor: "The list could not be continued. Reload the page.",
    monitor_invalid_filter: "A filter is not valid. Check the dates, event types and search text.",
    profile_too_often: "You are opening your profile too often. Wait a minute and try again.",
    profile_contest_not_found: "You have no finished contest here. A contest appears in your profile once it has ended for you.",
    profile_invalid_cursor: "The list could not be continued. Reload the page.",
    profile_invalid_filter: "A filter is not valid. Check the status and the search text.",
    public_too_often: "The home page is being loaded too often. Wait a minute and try again.",
    registration_invalid_name: "Use letters, spaces, hyphens, apostrophes and periods (put a space after a period), up to {registrationNameMax} characters each.",
    registration_invalid_email: "Enter a valid email address, such as name@example.com.",
    registration_full: "Registration is full. Ask the organisers at the entrance.",
    registration_not_found: "This registration no longer exists. Reload the page.",
    signup_not_available: "Sign-up is not available here. Ask the organisers for an account.",
    signup_wrong_code: "That code is not right. Enter the code from the latest email, in the browser where you signed up.",
    signup_code_expired: "This code can no longer be used. Sign up again.",
    signup_too_soon: "A code was sent less than a minute ago. Wait a moment before asking for another.",
    signup_full: "Too many sign-ups are waiting right now. Try again later.",
    reset_link_invalid: "This link can no longer be used. Ask for a new one.",
    external_signin_failed: "Signing in through that service did not work. Try again.",
    external_signin_staff_account: "This is an organiser's or administrator's account. Sign in with its password or through your organisation's own account, or ask an administrator to reset its password.",
    external_signin_closed: "That account is not linked to an account here, and new accounts cannot be created. Ask the organisers for one.",
    external_signin_unavailable: "Signing in this way is switched off here. Sign in another way, or ask an administrator.",
    external_signin_unlinked: "An administrator disconnected this sign-in service from your account here, so you cannot sign in with it. Contact an administrator.",
    external_signin_conflict: "You cannot sign in here with that account: your account on this site is linked to another one at the same service, or your organisation is not admitted. Ask an administrator.",
    external_signin_unverified: "An account here already uses this email address but has never confirmed it. If the account is yours, sign in with its password if it has one, or reset the password by email: that confirms the address, and signing in this way will then work. If it is not yours, or the password cannot be reset by email, ask an administrator.",
    cross_origin: "The request did not come from this site. Reload the page and try again.",
    method_not_allowed: "That action is unavailable for this resource.",
    internal_error: "The server could not process the request.",
    unreachable: "The server is unreachable. Check your connection.",
  },
} as const;

export default en;

/**
 * The shape every other locale has to satisfy: the same keys, with plain
 * strings instead of the literal types `as const` produced here.
 */
type Widen<T> = T extends string ? string : { [K in keyof T]: Widen<T[K]> };
export type Dictionary = Widen<typeof en>;
