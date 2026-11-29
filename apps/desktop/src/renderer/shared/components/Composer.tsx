import { ArrowUp, Square } from "lucide-react";
import { type KeyboardEvent, type ReactNode, useState } from "react";

const drafts = new Map<string, string>();

export function seedDraft(key: string, text: string) {
  drafts.set(key, text);
}

type Props = {
  draftKey: string;
  placeholder: string;
  onSend: (text: string) => Promise<unknown>;
  onStop?: () => void;
  running?: boolean;
  disabledReason?: string;
  error?: string;
  chips?: ReactNode;
  autoFocus?: boolean;
};

export function Composer({
  draftKey,
  placeholder,
  onSend,
  onStop,
  running,
  disabledReason,
  error,
  chips,
  autoFocus,
}: Props) {
  const [draft, setDraftState] = useState(() => drafts.get(draftKey) ?? "");
  const [sending, setSending] = useState(false);
  const canSend = draft.trim() !== "" && !sending && !disabledReason;

  const setDraft = (text: string) => {
    drafts.set(draftKey, text);
    setDraftState(text);
  };

  const send = async () => {
    if (!canSend) return;
    setSending(true);
    try {
      await onSend(draft.trim());
      setDraft("");
    } catch {
      // The caller shows the error; the draft stays so nothing typed is lost.
    } finally {
      setSending(false);
    }
  };

  const onKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
      e.preventDefault();
      void send();
    } else if (e.key === "Escape" && running && onStop) {
      e.preventDefault();
      onStop();
    }
  };

  return (
    <div>
      <form
        className="rounded-xl border border-line bg-chrome px-3 pt-2.5 pb-2 focus-within:border-accent"
        onSubmit={(e) => {
          e.preventDefault();
          void send();
        }}
      >
        <textarea
          aria-label={placeholder}
          placeholder={placeholder}
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          onKeyDown={onKeyDown}
          rows={2}
          // biome-ignore lint/a11y/noAutofocus: focusing the composer is the point of opening a chat or the new-workspace screen.
          autoFocus={autoFocus}
          className="field-sizing-content max-h-60 min-h-10 w-full resize-none bg-transparent outline-none placeholder:text-muted focus-visible:outline-none"
        />
        <div className="flex items-center gap-2 text-xs text-muted">
          {chips}
          <span className="ml-auto">{disabledReason}</span>
          {running && onStop && (
            <button type="button" className="btn btn-ghost px-2 py-1 text-xs" onClick={onStop} title="Stop (Esc)">
              <Square aria-hidden className="size-3 fill-current" />
              Stop
            </button>
          )}
          <button type="submit" className="btn btn-primary size-7 px-0 py-0" disabled={!canSend} aria-label="Send">
            <ArrowUp aria-hidden className="size-4" />
          </button>
        </div>
      </form>
      {error && (
        <p role="alert" className="mt-1.5 px-1 text-xs text-danger">
          {error}
        </p>
      )}
    </div>
  );
}
