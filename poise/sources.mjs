// Minimal immutable Git reader and local directory reader for the format study.
import { execFileSync } from 'node:child_process';
import { readFileSync, readdirSync, realpathSync, lstatSync } from 'node:fs';
import {sha} from './passages.mjs';
import { join, relative } from 'node:path';
const ignored=new Set(['node_modules','.git','.poise','.local','dist','build','.vitest','coverage','.next','vendor']);

export function directory(root) {
  root = realpathSync(root);
  function safe(path) {
    const file = realpathSync(join(root,path));
    if (relative(root,file) !== path) throw Error('unresolved or indirect path '+path);
    return file;
  }
  return {
    coverageFiles(roots){
      const files=new Map();
      function walk(dir){
        for(const entry of readdirSync(safe(dir),{withFileTypes:true})){
          if(ignored.has(entry.name))continue;
          const path=dir+'/'+entry.name;
          if(entry.isDirectory())walk(path);
          else if(entry.isFile()&&!entry.name.includes('\\'))files.set(path,sha(readFileSync(safe(path))));
          else throw Error('Expected regular coverage source '+path);
        }
      }
      for(const path of roots){
        let dir='';
        for(const part of path.split('/')){
          dir=join(dir,part);
          if(ignored.has(part)||!lstatSync(join(root,dir)).isDirectory())throw Error('Invalid coverage directory '+dir);
        }
        walk(path);
      }
      return Object.fromEntries([...files.keys()].sort().map(p=>[p,files.get(p)]));
    },
    codePaths() {
      const paths=[];
      function walk(dir) {
        for(const entry of readdirSync(join(root,dir),{withFileTypes:true})) {
          if (ignored.has(entry.name)) continue;
          const path=join(dir,entry.name);
          if (entry.isDirectory()) walk(path);
          else if (entry.isFile()) paths.push(path);
        }
      }
      walk('');
      return paths;
    },
    read: path => readFileSync(safe(path),'utf8'),
    list: dir => readdirSync(safe(dir))
  };
}

export function gitTree(root, ref) {
  const git = (...args) => execFileSync('git',args,{
    cwd:root, encoding:'utf8', stdio:['ignore','pipe','pipe'], maxBuffer:64*1024*1024
  });
  const commit = git('rev-parse','--verify','--end-of-options',ref+'^{commit}').trim();
  const entries = new Map();
  for (const row of git('ls-tree','-rz',commit,'--','.').split('\0')) {
    if (!row) continue;
    const i = row.indexOf('\t');
    const [mode,type,oid] = row.slice(0,i).split(' ');
    if (type === 'blob' && mode.startsWith('100')) entries.set(row.slice(i+1),oid);
  }
  return {
    commit,
    coverageFiles(roots){
      const paths=[...entries.keys()].filter(p=>roots.some(r=>p.startsWith(r+'/'))&&
        !p.split('/').some(part=>ignored.has(part))).sort();
      return Object.fromEntries(paths.map(p=>[p,sha(execFileSync('git',['cat-file','blob',entries.get(p)],
        {cwd:root,maxBuffer:64*1024*1024}))]));
    },
    codePaths:()=>[...entries.keys()].filter(p=>!p.split('/').some(part=>ignored.has(part))),
    read(path) {
      if (!entries.has(path)) throw Error('missing regular file at base: '+path);
      return git('cat-file','blob',entries.get(path));
    },
    list(dir) {
      const prefix=dir+'/';
      return [...new Set([...entries.keys()].filter(p=>p.startsWith(prefix))
        .map(p=>p.slice(prefix.length).split('/')[0]))];
    }
  };
}
