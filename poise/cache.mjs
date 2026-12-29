import fs from 'node:fs';
import {join} from 'node:path';
function ensure(condition,message){if(!condition)throw Error(message);}
// Reject intermediate symlinks before creating anything below an existing directory.
export function folder(root,path,create=false){
  let dir=root;
  for(const part of path.split('/')){
    dir=join(dir,part);
    const stat=fs.lstatSync(dir,{throwIfNoEntry:false});
    if(stat)ensure(stat.isDirectory(),path+' must be an ordinary directory.');
    else if(create)fs.mkdirSync(dir);
  }
  return dir;
}
export function localCache(root){
  const dir=folder(root,'.poise/.local',true);
  const ignore=join(dir,'.gitignore');
  if(!fs.existsSync(ignore))fs.writeFileSync(ignore,'*\n',{flag:'wx'});
  ensure(fs.lstatSync(ignore).isFile() && fs.readFileSync(ignore,'utf8').trim()==='*',
    'Cannot save results. The local Poise cache must be ignored by Git.');
  return dir;
}
