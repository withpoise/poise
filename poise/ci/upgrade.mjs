// Usage: node ci/upgrade.mjs candidate.tgz [npm-next.0.tgz github-next.1.tgz]
import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {createHash} from 'node:crypto';
import fs from 'node:fs';
import {tmpdir} from 'node:os';
import {join,resolve} from 'node:path';
import pkg from '../package.json' with {type:'json'};

const sources=[
  ['1.0.0-next.0','https://registry.npmjs.org/@withpoise/cli/-/cli-1.0.0-next.0.tgz',
    '4103b92a3028dbfca4ff7b140d0088ba04e196b9180905b8fd0289999c302a3e'],
  ['1.0.0-next.1','https://github.com/withpoise/poise/releases/download/v1.0.0-next.1/withpoise-cli-1.0.0-next.1.tgz',
    '03e3ff6a36ad9d97c7cfd2d5985ea7d2d271ba43342d4c84e726f04f9b6724b6']
];
const [candidate,...local]=process.argv.slice(2).map(p=>resolve(p));
assert.ok(candidate && (!local.length || local.length===sources.length));
const root=fs.mkdtempSync(join(tmpdir(),'poise-upgrade-'));
function upgrade([version,url,sha],index){
  const cwd=join(root,version);
  fs.mkdirSync(cwd);
  const archive=local[index]??join(root,version+'.tgz');
  if(!local.length)execFileSync('curl',['--fail','--silent','--show-error','--location',
    '--proto','=https','--retry','2','--max-time','90','--output',archive,url]);
  assert.equal(createHash('sha256').update(fs.readFileSync(archive)).digest('hex'),sha,version);
  const env={...process.env,NODE_PATH:undefined,NODE_TEST_CONTEXT:undefined,
    npm_config_cache:join(root,'cache-'+version),npm_config_offline:'true'};
  const run=(cmd,...args)=>execFileSync(cmd,args,{cwd,env,timeout:90000,encoding:'utf8'});
  const cli=(...args)=>run('./node_modules/.bin/poise',...args);
  const json=(...args)=>JSON.parse(cli(...args,'--json'));
  const install=(file,expected)=>{
    run('npm','install','--save-dev','--ignore-scripts','--no-fund','--no-audit',file);
    assert.equal(json('doctor').version,expected);
  };
  fs.writeFileSync(join(cwd,'package.json'),'{"name":"upgrade-trial","private":true}');
  install(archive,version);
  json('init','--example','journeys');
  const before=json('check','--save');
  assert.ok(before.passed);
  const definitions=()=>Object.fromEntries(['docs','.poise'].flatMap(dir=>
    fs.readdirSync(join(cwd,dir),{recursive:true}).map(name=>join(dir,name))
      .filter(name=>!name.startsWith('.poise/.local')&&fs.statSync(join(cwd,name)).isFile())
      .map(name=>[name,fs.readFileSync(join(cwd,name),'utf8')])));
  const original=definitions();
  install(candidate,pkg.version);
  assert.equal(json('show','--rule','rounding','--last').overall,true);
  const preview=['check','--affected','--dry-run'];
  const keys=before.runs.map(r=>r.key).sort();
  assert.equal(keys.length,4);
  const plan=json(...preview).selection;
  assert.deepEqual(plan.run.sort(),keys);
  assert.deepEqual(plan.reuse,[]);
  assert.match(cli(...preview),/poise check --full --save/);
  const fresh=json('check','--full','--save');
  assert.equal(fresh.passed,true);
  assert.deepEqual(fresh.runs.map(r=>r.key).sort(),keys);
  const after=json(...preview).selection;
  assert.deepEqual(after.run,[]);
  assert.deepEqual(after.reuse.sort(),keys);
  assert.deepEqual(definitions(),original);
  console.log(version,'→',pkg.version,'· links unchanged · 4 refreshed · 4 reusable');
}
try{ sources.forEach(upgrade); }
finally{ fs.rmSync(root,{recursive:true,force:true}); }
