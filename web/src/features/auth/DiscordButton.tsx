import { useState } from "react";
import { Button } from "../../components/ui";
import { errorText, signInWithDiscord } from "../../lib/api";

export function DiscordButton({ invitation, onDone, onError, label = "Continue with Discord" }: { invitation?: string; onDone?: () => void; onError: (text: string) => void; label?: string }) {
  const [busy, setBusy] = useState(false);
  const start = async () => {
    setBusy(true);
    onError("");
    try {
      await signInWithDiscord(invitation);
      onDone?.();
    } catch (e) {
      // Closing the Discord window is not an error worth explaining.
      if (!(e instanceof Error && "isAbort" in e && e.isAbort)) onError(errorText(e));
    }
    setBusy(false);
  };
  return (
    <Button busy={busy} onClick={() => void start()} className="w-full border-transparent bg-[#5865f2] text-white hover:border-transparent hover:brightness-110">
      <svg viewBox="0 0 24 24" aria-hidden className="size-5" fill="currentColor">
        <path d="M19.500 5.300A17 17 0 0 0 15.300 4l-.6 1.200a15.500 15.500 0 0 0-5.400 0L8.700 4a17 17 0 0 0-4.200 1.300C1.900 9.200 1.200 13 1.500 16.700A17 17 0 0 0 6.700 19.300l1.100-1.800a11 11 0 0 1-1.700-.8l.4-.3a12.200 12.200 0 0 0 11 0l.4.3a11 11 0 0 1-1.700.8l1.100 1.800a17 17 0 0 0 5.200-2.600c.4-4.300-.7-8-3-11.400zM8.700 14.500c-1 0-1.900-1-1.900-2.100s.8-2.100 1.900-2.100 1.900 1 1.900 2.100-.8 2.100-1.900 2.100zm6.600 0c-1 0-1.900-1-1.900-2.100s.8-2.100 1.900-2.100 1.900 1 1.900 2.100-.8 2.100-1.900 2.100z" />
      </svg>
      {label}
    </Button>
  );
}

export function Or() {
  return (
    <div className="flex items-center gap-3 text-sm text-soft">
      <span className="h-px flex-1 bg-line" />
      or
      <span className="h-px flex-1 bg-line" />
    </div>
  );
}
