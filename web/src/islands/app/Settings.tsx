import { useState } from "react";

import { Button } from "@app/components/Button";
import { Panel } from "@app/components/Panel";
import { AgentAccessDialog } from "@app/islands/app/AgentAccess";
import { Session } from "@app/islands/app/Session";
import { Tokens } from "@app/islands/app/Tokens";

/** The signed-in user's own: where they are signed in, their tokens, and letting an agent in. */
export function Settings() {
  return (
    <main className="mx-auto flex w-full max-w-6xl flex-col gap-8 px-(--h-padding) py-6">
      <Session />
      <Tokens />
      <AgentAccessPanel />
    </main>
  );
}

/** The same as the header's, for whoever looks for it among the tokens. */
function AgentAccessPanel() {
  const [open, setOpen] = useState(false);
  return (
    <Panel
      title="Agent access"
      description="A link to give an AI agent access to your projects and the API. The link is valid for 5 minutes, its token for 30."
      actions={<Button onClick={() => setOpen(true)}>Agent access</Button>}
    >
      <AgentAccessDialog open={open} onClose={() => setOpen(false)} />
    </Panel>
  );
}
