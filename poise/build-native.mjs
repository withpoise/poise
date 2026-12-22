import {targets as platforms} from './package-files.mjs';
import {buildBridge,digest} from './stele-bridge.mjs';
import fs from 'node:fs';
import {fileURLToPath} from 'node:url';
import {join} from 'node:path';

const out=fileURLToPath(new URL('./native',import.meta.url));
const {version}=JSON.parse(fs.readFileSync(new URL('./package.json',import.meta.url)));
const targets={};
fs.mkdirSync(out,{recursive:true});
for(const target of platforms){
  const output=join(out,target);
  console.error('Building Poise '+version+' for '+target);
  buildBridge({target,output});
  targets[target]=digest(output);
}
fs.writeFileSync(join(out,'manifest.json'),JSON.stringify({version,targets},null,2)+'\n');
