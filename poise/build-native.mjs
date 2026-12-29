import {targets as platforms} from './package-files.mjs';
import {buildBridge,digest} from './stele-bridge.mjs';
import fs from 'node:fs';
import {fileURLToPath} from 'node:url';
import {join} from 'node:path';
import {execFileSync} from 'node:child_process';

const out=fileURLToPath(new URL('./native',import.meta.url));
const {version}=JSON.parse(fs.readFileSync(new URL('./package.json',import.meta.url)));
const targets={},engines={};
fs.mkdirSync(out,{recursive:true});
for(const target of platforms){
  const output=join(out,target);
  console.error('Building Poise '+version+' for '+target);
  buildBridge({target,output});
  targets[target]=digest(output);
  const [os,arch]=target.split('-');
  const engine=join(out,'engine-'+target);
  execFileSync('go',['build','-trimpath','-buildvcs=false','-ldflags=-s -w -X main.version='+version,'-o',engine,'./cmd/poise'],{
    cwd:join(out,'../..'),stdio:'inherit',env:{...process.env,MISE_GO_VERSION:'1.24.13',CGO_ENABLED:'0',
      GOOS:os,GOARCH:arch==='x64'?'amd64':arch}});
  engines[target]=digest(engine);
}
fs.writeFileSync(join(out,'manifest.json'),JSON.stringify({version,targets,engines},null,2)+'\n');
