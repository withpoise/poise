// Exercise the exact zip an invited developer receives, outside the source tree.
import assert from 'node:assert/strict';
import {spawnSync,execFileSync} from 'node:child_process';
import fs from 'node:fs';
import {join,resolve} from 'node:path';
import {tmpdir} from 'node:os';
import pkg from '../package.json' with {type:'json'};

const archive=resolve(import.meta.dirname,'../dist/poise-hotel-'+pkg.version+'.zip');
const temp=fs.mkdtempSync(join(tmpdir(),'poise trial '));
const cwd=join(temp,'poise-hotel');
const run=(status,...args)=>{
  const p=spawnSync('npm',args,{cwd,encoding:'utf8',timeout:90000,env:{
    ...process.env,NODE_PATH:undefined,NODE_TEST_CONTEXT:undefined,
    npm_config_offline:'true',npm_config_cache:join(temp,'empty-cache'),
    npm_config_audit:'false',npm_config_fund:'false'}});
  assert.equal(p.status,status,[p.error,p.stdout,p.stderr].join('\n'));
  return p.stdout;
};
try{
  execFileSync('unzip',['-q',archive,'-d',temp]);
  for(const entry of ['node_modules','.poise/.local','.git','.npmrc'])
    assert.ok(!fs.existsSync(join(cwd,entry)));
  assert.ok(fs.existsSync(join(cwd,'.github/workflows/poise.yml')));
  run(0,'ci','--offline','--include=dev','--ignore-scripts');
  assert.match(run(0,'test'),/1\/1 checks passed/);
  assert.match(run(0,'run','rule'),/trip organiser covers it[\s\S]*Test · passed/);
  const code=join(cwd,'src/hotel.mts');
  const source=fs.readFileSync(code,'utf8');
  fs.writeFileSync(code,source.replace('guest === organiser','guest === payer'));
  assert.match(run(1,'test'),/0\/1 checks passed/);
  assert.match(run(0,'run','rule'),/Test failure · Expected Leo.*Maya owes €3.34.*Leo owes €3.33/);
  fs.writeFileSync(code,source);
  assert.match(run(0,'run','rule'),/Results and recordings hidden/);
  assert.match(run(0,'test'),/1\/1 checks passed/);
  assert.match(run(0,'run','rule'),/Saved project check · passed/);
  const doc=join(cwd,'docs/adr-001.md');
  const text=fs.readFileSync(doc,'utf8');
  fs.writeFileSync(doc,text.replace('trip organiser','payer'));
  assert.match(run(1,'test'),/1\/1 checks passed[\s\S]*Review required/);
  assert.match(run(0,'run','rule'),/Saved project check · blocked[\s\S]*Review required[\s\S]*Test · passed/);
  fs.writeFileSync(doc,text);
  run(0,'run','poise','--','init','--example','journeys','trips');
  assert.match(run(0,'run','poise','--','check','trips'),/2\/2 journeys passed/);
  console.log('Offline starter passed on',process.platform,process.arch,pkg.version);
}finally{
  fs.rmSync(temp,{recursive:true,force:true});
}
