// The CLI injects JSON as "input" at the start of this temporary module.
// Use GitHub's visible controls in the user's own ego-browser session.
const { Plan: plan, Save: save, Space: space } = input;
const task = await createTaskSpace(space);
console.log("XG_PIN:opened");
const page = task.page("p1");
const before = plan.Before ?? [];
const after = plan.After ?? [];
const id = item => "pinned-item-" + item.databaseId + "-Repository-user-profile";
const same = (left, right) => left.length === right.length && left.every((v, i) => v === right[i]);
const snapshot = () => page.snapshot({ scope: "full_page" });
const identity = () => page.evaluate(() => ({
  url: location.origin + location.pathname,
  user: document.querySelector('meta[name="user-login"]')?.content || ""
}));
const state = () => page.evaluate(() => {
  const options = [...document.querySelectorAll("dialog[open] input[type=checkbox]")];
  return {
    checked: options.filter(x => x.checked).map(x => x.id),
    all: options.map(x => x.id)
  };
});

const url = "https://github.com/" + encodeURIComponent(plan.Login);
let submitted = false;
async function run() {
  await page.goto(url);
  const initial = await snapshot();
  const account = await identity();
  if (!account.user) {
    await task.handOff();
    return "login";
  }
  if (account.user !== plan.Login || account.url !== url) return "account";
  if (!initial.includes("Customize your pins")) return "ui";
  await page.click('loc=role:button[name="Customize your pins"]');
  await page.waitForFunction(() => document.querySelector("dialog[open] input[type=checkbox]"), undefined, {timeout:15000});
  const picker = await snapshot();
  if (!picker.includes("Edit pinned items") || !picker.includes("Save pins")) return "ui";
  const start = await state();
  if (!same(start.checked, before.map(id))) return "conflict";
  if (!save) return "ok";

  const removed = before.filter(x => !after.some(y => id(y) === id(x)));
  const added = after.filter(x => !before.some(y => id(y) === id(x)));
  for (const x of [...removed, ...added]) {
    const key = id(x);
    const adding = added.includes(x);
    const filter = 'loc=css:dialog[open] input[placeholder="Filter repositories"]';
    const search = !(await state()).all.includes(key);
    if (search) {
      if (!adding || !picker.includes("Filter repositories")) return "missing";
      await page.fill(filter, x.nameWithOwner.split("/")[1]);
      try {
        await page.waitForFunction(k => !!document.getElementById(k), key, {timeout:8000});
      } catch { return "missing"; }
    }
    await snapshot();
    const now = await state();
    if (!now.all.includes(key) || now.checked.includes(key) === adding) return "selection";
    await page.click("loc=css:dialog[open] input#" + key);
    if (search) {
      await snapshot();
      await page.fill(filter, "");
    }
  }
  const final = await snapshot();
  const check = await identity();
  if (check.user !== plan.Login || check.url !== url) return "account";
  const chosen = (await state()).checked;
  if (!same(chosen.sort(), after.map(id).sort()) || !final.includes("Save pins")) return "selection";
  submitted = true;
  await page.click('loc=role:button[name="Save pins"]');
  await page.waitForSelector('loc=role:button[name="Save pins"]', {state:"hidden", timeout:15000});
  return "ok";
}
try {
  console.log("XG_PIN:" + await run());
} catch {
  console.log(submitted ? "XG_PIN:uncertain" : "XG_PIN:ui");
}
