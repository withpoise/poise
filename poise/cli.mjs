#!/usr/bin/env node
// npm installs this launcher. Command parsing, output and exit codes belong to Go.
import {fileURLToPath} from 'node:url';
import {verifier} from './install.mjs';
try {
  const {checkPath,path,version,platform,bundled}=verifier();
  if(!checkPath)throw Error('Build the native Poise engine with npm run build.');
  const config={path,version,platform,bundled,node:process.version,exe:process.execPath,
    home:fileURLToPath(new URL('.',import.meta.url))};
  process.execve(checkPath,[checkPath,'--package',JSON.stringify(config),...process.argv.slice(2)],process.env);
}catch(error){
  console.error(process.argv.includes('--json')?JSON.stringify({error:error.message}):'Poise · '+error.message);
  process.exitCode=2;
}
