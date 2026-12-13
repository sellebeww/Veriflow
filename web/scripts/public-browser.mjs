// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { spawn } from "node:child_process";
import { once } from "node:events";
import { mkdtemp, readFile, readdir, rm, writeFile } from "node:fs/promises";
import { join } from "node:path";
import assert from "node:assert/strict";
import { messages } from "../src/i18n.ts";

const [, , executable, origin] = process.argv;
const selection = "/s/beasiswa-uji";
const profile = await mkdtemp("/tmp/veriflow-applicant-chrome-");
const downloads = await mkdtemp("/tmp/veriflow-applicant-downloads-");
const delay = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
const browser = spawn(
  executable,
  [
    "--headless",
    "--remote-debugging-port=0",
    "--disable-background-networking",
    "--no-first-run",
    `--user-data-dir=${profile}`,
    "about:blank",
  ],
  { stdio: "ignore" },
);
let socket;
try {
  let port;
  for (let tries = 0; tries < 120 && !port; tries++) {
    port = await readFile(join(profile, "DevToolsActivePort"), "utf8")
      .then((value) => value.split("\n")[0])
      .catch(() => undefined);
    if (!port) {
      await delay(100);
    }
  }
  assert.ok(port, "Chrome debugging port");
  const [page] = await fetch(`http://127.0.0.1:${port}/json/list`).then(
    (reply) => reply.json(),
  );
  socket = new WebSocket(page.webSocketDebuggerUrl);
  await once(socket, "open");
  let seq = 0;
  const pending = new Map();
  const requests = [];
  socket.addEventListener("message", ({ data }) => {
    const event = JSON.parse(data);
    if (event.method === "Network.requestWillBeSent") {
      requests.push(event.params.request);
    }
    const wait = pending.get(event.id);
    if (wait) {
      pending.delete(event.id);
      if (event.error) {
        wait.reject(new Error(event.error.message));
      } else {
        wait.resolve(event.result);
      }
    }
  });
  const command = (method, params = {}) =>
    new Promise((resolve, reject) => {
      const id = ++seq;
      pending.set(id, { resolve, reject });
      socket.send(JSON.stringify({ id, method, params }));
    });
  async function evalJS(expression) {
    const { result, exceptionDetails } = await command("Runtime.evaluate", {
      expression,
      returnByValue: true,
      awaitPromise: true,
    });
    if (exceptionDetails) {
      throw new Error(
        exceptionDetails.exception?.description ?? exceptionDetails.text,
      );
    }
    return result.value;
  }
  async function wait(expression) {
    for (let i = 0; i < 150; i++) {
      if (await evalJS(`Boolean(${expression})`)) {
        return;
      }
      await delay(65);
    }
    throw new Error(
      `Timed out: ${expression}\n${await evalJS("document.body.innerText")}`,
    );
  }
  const text = (value) =>
    wait(`document.body?.innerText.includes(${JSON.stringify(value)})`);
  const click = (label) =>
    evalJS(`(() => {
    const node=[...document.querySelectorAll('button'),...document.querySelectorAll('a')].find(n=>n.textContent===${JSON.stringify(label)});
    if(!node||node.disabled)throw Error("Missing action");
    node.focus();
    node.click();
  })()`);
  const enter = (label, value) =>
    evalJS(`(() => {
    const node=[...document.querySelectorAll('label')].find(l=>l.textContent===${JSON.stringify(label)}).control;
    const prototype=node instanceof HTMLSelectElement?HTMLSelectElement.prototype:node instanceof HTMLTextAreaElement?HTMLTextAreaElement.prototype:HTMLInputElement.prototype;
    Object.getOwnPropertyDescriptor(prototype,"value").set.call(node,${JSON.stringify(value)});
    node.dispatchEvent(new Event(node instanceof HTMLSelectElement?"change":"input",{bubbles:true}));
  })()`);
  const auditedScreens = new Set();
  async function pressKey(key, windowsVirtualKeyCode) {
    const event = { key, code: key, windowsVirtualKeyCode };
    await command("Input.dispatchKeyEvent", { type: "rawKeyDown", ...event });
    await command("Input.dispatchKeyEvent", { type: "keyUp", ...event });
  }
  async function keyboardAudit(name) {
    const count = await evalJS(`(() => {
      const visible=[...document.querySelectorAll("main button,main a[href],main input,main textarea,main select,main summary,main [tabindex]")].filter(node=>node.getClientRects().length&&getComputedStyle(node).visibility!=="hidden"&&(!node.closest("details:not([open])")||node.tagName==="SUMMARY"));
      const unnamed=visible.filter(node=>!(node.getAttribute("aria-label")||node.textContent?.trim()||[...(node.labels??[])].some(l=>l.textContent.trim())));
      if(unnamed.length)throw Error("Unnamed control: "+unnamed[0].tagName);
      const small=visible.filter(node=>node.matches('button,summary,.nav-link,.back-link,input:not([type="checkbox"]):not([type="radio"]),select')&&node.getBoundingClientRect().height<44);
      if(small.length)throw Error("Touch target under 44px: "+small[0].tagName);
      window.auditControls=new Set(visible.filter(node=>node.tabIndex>=0&&!node.matches(':disabled')));
      document.querySelector(".skip").focus();
      return window.auditControls.size;
    })()`);
    await pressKey("Tab", 9);
    assert.equal(
      await evalJS("document.activeElement.classList.contains('brand')"),
      true,
      `Focus order in ${name}`,
    );
    await evalJS("document.querySelector('.skip').focus()");
    await pressKey("Enter", 13);
    assert.equal(await evalJS("document.activeElement.id"), "main-content");
    let visited = 0;
    for (let attempt = 0; attempt < count * 8 && visited < count; attempt++) {
      await pressKey("Tab", 9);
      const target = await evalJS(`(() => {
        const active=document.activeElement;
        const fresh=window.auditControls.delete(active);
        const segment=active===window.auditLastControl&&active.matches('input[type="datetime-local"]');
        window.auditLastControl=active;
        const style=getComputedStyle(active);
        const visible=style.outlineStyle==='solid'&&parseFloat(style.outlineWidth)>=2;
        return {fresh,segment,visible,tag:active.tagName,type:active.type};
      })()`);
      assert.ok(
        target.visible && (target.fresh || target.segment),
        `Visible focus for keyboard control ${visited + 1} of ${count} in ${name}: ${JSON.stringify(target)}`,
      );
      if (target.fresh) {
        visited++;
      }
    }
    assert.equal(await evalJS("window.auditControls.size"), 0);
    assert.equal(
      await evalJS("document.documentElement.scrollWidth===innerWidth"),
      true,
      `360px layout in ${name}`,
    );
    auditedScreens.add(name);
    return count;
  }
  async function go(path, label, screen) {
    await command("Page.navigate", { url: origin + path });
    await text(label);
    if (screen) {
      await keyboardAudit(screen);
    }
  }
  async function transition(name) {
    const response = await fetch(origin + "/_phase8/" + name, {
      method: "POST",
    });
    assert.equal(response.status, 204, await response.text());
  }

  async function capture(name) {
    const directory = process.env.VERIFLOW_AUDIT_SCREENSHOTS;
    if (directory) {
      const { data } = await command("Page.captureScreenshot", {
        format: "png",
      });
      await writeFile(
        join(directory, name + ".png"),
        Buffer.from(data, "base64"),
      );
    }
  }

  await command("Page.enable");
  await command("Network.enable");
  await command("Browser.setDownloadBehavior", {
    behavior: "allow",
    downloadPath: downloads,
  });
  await command("Emulation.setDeviceMetricsOverride", {
    width: 360,
    height: 840,
    deviceScaleFactor: 1,
    mobile: false,
  });
  await go("/?audit=signin#/", messages.signIn, "admin-sign-in");
  await click(messages.signUp);
  await text(messages.passwordHint);
  await keyboardAudit("admin-sign-up");
  await click(messages.signIn);
  await enter(messages.email, "browser-organizer@example.invalid");
  await enter(messages.password, "synthetic-browser-passphrase");
  await click(messages.signIn);
  await text(messages.selectionList);
  await keyboardAudit("admin-list");
  await go("/?audit=create#/baru", messages.createIntro, "admin-create");
  await enter(messages.name, "Synthetic draft");
  await enter(messages.slug, "synthetic-draft");
  await click(messages.create);
  await text(messages.editorIntro);
  await keyboardAudit("admin-editor");
  await enter(messages.quota, "-1");
  await text(messages.fieldInvalid);
  await enter(messages.quota, "1");
  await click(messages.lock);
  await text(messages.lockTitle);
  assert.equal(
    await evalJS("document.activeElement.textContent"),
    messages.cancel,
  );
  await command("Input.dispatchKeyEvent", {
    type: "rawKeyDown",
    key: "Escape",
    code: "Escape",
    windowsVirtualKeyCode: 27,
  });
  await command("Input.dispatchKeyEvent", {
    type: "keyUp",
    key: "Escape",
    code: "Escape",
    windowsVirtualKeyCode: 27,
  });
  await wait("!document.querySelector('dialog')");
  assert.equal(
    await evalJS("document.activeElement.textContent"),
    messages.lock,
  );
  await click(messages.lock);
  await click(messages.lockConfirm);
  await text(messages.lockedNote);
  await keyboardAudit("admin-locked");
  await go("/?audit=help#/bantuan", messages.honest, "help");

  await go(selection, "Beasiswa Uji", "public-selection");
  await text(messages.simulation);
  await evalJS("window.scrollTo(0,0)");
  await wait("document.querySelector('.brand img').naturalWidth > 0");
  await capture("selection-360");
  await click(messages.publicRegister);
  await text(messages.privateIdentity);
  await keyboardAudit("public-register");
  await enter(messages.selectTrack, "umum");
  await enter("nilai", "85,5");
  await enter(messages.accountName, "Pendaftar Sintetis");
  await enter(messages.applicantContact, "browser-fixture@example.invalid");
  await enter(messages.uniqueID, "phase8-browser-fixture");
  await evalJS(
    `(()=>{const b=[...document.querySelectorAll("button")].find(b=>b.textContent===${JSON.stringify(messages.submitRegistration)});b.click();b.click()})()`,
  );
  await text(messages.retryReceipt);
  await click(messages.retryReceipt);
  await text(messages.receiptReady);
  await wait("document.activeElement.tagName==='H2'");
  assert.equal(
    await evalJS(
      `!![...document.querySelectorAll("a")].find(a=>a.textContent===${JSON.stringify(messages.publicProof)})`,
    ),
    false,
  );
  await command("Input.dispatchKeyEvent", {
    type: "rawKeyDown",
    key: "Tab",
    code: "Tab",
    windowsVirtualKeyCode: 9,
  });
  await command("Input.dispatchKeyEvent", {
    type: "keyUp",
    key: "Tab",
    code: "Tab",
    windowsVirtualKeyCode: 9,
  });
  assert.equal(
    await evalJS("document.activeElement.textContent"),
    messages.copy,
  );
  await click(messages.saveReceipt);
  let filename;
  for (let i = 0; i < 90 && !filename; i++) {
    filename = (await readdir(downloads)).find((name) =>
      name.endsWith(".json"),
    );
    if (!filename) {
      await delay(100);
    }
  }
  assert.ok(filename, "real receipt download");
  const file = await readFile(join(downloads, filename), "utf8");
  const receipt = JSON.parse(file);
  assert.deepEqual(Object.keys(receipt).sort(), ["leaf", "receipt", "secret"]);
  for (const identity of [
    "Pendaftar Sintetis",
    "browser-fixture@example.invalid",
    "phase8-browser-fixture",
  ]) {
    assert.ok(!file.includes(identity), "download has no private identity");
  }
  assert.equal(receipt.secret.length, 64);
  assert.equal(receipt.leaf.attrs.nilai, 8550);
  await evalJS("document.querySelector('input[type=checkbox]').click()");
  await click(messages.publicProof);
  await text(messages.proofIntro);
  await keyboardAudit("public-proof");
  const doc = await command("DOM.getDocument");
  const node = await command("DOM.querySelector", {
    nodeId: doc.root.nodeId,
    selector: 'input[type="file"]',
  });
  await command("DOM.setFileInputFiles", {
    nodeId: node.nodeId,
    files: [join(downloads, filename)],
  });
  await click(messages.useReceipt);
  await text(messages.pendingVerdict);
  await text(messages.receiptPass);
  await wait('document.querySelectorAll(".proof-check .tone-good").length>0');
  assert.equal(await evalJS("document.querySelector('.verdict-good')"), null);
  await transition("close");
  await click(messages.useReceipt);
  await text(messages.inclusionPass);
  await text(messages.pendingVerdict);
  assert.equal(await evalJS("document.querySelector('.verdict-good')"), null);
  await go(
    "/?audit=decision#/seleksi/browser-selection",
    messages.decisionsHint,
    "admin-decision",
  );
  await enter(messages.ticket, receipt.leaf.ticket);
  await click(messages.search);
  await text(messages.noDecision);
  await go(selection + "/proof?audit=return", messages.proofIntro);
  await enter(messages.receiptPaste, file);

  await transition("review");
  await click(messages.useReceipt);
  await text(messages.decisionNotVerified);
  await transition("execute");
  await click(messages.useReceipt);
  await text(messages.allPassed);
  await text(messages.reinstated);
  await wait(
    "document.querySelector('#proof-verdict')?.textContent===" +
      JSON.stringify(messages.provenVerdict),
  );
  await wait("document.activeElement.classList.contains('verdict-good')");
  assert.equal(
    await evalJS(
      "document.querySelectorAll('.proof-check > .tone-good').length",
    ),
    3,
  );
  await capture("proof-360");
  assert.equal(
    await evalJS("document.documentElement.scrollWidth===innerWidth"),
    true,
  );
  assert.equal(
    await evalJS(
      "[...document.querySelectorAll('button')].filter(b=>b.getClientRects().length).every(b=>b.getBoundingClientRect().height>=44)",
    ),
    true,
  );

  for (const [change, message] of [
    [
      (r) => {
        r.receipt.signature = "00".repeat(64);
      },
      messages.badReceiptSignature,
    ],
    [
      (r) => {
        r.leaf.attrs.nilai = 8551;
      },
      messages.badReceiptLeaf,
    ],
    [
      (r) => {
        r.secret = "00".repeat(32);
      },
      messages.badReceiptOwner,
    ],
  ]) {
    const changed = JSON.parse(file);
    change(changed);
    await enter(messages.receiptPaste, JSON.stringify(changed));
    await click(messages.useReceipt);
    await text(message);
    await wait(
      "document.querySelector('#proof-verdict')?.textContent===" +
        JSON.stringify(messages.failedVerdict),
    );
  }

  await go(
    selection +
      "/proof?local=1#receipt=" +
      Buffer.from(file).toString("base64url"),
    messages.allPassed,
  );
  assert.equal(await evalJS("location.hash"), "");
  await evalJS(
    `[...document.querySelectorAll('summary')].find(n=>n.textContent===${JSON.stringify(messages.missingButton)}).click()`,
  );
  const share = await evalJS(
    "document.querySelector('textarea[readonly]').value",
  );
  assert.ok(share.includes(receipt.receipt.signature));
  assert.ok(!share.includes(receipt.secret));

  await transition("corrupt");
  await enter(messages.receiptPaste, file);
  await click(messages.useReceipt);
  await text(messages.badEntries);
  await text(messages.receiptPass);
  assert.equal(
    await evalJS("document.querySelector('#proof-verdict').textContent"),
    messages.failedVerdict,
  );
  assert.equal(
    await evalJS(
      `document.body.innerText.includes(${JSON.stringify(messages.missingEntry)})`,
    ),
    false,
  );
  await transition("restore");

  await go(selection + "/entries", messages.publicEntries, "public-entries");
  await enter(messages.ticket, receipt.leaf.ticket);
  await click(messages.search);
  await text(receipt.leaf.ticket);
  assert.equal(
    await evalJS("document.body.innerText.includes('Pendaftar Sintetis')"),
    false,
  );
  await go(selection + "/result", messages.accepted, "public-result");
  await text(receipt.leaf.ticket);
  await text("85,5");
  await go("/verify", messages.auditIntro, "auditor");
  const bundle = await fetch(origin + "/api/v1" + selection + "/bundle").then(
    (res) => res.text(),
  );
  await enter(messages.bundlePaste, bundle);
  await click(messages.runAudit);
  await text(messages.bundleVerified);

  for (const [change, message] of [
    [(b) => b.entries.pop(), messages.badEntries],
    [(b) => b.entries[0].attrs.nilai++, messages.badEntries],
    [(b) => (b.decisions[0].decision = "reinstate"), messages.badDecisions],
    [(b) => b.rounds.at(-1).round++, messages.badRound],
  ]) {
    const changed = JSON.parse(bundle);
    change(changed);
    await enter(messages.bundlePaste, JSON.stringify(changed));
    await click(messages.runAudit);
    await text(message);
    assert.equal(
      await evalJS(
        `document.body.innerText.includes(${JSON.stringify(messages.bundleVerified)})`,
      ),
      false,
    );
  }

  await go("/verify?mode=drop", messages.auditIntro);
  await evalJS(`(() => {
   const data=new DataTransfer();
   data.items.add(new File([${JSON.stringify(bundle)}],"bundle.json",{type:"application/json"}));
   document.querySelector(".drop-zone").dispatchEvent(new DragEvent("drop",{bubbles:true,dataTransfer:data}));
  })()`);
  await click(messages.runAudit);
  await text(messages.bundleVerified);

  const resourceRequests = requests.filter((r) => r.url.startsWith("http"));
  assert.ok(resourceRequests.every((r) => r.url.startsWith(origin + "/")));
  // DevTools carries urlFragment as local navigation metadata. The following
  // fields represent what the browser sends in an HTTP request.
  const transmitted = requests.map(({ url, headers, postData }) =>
    JSON.stringify({ url, headers, postData }),
  );
  assert.ok(
    transmitted.every((request) => !request.includes(receipt.secret)),
    "secret never leaves the browser",
  );
  assert.ok(
    transmitted.every(
      (request) => !request.includes(Buffer.from(file).toString("base64url")),
    ),
    "receipt fragment never leaves the browser",
  );
  const posts = requests.filter(
    (r) => r.method === "POST" && r.url.endsWith("/register"),
  );
  assert.equal(posts.length, 2);
  assert.equal(posts[0].postData, posts[1].postData);
  const key = (request) =>
    Object.entries(request.headers).find(
      ([key]) => key.toLowerCase() === "idempotency-key",
    )?.[1];
  assert.ok(key(posts[0]));
  assert.equal(key(posts[0]), key(posts[1]));
  assert.ok(
    posts.every((req) => !Object.hasOwn(JSON.parse(req.postData), "secret")),
  );
  const version = await command("Browser.getVersion");
  console.log(
    JSON.stringify({
      browser: version.product,
      requests: resourceRequests.length,
      registrationPosts: posts.length,
      viewport: 360,
      keyboardScreens: [...auditedScreens],
      outcome: "TERBUKTI",
    }),
  );
} finally {
  socket?.close();
  if (browser.exitCode === null) {
    browser.kill("SIGTERM");
    await once(browser, "exit").catch(() => undefined);
  }
  await Promise.all(
    [profile, downloads].map((path) =>
      rm(path, { recursive: true, force: true, maxRetries: 5 }).catch(
        () => undefined,
      ),
    ),
  );
}
