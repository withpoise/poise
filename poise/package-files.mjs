// Package only individually named files. Build directories can contain old
// outputs and local receipts that should never travel with a CLI installation.
import fs from 'node:fs';
import {dirname,join,resolve} from 'node:path';
import {digest} from './stele-bridge.mjs';

// npm strips the scope's @ and replaces the slash in tarball names.
export const archiveName=({name,version})=>name.replace(/^@/,'').replace('/','-')+'-'+version+'.tgz';

export const targets=['darwin-arm64','linux-x64','linux-arm64','darwin-x64'];

export function validateNative(dir,version,privateRevision){
  const manifest=JSON.parse(fs.readFileSync(join(dir,'manifest.json'),'utf8'));
  if(manifest.version!==version || Object.keys(manifest.targets).length!==targets.length ||
     Object.keys(manifest.engines??{}).length!==targets.length)
    throw Error('Unexpected native manifest. Rebuild all targets.');
  for(const target of targets)for(const [prefix,sums] of [['',manifest.targets],['engine-',manifest.engines]]){
    const file=join(dir,prefix+target);
    if(!fs.existsSync(file)||digest(file)!==sums[target])
      throw Error('Missing or damaged native binary for '+prefix+target);
    // Defense in depth for the renderer revision pinned in this checkout.
    // The primary protection is building the bridge without the reviewui tag.
    if(!privateRevision || fs.readFileSync(file).includes(privateRevision))
      throw Error('Cannot exclude the pinned review UI from '+target);
  }
}

export function copyPackageFile(root,stage,name,destination=name){
  const source=join(root,name);
  if(!name || name.split('/').some(part=>['.','..',''].includes(part)) ||
      fs.realpathSync(source)!==resolve(root,name) || !fs.lstatSync(source).isFile())
    throw Error('Expected a regular package file: '+name);
  const target=join(stage,destination);
  fs.mkdirSync(dirname(target),{recursive:true});
  fs.copyFileSync(source,target,fs.constants.COPYFILE_EXCL);
}
