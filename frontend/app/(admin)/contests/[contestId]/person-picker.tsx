"use client";

import { useEffect, useRef, useState } from "react";

import { Button } from "@/components/ui/button";
import { Combobox, type ComboboxOption } from "@/components/ui/combobox";
import { browserRequest } from "@/lib/api/browser";
import { ApiError } from "@/lib/api/client";
import { MIN_DIRECTORY_QUERY_LENGTH } from "@/lib/api/people-terms";
import { debounce, type Debounced } from "@/lib/format/debounce";
import { fill } from "@/lib/i18n/fill";

/**
 * Debounce for the directory search: under ~200ms bursts are not collapsed,
 * past ~500ms results feel detached. Same as `users/filters.tsx`.
 */
const SEARCH_PAUSE_MS = 300;

/**
 * A person found. `id` is the account's for the directory and the
 * registration's for the participants; `email` is empty for an account
 * without one, and for a participant, whose list carries none.
 */
export type Candidate = { id: string; login: string; fullName: string; email: string };

/** How many participants one search shows: a popup's worth. */
const PARTICIPANT_MATCHES = 20;

/**
 * Where the picker searches: every account in the directory, which appoints
 * staff and enrols people, or the contest's own participants, by the
 * registration their answers are kept under.
 */
const SOURCES = {
  directory: {
    path: (contestId: string, query: string) => `/contests/${contestId}/people/directory?q=${query}`,
    id: "user_id",
    // Below the server's minimum the answer is always empty, so do not ask.
    minLength: MIN_DIRECTORY_QUERY_LENGTH,
  },
  participants: {
    path: (contestId: string, query: string) =>
      `/contests/${contestId}/participants?q=${query}&limit=${PARTICIPANT_MATCHES}`,
    id: "registration_id",
    minLength: 1,
  },
} as const;

export type PersonSource = keyof typeof SOURCES;

/**
 * Parsed by hand: importing the zod schemas would ship zod's parser to the
 * browser for four fields.
 */
function parseCandidates(payload: unknown, idField: string): Candidate[] {
  if (!payload || typeof payload !== "object") return [];
  const items = (payload as Record<string, unknown>).items;
  if (!Array.isArray(items)) return [];
  return items.flatMap((item: unknown) => {
    if (!item || typeof item !== "object") return [];
    const raw = item as Record<string, unknown>;
    const { [idField]: id, login, full_name: fullName, email } = raw;
    if (typeof id !== "string" || typeof login !== "string" || typeof fullName !== "string") return [];
    if (email !== undefined && typeof email !== "string") return [];
    // Omitted (`omitempty`) for an account with none; read as an empty string.
    return [{ id, login, fullName, email: email ?? "" }];
  });
}

/** The popup's second line: the login, plus the email when there is one. */
function describeCandidate(candidate: Candidate): string {
  return candidate.email ? `${candidate.login} · ${candidate.email}` : candidate.login;
}

function toOption(candidate: Candidate): ComboboxOption<Candidate> {
  return { key: candidate.id, value: candidate, label: candidate.fullName, description: describeCandidate(candidate) };
}

/** One of the two, so a choice always lands somewhere and only once. */
type WhereTheChoiceGoes =
  | {
      /** The hidden field that holds the choice. */
      name: string;
      onPick?: never;
    }
  | {
      /** Hands each choice on and clears the field for the next, instead of holding one. */
      onPick: (person: Candidate) => void;
      name?: never;
    };

/**
 * Search by login, name or email, choose one, submit the id. Shared by the
 * staff form, the one-person participant form and the rejudge screen, which
 * picks participants one after another (`onPick`); bulk import is a separate
 * textarea.
 */
