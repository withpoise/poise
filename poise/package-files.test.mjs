import fs from 'node:fs';
import {join} from 'node:path';
import {tmpdir} from 'node:os';
import test from 'node:test';
import assert from 'node:assert/strict';
import {validateNative,targets,copyPackageFile} from './package-files.mjs';
import {digest} from './stele-bridge.mjs';

function fixture(t){
  const dir=fs.realpathSync(fs.mkdtempSync(join(tmpdir(),'poise-package-')));
  t.after(()=>fs.rmSync(dir,{recursive:true,force:true}));
  return dir;
}

test('packaging checks every verifier and blocks a pinned private renderer even with matching digests',t=>{
  const dir=fixture(t),privateRevision='synthetic-renderer-build';
  const file=join(dir,targets.at(-1));
  for(const target of targets)for(const prefix of ['','engine-'])fs.writeFileSync(join(dir,prefix+target),'clean');
  const seal=()=>fs.writeFileSync(join(dir,'manifest.json'),JSON.stringify({
    version:'next',targets:Object.fromEntries(targets.map(name=>[name,digest(join(dir,name))])),
    engines:Object.fromEntries(targets.map(name=>[name,digest(join(dir,'engine-'+name))]))
  }));
  seal();
  validateNative(dir,'next',privateRevision);
  const engine=join(dir,'engine-'+targets[0]);
  fs.writeFileSync(engine,'wrong');
  assert.throws(()=>validateNative(dir,'next',privateRevision),/damaged/);
  fs.writeFileSync(engine,'clean');
  fs.writeFileSync(file,'app '+privateRevision);
  assert.throws(()=>validateNative(dir,'next',privateRevision),/damaged/);
  seal();
  assert.throws(()=>validateNative(dir,'next',privateRevision),/review UI/);
});

test('packaging refuses directory copies and redirected inputs',t=>{
  const dir=fixture(t),stage=join(dir,'out');
  fs.mkdirSync(join(dir,'example'));
  fs.writeFileSync(join(dir,'example','demo.md'),'demo');
  fs.writeFileSync(join(dir,'example','unlisted.txt'),'local only');
  fs.symlinkSync('example',join(dir,'redirect'));
  assert.throws(()=>copyPackageFile(dir,stage,'example'),/regular package file/);
  assert.throws(()=>copyPackageFile(dir,stage,'redirect/demo.md'),/regular package file/);
  copyPackageFile(dir,stage,'example/demo.md');
  assert.deepEqual(fs.readdirSync(join(stage,'example')),['demo.md']);
});
