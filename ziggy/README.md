# Ziggy

Ziggy helps restaurant guests ask about one branch or find a table on
WhatsApp. Each branch can opt in with its own OpenAI API key. The fixed
reservation menu and staff handoff also work without Ziggy.

This MIT-licensed Zig program adapts the single-agent design of
[Sahil Lavingia’s Mote](https://github.com/slavingia/mote/tree/99d6081695935a815a961d47f3507f30c4c361f5).
It replaces the open-ended [turn loop](https://github.com/slavingia/mote/blob/99d6081695935a815a961d47f3507f30c4c361f5/mote/agent.py)
with a bounded turn and uses one approved branch profile as its memory.
It does not implement Mote's shell, file edits, Git history, calendar,
plugins or general MCP client. No Python runtime is required.
Keep [the MIT notice](LICENSE) with copies and binaries.
The Go integration in Gomar retains Gomar's BSD-3-Clause license.

## Build

Use Zig 0.15.2. From the Gomar repository root, after installing the
locked frontend dependencies, run these commands.

```sh
bash scripts/build-app.sh
bash scripts/test-ziggy.sh
```

Ship `bin/gomar-ziggy` and `bin/gomar-ziggy.LICENSE` beside
`bin/gomar-server` in the same trusted release directory. The main
build still works without Zig. To build just the standalone program, run
`zig build-exe ziggy/main.zig -O ReleaseSmall -femit-bin=gomar-ziggy`.

## Set up a branch

Follow [WhatsApp setup](../app/WHATSAPP.md) with a test number first.
The operator sets `OpenAIKeyFile` and `ZiggyFile` on that number's private
configuration. Both are absolute paths to files owned by the service user
with mode 0400 or 0600. Use a separate provider project for each owner.
Set usage limits and monitor costs with the provider. Never put keys in
chat, the branch profile, an MCP prompt or a public repository.

The owner supplies the API key through a private channel. Store only the
key in the first file. Put approved public answers in the second file.
Match all three scope values exactly to the number configuration. This
synthetic profile shows the format.

```json
{
  "business": "ejemplo",
  "branch": "centro",
  "venue": "ejemplo-centro",
  "facts": {
    "address": "Estamos en la esquina de Plaza y Parque.",
    "hours": "Abrimos de martes a domingo de 19 a 23.",
    "seating": "Tenemos salón y patio. El equipo confirma el sector según el clima.",
    "vegan": "La carta marca los platos veganos con una hoja.",
    "vegetarian": "Tenemos opciones vegetarianas en la sección de pastas."
  }
}
```

Each answer can contain up to 480 UTF-8 bytes. Omit unknown facts.
Review the profile when the menu changes. The bot uses the branch's existing
PDF sharing setting. It does not infer ingredients or allergens from a PDF.
Restart after changing either file. Check **Reservas → WhatsApp** or
`gomar_open_whatsapp_settings` for the configuration flag. This flag
does not verify provider delivery. Remove `ZiggyFile` to restore the older
availability-only assistant. Remove both paths to return to fixed options.

## Test a guest turn

A new conversation opens with the fixed menu. Choose **3 · Hablar con
Ziggy** and send **¿Tienen patio?** without a prefix. Check the branch answer. Send
**mañana para cuatro** and check the times against that branch's live
inventory. Only a guest who chooses a time and explicitly confirms with
a name can create a pending request. Staff must still confirm it.
Use **menú** to leave the AI conversation. Test **0**, **quiero hablar con una persona**, a staff reply and **bot** on both devices before enabling
the number. Repeat with a second branch that has different public facts.

The executable reads one JSON turn from stdin and returns one JSON action.
It receives lowercase text and public facts. A local answer costs no model
call. On `classify`, the host can send the current question and a short
instruction with the local date to OpenAI. It gives Ziggy one structured
choice for a second step. The model cannot return guest-facing prose or
write data. The host validates dates, party sizes and availability. A
provider or process error leaves the fixed menu available.

Guest prompts can contain personal details despite input checks. Explain
provider use in the branch privacy notice. Do not request health information.
Recognized allergy questions and missing facts pause the bot for staff.
Staff need to monitor the chat. The assistant does not guarantee that it
recognizes every phrasing.