export function PersonPicker({
  id,
  name,
  source = "directory",
  onPick,
  disabled,
  contestId,
  label,
  placeholder,
  helpText,
  searchingText,
  noResultsText,
  searchFailedText,
  changeText,
  selectedTemplate,
  help,
  helpLabel,
}: {
  id: string;
  source?: PersonSource;
  disabled?: boolean;
  contestId: string;
  label: string;
  placeholder: string;
  helpText: string;
  searchingText: string;
  noResultsText: string;
  searchFailedText: string;
  changeText: string;
  /** "Selected: {name} ({login})", filled in once someone is chosen. */
  selectedTemplate: string;
  /** Passed through to `Combobox`. */
  help?: string;
  helpLabel?: string;
} & WhereTheChoiceGoes) {
  const [inputValue, setInputValue] = useState("");
  const [options, setOptions] = useState<Candidate[]>([]);
  const [chosen, setChosen] = useState<ComboboxOption<Candidate> | null>(null);
  const [loading, setLoading] = useState(false);
  const [failed, setFailed] = useState(false);
  // Drops a slower earlier reply that returns after a later one; debouncing
  // only spaces out the starts.
  const generation = useRef(0);
  // Built in an effect and called only from handlers, where refs may be read
  // (`react-hooks/refs`).
  const runSearchRef = useRef<Debounced<[string]> | null>(null);

  const searched = SOURCES[source];

  useEffect(() => {
    const debounced = debounce((query: string) => {
      const trimmed = query.trim();
      if (trimmed.length < searched.minLength) {
        generation.current += 1;
        setOptions([]);
        setLoading(false);
        setFailed(false);
        return;
      }

      const thisGeneration = ++generation.current;
      setLoading(true);
      setFailed(false);

      browserRequest(searched.path(contestId, encodeURIComponent(trimmed)))
        .then((payload) => {
          if (thisGeneration !== generation.current) return;
          setOptions(parseCandidates(payload, searched.id));
        })
        .catch((error: unknown) => {
          if (thisGeneration !== generation.current) return;
          setOptions([]);
          setFailed(true);
          // The person already sees the failure; log anything unexpected for a
          // developer. A rethrow would only be an unhandled rejection.
          if (!(error instanceof ApiError)) console.error("directory search failed", error);
        })
        .finally(() => {
          if (thisGeneration === generation.current) setLoading(false);
        });
    }, SEARCH_PAUSE_MS);

    runSearchRef.current = debounced;
    // Cancel a timer that would fire after unmount or a contest change.
    return () => {
      debounced.cancel();
      runSearchRef.current = null;
    };
  }, [contestId, searched]);

  function runSearch(query: string) {
    runSearchRef.current?.(query);
  }

  const status = loading ? searchingText : failed ? searchFailedText : "";

  return (
    <div className="flex flex-col gap-2">
      <Combobox
        id={id}
        label={label}
        items={options.map(toOption)}
        inputValue={inputValue}
        onInputValueChange={(next) => {
          setInputValue(next);
          // Editing after a choice drops it, so an unseen id cannot be
          // submitted.
          if (chosen && next !== chosen.label) setChosen(null);
          runSearch(next);
        }}
        value={chosen}
        onValueChange={(next) => {
          if (next) runSearchRef.current?.cancel();
          if (next && onPick) {
            onPick(next.value);
            setInputValue("");
            setOptions([]);
            return;
          }
          setChosen(next);
        }}
        placeholder={placeholder}
        disabled={disabled}
        // "No matches" only once an answer came back for the current text.
        emptyMessage={loading || inputValue.trim().length < searched.minLength ? "" : noResultsText}
        statusMessage={status}
        describedBy={`${id}-help`}
        help={help}
        helpLabel={helpLabel}
      />

      {/* Announces the choice with its login, which the input text lacks. */}
      <p id={`${id}-help`} role="status" aria-live="polite" className="text-small text-ink-3">
        {chosen
          ? fill(selectedTemplate, { name: chosen.value.fullName, login: chosen.value.login })
          : helpText}
      </p>

      {chosen ? (
        <Button
          type="button"
          variant="quiet"
          size="sm"
          className="self-start"
          onClick={() => {
            setChosen(null);
            setInputValue("");
            setOptions([]);
          }}
        >
          {changeText}
        </Button>
      ) : null}

      {name === undefined ? null : <input type="hidden" name={name} value={chosen?.value.id ?? ""} />}
    </div>
  );
}
