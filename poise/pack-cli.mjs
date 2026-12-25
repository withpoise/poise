// Build the local tarball from an explicit file list in a fresh directory.
// npm bundles the pinned runtime dependencies. The recipient needs only Node.
import fs from 'node:fs';
import {execFileSync} from 'node:child_process';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
import {fileURLToPath} from 'node:url';
import {validateNative,copyPackageFile,archiveName} from './package-files.mjs';
import {digest,verifier} from './stele-bridge.mjs';

const root=fileURLToPath(new URL('.',import.meta.url));
const pkg=JSON.parse(fs.readFileSync(join(root,'package.json'),'utf8'));
const out=join(root,'dist'),stage=fs.mkdtempSync(join(tmpdir(),'poise-pack-'));
const lock=join(root,'package-lock.json');
// The workspace stays private. Only the allowlisted archive is distributable.
const {name,version,type,description,engines,bin,dependencies,license,repository,homepage,bugs}=pkg;
if(!pkg.private || !/^1[.]0[.]0-next[.](0|[1-9][0-9]*)$/.test(version))
  throw Error('Expected a private workspace with a Poise v1 preview version.');
const manifest={name,version,type,description,engines,bin,dependencies,license,repository,homepage,bugs,
  files:pkg.files,
  publishConfig:{access:'public',tag:'next',registry:'https://registry.npmjs.org/'},
  bundleDependencies:Object.keys(dependencies)};
const npm=(...args)=>execFileSync('npm',[...args,'--ignore-scripts','--no-fund','--no-audit',
  ...(process.argv.includes('--offline')?['--offline']:[])],{cwd:stage,encoding:'utf8',stdio:['ignore','pipe','inherit']});
try{
  fs.writeFileSync(join(stage,'package.json'),JSON.stringify(manifest,null,2)+'\n');
  if(!process.argv.includes('--reuse-native'))await import('./build-native.mjs');
  if(!verifier().bundled)throw Error('Missing native build.');
  fs.mkdirSync(out,{recursive:true});
  fs.copyFileSync(lock,join(stage,'package-lock.json'));
  npm('ci','--omit=dev');
  for(const name of pkg.files)copyPackageFile(root,stage,name);
  fs.chmodSync(join(stage,bin.poise),0o755);
  copyPackageFile(root,stage,'CLI.md','README.md');
  copyPackageFile(join(root,'..'),stage,'LICENSE');
  const pin=JSON.parse(fs.readFileSync(join(root,'../internal/stele/review-ui.pin.json'),'utf8'));
  validateNative(join(stage,'native'),version,pin.manifest.buildRevision);
  npm('pack','--pack-destination',out);
  const file=archiveName(pkg);
  const checksum=digest(join(out,file))+'  '+file+'\n';
  fs.writeFileSync(join(out,file+'.sha256'),checksum);
  console.log(join(out,file)+'\n'+checksum);
}finally{fs.rmSync(stage,{recursive:true,force:true});}
