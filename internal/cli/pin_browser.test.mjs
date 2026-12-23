// Run with node --test internal/cli/pin_browser.test.mjs. No browser or network.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import vm from 'node:vm';

const script = await readFile(new URL('./pin_browser.mjs', import.meta.url), 'utf8');
const repo = n => ({nameWithOwner:'demo/r'+n, databaseId:n});
const key = n => 'pinned-item-'+n+'-Repository-user-profile';

async function simulate({ save=true, login='demo', checked=[1,2], failClick=false, failSave=false }={}) {
  const messages = [], clicks = [];
  const input = {Space:'offline', Save:save, Plan:{Login:'demo', Before:[repo(1),repo(2)], After:[repo(2),repo(3)]}};
  const boxes = [1,2,3].map(n=>({id:key(n), checked:checked.includes(n)}));
  let saves = 0;
  const page = {
    goto: async url => assert.equal(url, 'https://github.com/demo'),
    snapshot: async ()=>'Customize your pins Edit pinned items Save pins',
    evaluate: async f=>f(),
    waitForFunction: async f=>assert.ok(f()),
    waitForSelector: async ()=>{if(failSave)throw Error('timeout')},
    click: async selector=>{
      clicks.push(selector);
      if(selector.includes('Customize your pins'))return;
      if(selector.includes('Save pins')){saves++;return}
      const option = boxes.find(b=>selector.endsWith('#'+b.id));
      assert.ok(option);
      if(!failClick)option.checked=!option.checked;
    }
  };
  await vm.runInNewContext('(async()=>{'+script+'\n})()',{
    input, createTaskSpace:async()=>({page:()=>page}),
    location:{origin:'https://github.com',pathname:'/demo'},
    document:{
      querySelector:sel=>sel.startsWith('meta')?{content:login}:boxes[0],
      querySelectorAll:()=>boxes
    },
    console:{log:s=>messages.push(s)}
  });
  return {saves, clicks, status:messages.at(-1), selected:boxes.filter(b=>b.checked).map(b=>b.id)};
}
test('only requested repository IDs change, followed by one save',async()=>{
  const result = await simulate();
  assert.equal(result.status, 'XG_PIN:ok');
  assert.equal(result.saves,1);
  assert.deepEqual(result.selected,[key(2),key(3)]);
});
test('the read-only check leaves every option untouched',async()=>{
  const result = await simulate({save:false});
  assert.equal(result.status,'XG_PIN:ok');
  assert.equal(result.clicks.length,1);
  assert.equal(result.saves,0);
});
test('block a different user, remote change, or a checkbox that did not change',async()=>{
  for(const [options,status] of [[{login:'other'},'account'],[{checked:[1]},'conflict'],[{failClick:true},'selection']]){
    const result = await simulate(options);
    assert.equal(result.status,'XG_PIN:'+status);
    assert.equal(result.saves,0);
  }
});
test('a failed confirmation never resends',async()=>{
  const result = await simulate({failSave:true});
  assert.equal(result.status,'XG_PIN:uncertain');
  assert.equal(result.saves,1);
});
