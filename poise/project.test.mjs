import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import {dirname,join} from 'node:path';
import {resolveDependency} from './deps.mjs';
import {tmpdir} from 'node:os';
import {initProject,linkRule} from './project.mjs';
import {inspect} from './inspect.mjs';
import {runChecks} from './runner.mjs';

function fixture(t){
  const root=fs.mkdtempSync(join(tmpdir(),'existing-app-'));
  t.after(()=>fs.rmSync(root,{recursive:true,force:true}));
  const read=p=>fs.readFileSync(join(root,p),'utf8');
  const write=(p,s)=>fs.writeFileSync(join(root,p),s);
  write('terms.md','# Billing\r\n\r\nEveryone sees\r\nthe final price.  \r\n\r\nOnly guests pay.');
  write('price.mjs','export function price(){return 100;}');
  write('price.test.mjs',"import {describe,it} from 'node:test';describe('Price',()=>{it('shows €1',()=>{})})");
  const args=['terms.md:4','--code','price.mjs','--test','price.test.mjs','--id','price'];
  return {root,read,write,args,link:(a=args)=>linkRule(a,root)};
}

test('init and CI are additive, repeatable and respect a custom workflow',t=>{
  const {root,read,write}=fixture(t);
  const a=initProject([root]), b=initProject([root,'--ci']);
  assert.equal(a.repo,b.repo);
  assert.deepEqual(initProject([root,'--ci']).created,[]);
  const path='.github/workflows/poise.yml';
  assert.match(read(path),/poise check --json/);
  write(path,'custom');
  assert.throws(()=>initProject([root,'--ci']),/overwrite/);
  assert.equal(read(path),'custom');
  assert.equal(read('price.mjs'),'export function price(){return 100;}');
});

test('dry run previews a CRLF paragraph, then repeated linking preserves its ID and review status',t=>{
  const {root,read,write,args,link}=fixture(t);
  initProject([root]);
  const before=read('terms.md');
  assert.equal(link([...args,'--dry-run']).markerAdded,true);
  assert.equal(read('terms.md'),before);
  assert.deepEqual(inspect([root]).rules,[]);
  link();
  assert.equal(read('terms.md'),before.replace('price.','price. <!--p:price-->'));
  assert.equal(link().unchanged,true);
  assert.equal(runChecks([root]).passed,true);
  write('terms.md',read('terms.md').replace('Everyone','Nobody'));
  assert.equal(link().unchanged,true);
  assert.equal(runChecks([root]).passed,false);
  link(['terms.md:6',...args.slice(1,-2)]);
  assert.equal(inspect([root]).rules.length,2);
  assert.equal(inspect([root]).edges.filter(e=>e[1]==='defines').length,2);
});

test('missing, ambiguous and non-prose targets leave the draft alone',t=>{
  const {root,read,write,args,link}=fixture(t);
  initProject([root]);
  const before=read('terms.md');
  assert.throws(()=>link(['terms.md:1',...args.slice(1)]),/paragraph/);
  assert.throws(()=>link([...args,'--id','other']),/Usage/);
  assert.throws(()=>link(['../terms.md:3',...args.slice(1)]),/relative path/);
  assert.throws(()=>link([...args.slice(0,-1),'../escape']),/lowercase ID/);
  write('price.mjs',read('price.mjs')+'\nexport function extra(){}');
  assert.throws(()=>link(),/price, extra/);
  assert.throws(()=>link([args[0],'--test','price.test.mjs#wrong','--code','price.mjs#price']),/shows €1/);
  assert.equal(read('terms.md'),before);
  assert.deepEqual(fs.readdirSync(join(root,'.poise/links')),[]);
});

test('a document or directory symlink cannot redirect a write',t=>{
  const {root,read,args,link}=fixture(t);
  fs.symlinkSync('terms.md',join(root,'via.md'));
  initProject([root]);
  assert.throws(()=>link(['via.md:3',...args.slice(1)]),/indirect path/);
  fs.symlinkSync('.poise',join(root,'.github'));
  assert.throws(()=>initProject([root,'--ci']),/ordinary directory/);
  assert.doesNotMatch(read('terms.md'),/<!--p:/);
});

test('adopts an existing marker without writing the document or overwriting another link',t=>{
  const {root,read,write,args,link}=fixture(t);
  initProject([root]);
  const marked=read('terms.md').replace('price.','price. <!--p:existing-->');
  write('terms.md',marked);
  const result=link(args.slice(0,-2));
  assert.equal(result.markerAdded,false);
  assert.equal(result.id,'existing');
  assert.equal(read('terms.md'),marked);
  assert.throws(()=>link(['terms.md:6',...args.slice(1,-1),'existing']),/already in use/);
  assert.equal(read('terms.md'),marked);
});

test('one rule can link multiple symbols and exact Vitest tests in the consuming project',t=>{
  const {root,read,write,link}=fixture(t);
  fs.mkdirSync(join(root,'node_modules'));
  fs.symlinkSync(dirname(resolveDependency('vitest/package.json')),join(root,'node_modules/vitest'),'dir');
  initProject([root]);
  write('price.mjs','export class Price { value=100 }\nexport function fee(){return 2;}');
  write('price.test.mjs',`import {describe,it,expect} from 'vitest';
    import {Price,fee} from './price.mjs';
    describe('rates (v2)',()=>{
      it('shows €1 + fee',()=>expect(new Price().value+fee()).toBe(102));
      it('ignores this unrelated case',()=>expect.fail('not selected'));
    });
    it('sets the fee',()=>expect(fee()).toBe(2));`);
  const args=['terms.md:3','--code','price.mjs#Price','--code','price.mjs#fee',
    '--test','price.test.mjs#shows €1 + fee','--test','price.test.mjs#sets the fee'];
  assert.equal(link(args).codes.length,2);
  assert.equal(link(args).unchanged,true);
  assert.throws(()=>link(args.slice(0,-2)),/already in use/);
  const initial=runChecks([root]);
  assert.equal(initial.runs.length,2);
  assert.equal(initial.passed,true,JSON.stringify(initial.runs));
  write('price.mjs',read('price.mjs').replace('value=100','value=99'));
  const failed=runChecks([root]);
  assert.equal(failed.passed,false);
  assert.deepEqual(failed.runs.filter(r=>!r.passed).map(r=>r.name),['shows €1 + fee']);
  const detail=failed.runs.find(r=>!r.passed).detail;
  assert.match(detail,/Expected/);
  assert.match(detail,/Received/);
  assert.doesNotMatch(detail,/node_modules/);
});

test('rejects duplicate targets and ignores declared classes before making edits',t=>{
  const {root,write,link,args,read}=fixture(t);
  initProject([root]);
  const before=read('terms.md');
  assert.throws(()=>link([...args,'--code','price.mjs#price']),/repeat a target/);
  assert.throws(()=>link([...args,'--test','price.test.mjs']),/repeat a target/);
  write('type.ts','export declare class OnlyTypes {}');
  assert.throws(()=>link(['terms.md:3','--code','type.ts','--test','price.test.mjs']),/Expected one/);
  assert.equal(read('terms.md'),before);
});
