import { post } from "../shared/api.ts";
import { requireElement } from "../shared/page.ts";
import { createPasskey, usePasskey } from "../shared/passkey.ts";
import { keepTicket } from "../shared/ticket.ts";
import { runAction } from "./action.ts";

const createForm = requireElement("create-form", HTMLFormElement);
const verifyForm = requireElement("verify-form", HTMLFormElement);
const codeField = requireElement("setup-code", HTMLInputElement);

let redeemedCode = "";

/** A code works once. When creating the passkey fails, trying again needs none. */
async function redeemOnce(code: string): Promise<void> {
  if (code !== redeemedCode) {
    await post("/api/setup/redeem", { code });
    redeemedCode = code;
  }
}

async function create(): Promise<void> {
  await redeemOnce(codeField.value);
  await createPasskey();
  createForm.hidden = true;
  verifyForm.hidden = false;
  requireElement("verify-title", HTMLElement).focus();
}

async function verify(): Promise<void> {
  keepTicket(await usePasskey("setup/verify"));
  location.assign("/");
}

function onSubmit(form: HTMLFormElement, buttonId: string, action: () => Promise<void>): void {
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    void runAction(requireElement(buttonId, HTMLButtonElement), action);
  });
}

onSubmit(createForm, "create", create);
onSubmit(verifyForm, "verify", verify);
