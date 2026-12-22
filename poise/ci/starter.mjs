// Build a standalone consumer project from the packed CLI. Only files a
// developer would check in travel with it. Never bundle a local test result.
import fs from 'node:fs';
import {join,resolve,basename} from 'node:path';
import {tmpdir} from 'node:os';
import {execFileSync} from 'node:child_process';
import {archiveName} from '../package-files.mjs';
import {digest} from '../stele-bridge.mjs';
import pkg from '../package.json' with {type:'json'};

const dist=resolve(import.meta.dirname,'../dist');
const archive=join(dist,archiveName(pkg));
const name='poise-hotel-'+pkg.version;
const stage=fs.mkdtempSync(join(tmpdir(),'poise-starter-'));
const project=join(stage,'poise-hotel');
const output=join(dist,name+'.zip');

try{
  fs.mkdirSync(join(project,'vendor'),{recursive:true});
  const file='vendor/'+basename(archive);
  fs.copyFileSync(archive,join(project,file));
  const manifest={
    name:'poise-hotel',private:true,version:'1.0.0',engines:{node:'>=24'},
    scripts:{test:'poise check --save',rule:'poise show --rule a7f3 --last',poise:'poise'},
    devDependencies:{[pkg.name]:'file:'+file}
  };
  fs.writeFileSync(join(project,'package.json'),JSON.stringify(manifest,null,2)+'\n');
  fs.writeFileSync(join(project,'.gitignore'),'node_modules/\n.poise/.local/\n');
  const run=(cmd,...args)=>execFileSync(cmd,args,{cwd:project,stdio:'inherit',timeout:90000,
    env:{...process.env,npm_config_cache:join(stage,'cache'),npm_config_offline:'true',
      NODE_PATH:undefined,NODE_TEST_CONTEXT:undefined}});
  run('npm','install','--include=dev','--ignore-scripts','--no-fund','--no-audit');
  const cli='./node_modules/.bin/poise';
  run(cli,'init','--example','anchors');
  run(cli,'init','--ci');
  fs.copyFileSync(join(import.meta.dirname,'START-HERE.md'),join(project,'README.md'));
  const files=['README.md','package.json','package-lock.json','.gitignore',file,
    '.github/workflows/poise.yml','.poise/config.json','.poise/links/hotel.json',
    'docs/adr-001.md','docs/background.md','docs/policy.md','src/hotel.mts','tests/hotel.test.mts'];
  for(const entry of files)if(!fs.lstatSync(join(project,entry)).isFile())throw Error('Missing '+entry);
  const zip=join(stage,name+'.zip');
  execFileSync('zip',['-q','-X','-0',zip,...files.map(f=>'poise-hotel/'+f)],{cwd:stage});
  fs.copyFileSync(zip,output);
  fs.writeFileSync(output+'.sha256',digest(output)+'  '+basename(output)+'\n');
  console.log(output);
}finally{
  fs.rmSync(stage,{recursive:true,force:true});
}
