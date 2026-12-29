import {execFileSync} from 'node:child_process';
import {createHash} from 'node:crypto';
import fs from 'node:fs';
import {join} from 'node:path';
import {fileURLToPath} from 'node:url';

const here=fileURLToPath(new URL('.',import.meta.url));
const dir=join(here,'.local');
const binary=join(dir,'poise-verifier');
const {version}=JSON.parse(fs.readFileSync(join(here,'package.json')));
const platform=process.platform+'-'+process.arch;
const manifestPath=join(here,'native','manifest.json');
export const digest=path=>createHash('sha256').update(fs.readFileSync(path)).digest('hex');

export function verifier(){
  let path=binary;
  let checkPath;
  const bundled=fs.existsSync(manifestPath);
  if(bundled){
    const manifest=JSON.parse(fs.readFileSync(manifestPath,'utf8'));
    if(manifest.version!==version)throw Error('Verifier version mismatch. Reinstall Poise.');
    if(!manifest.targets[platform])throw Error('Unsupported verifier platform '+platform+'. Use macOS or Linux on arm64 or x64.');
    path=join(here,'native',platform);
    if(!fs.existsSync(path)||digest(path)!==manifest.targets[platform])
      throw Error('Missing or damaged Poise verifier for '+platform+'. Reinstall Poise.');
    // npm may strip executable permissions from files outside package.bin.
    if(!(fs.statSync(path).mode & 0o111))fs.chmodSync(path,0o755);
    checkPath=join(here,'native','engine-'+platform);
    if(!fs.existsSync(checkPath)||digest(checkPath)!==manifest.engines?.[platform])
      throw Error('Missing or damaged Poise check engine. Reinstall Poise.');
    if(!(fs.statSync(checkPath).mode & 0o111))fs.chmodSync(checkPath,0o755);
  }else if(!fs.existsSync(join(here,'bridge/main.go.txt'))||!fs.existsSync(binary)){
    throw Error('No matching verifier. Reinstall the complete Poise package or build the development verifier.');
  }
  const actual=execFileSync(path,['--version'],{encoding:'utf8',timeout:5000}).trim();
  if(actual!==version)throw Error('Verifier version mismatch. Expected '+version+', found '+actual+'.');
  return {path,version,platform,bundled,checkPath};
}
