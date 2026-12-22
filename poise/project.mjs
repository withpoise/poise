import fs from 'node:fs';
import {randomBytes,randomUUID} from 'node:crypto';
import {join,resolve} from 'node:path';
import {directory} from './sources.mjs';
import {inspectSources,readDeclarations} from './inspect.mjs';
import {indexDocument,sha} from './passages.mjs';
import {codePath,parseTargets} from './targets.mjs';

export const linkUsage='poise link FILE.md:LINE --code FILE[#EXPORT] --test "FILE[#TEST TITLE]" [--id ID] [--dry-run]';
const unique=prefix=>prefix+'_'+randomBytes(6).toString('hex');
function ensure(ok,message){if(!ok)throw Error(message);}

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
// Keep evidence out of the committed link files. Invalidate the previous result
// before running, so an interrupted check cannot leave a green result behind.
export const lastRun='.poise/.local/last-check.json';
export function beginRun(path){
  const root=fs.realpathSync(path);
  const config=join(folder(root,'.poise'),'config.json');
  ensure(fs.lstatSync(config,{throwIfNoEntry:false})?.isFile(),'Run poise init first.');
  const dir=folder(root,'.poise/.local',true);
  const ignore=join(dir,'.gitignore');
  if(!fs.existsSync(ignore))fs.writeFileSync(ignore,'*\n',{flag:'wx'});
  ensure(directory(root).read('.poise/.local/.gitignore').trim()==='*',
    'Cannot save results. The local Poise cache must be ignored by Git.');
  const write=data=>{
    const temp=join(folder(root,'.poise/.local'),unique('check'));
    fs.writeFileSync(temp,JSON.stringify(data)+'\n',{mode:0o600,flag:'wx'});
    try{fs.renameSync(temp,join(root,lastRun));}
    finally{fs.rmSync(temp,{force:true});}
  };
  const id=unique('run');
  write({id,incomplete:true});
  return ({runs,snapshots,clips,passed})=>{
    const current=JSON.parse(directory(root).read(lastRun));
    ensure(current.id===id,'Another saved check replaced this run. Retry poise check --save.');
    write({id,runs,snapshots,clips,passed});
  };
}

export function initProject(args){
  const ci=args.includes('--ci');
  const paths=args.filter(x=>x!=='--ci');
  ensure(paths.length<=1 && !paths[0]?.startsWith('-') && paths.length+Number(ci)===args.length,
    'Usage: poise init [PATH] [--ci]');
  const requested=resolve(paths[0]??'.');
  fs.mkdirSync(requested,{recursive:true});
  const root=fs.realpathSync(requested);
  const config=join(folder(root,'.poise'),'config.json');
  const workflow='.github/workflows/poise.yml';
  const existing=fs.lstatSync(config,{throwIfNoEntry:false});
  let repo;
  if(existing)repo=readDeclarations(directory(root)).config.repo;
  else{
    ensure(!fs.existsSync(join(root,'.poise'))||fs.readdirSync(join(root,'.poise')).length===0,
      'Found .poise without config.json. Restore the original configuration first.');
    repo='repo_'+randomUUID();
  }
  const created=[];
  function writeNew(path,body){
    const file=join(root,path);
    fs.writeFileSync(file,body,{flag:'wx'});
    created.push(path);
  }
  if(ci){
    folder(root,'.github/workflows');
    const data=fs.readFileSync(new URL('./ci/poise.yml',import.meta.url),'utf8');
    const file=join(root,workflow);
    if(fs.lstatSync(file,{throwIfNoEntry:false})){
      ensure(directory(root).read(workflow)===data,'Refusing to overwrite '+workflow);
    }else{
      folder(root,'.github/workflows',true);
      writeNew(workflow,data);
    }
  }
  if(!existing){
    folder(root,'.poise',true);
    writeNew('.poise/config.json',JSON.stringify({format:1,repo},null,2)+'\n');
  }
  folder(root,'.poise/links',true);
  return {root,repo,created,ci};
}

function projectPath(input){
  const path=input.replace(/^\.\//,'');
  ensure(path && !path.includes('\\') && !/[\x00-\x1f]/.test(path) &&
    path.split('/').every(part=>part&&!['.','..','.git','.poise','node_modules'].includes(part.toLowerCase())),
    'Choose a relative path inside the project.');
  return path;
}
function target(source,spec,kind){
  const [file,...rest]=spec.split('#'),path=projectPath(file);
  const name=rest.join('#');
  ensure(codePath(path),'Expected a JavaScript or TypeScript file, got '+path);
  const items=parseTargets(path,source.read(path)).filter(t=>t.kind===kind && t.runner!=='playwright');
  const hits=items.filter(t=>!name||t.name===name);
  const label=kind==='symbol'?'exported function or class':'test';
  ensure(hits.length===1,'Expected one '+label+' in '+path+(name?' named '+name:'')+'. '+
    (items.length?'Choose one with # followed by its exact name. Found '+items.map(t=>t.name).join(', ')+'.':
      'Use '+(kind==='symbol'?'an exported function or class declaration.':'a named test imported from node:test or vitest.')));
  return hits[0];
}

export function linkRule(args,root=process.cwd()){
  root=fs.realpathSync(root);
  const [ref,...flags]=args,options={},codeArgs=[],testArgs=[];
  const match=/^(.+):([1-9]\d*)$/.exec(ref??'');
  ensure(match,'Usage: '+linkUsage);
  for(let i=0;i<flags.length;i++){
    const flag=flags[i];
    ensure(['--code','--test','--id','--dry-run'].includes(flag)&&!Object.hasOwn(options,flag),'Usage: '+linkUsage);
    const value=flag==='--dry-run'?true:flags[++i];
    ensure(value && (value===true||!value.startsWith('--')),'Usage: '+linkUsage);
    if(flag==='--code')codeArgs.push(value);
    else if(flag==='--test')testArgs.push(value);
    else options[flag]=value;
  }
  ensure(codeArgs.length&&testArgs.length,'Usage: '+linkUsage);
  const path=projectPath(match[1]),line=Number(match[2]);
  ensure(/\.md(x|own)?$/i.test(path)||/\.markdown$/i.test(path),'Choose a Markdown document.');
  const source=directory(root);
  ensure(fs.existsSync(join(root,'.poise/config.json')),'Run poise init in this project first.');
  const {entities,groups}=readDeclarations(source);
  const original=source.read(path);
  const blocks=[...indexDocument(original).passages.values()].flat();
  const block=blocks.find(b=>line>=b.line&&line<b.line+b.text.split('\n').length);
  ensure(block,'Choose a line inside a prose paragraph, outside headings and code fences.');
  const paragraphs=original.split('\n');
  const end=block.line+block.text.split('\n').length-2;
  ensure(!/^ {4}|^\t/.test(paragraphs[block.line-1]),'Choose a prose paragraph outside indented code.');
  const marker=/\s+<!--p:([a-z][a-z0-9_-]*)-->$/.exec(block.text);
  const text=marker?block.text.slice(0,marker.index):block.text;
  ensure(text.trim()&&!text.includes('<!--p:'),'Expected one nonempty rule per paragraph.');
  const id=options['--id']??marker?.[1]??unique('r');
  ensure(/^[a-z][a-z0-9_-]{0,62}$/.test(id),'Use a lowercase ID starting with a letter, up to 63 letters, digits, hyphens or underscores.');
  ensure(!marker||marker[1]===id,'This paragraph already has ID '+marker?.[1]+'.');
  const codes=codeArgs.map(arg=>target(source,arg,'symbol'));
  const tests=testArgs.map(arg=>target(source,arg,'test'));
  const spec=t=>t.path+'#'+t.name;
  for(const rows of [codes,tests])ensure(new Set(rows.map(spec)).size===rows.length,'Do not repeat a target.');
  const result={id,path,line:block.line,code:spec(codes[0]),test:spec(tests[0]),dryRun:!!options['--dry-run'],
    codes:codes.map(spec),tests:tests.map(spec)};
  if(entities.has(id)){
    const boundCode=groups.flatMap(g=>g.implements??[]).filter(e=>e.rule===id).map(e=>entities.get(e.symbol));
    const boundTests=groups.flatMap(g=>g.checks??[]).filter(c=>c.rule===id).map(c=>c.test);
    const same=marker && boundCode.length===codes.length && boundTests.length===tests.length &&
      codes.every(code=>boundCode.some(t=>t?.path===code.path&&t.export===code.name)) &&
      tests.every(test=>boundTests.some(t=>t.path===test.path&&t.name===test.name&&t.runner===test.runner&&
        JSON.stringify(t.suite??[])===JSON.stringify(test.suite)));
    ensure(same,'ID '+id+' is already in use. Existing links were left unchanged.');
    const graph=inspectSources([source]);
    ensure(graph.rules.some(r=>r.key.endsWith('/'+id)&&r.inline&&r.source===path),'This marker is outside its registered document.');
    return {...result,unchanged:true};
  }
  const known=[...entities.values()].some(e=>e.kind==='documents'&&e.path===path);
  const symbols=codes.map(code=>({id:unique('fn'),path:code.path,export:code.name}));
  const data={
    ...(!known?{documents:[{id:unique('doc'),path}]}:{}),
    rules:[{id,name:block.section.headings.at(-1)||id,anchor:{inline:true,paragraph:sha(text)}}],
    symbols,
    implements:symbols.map(symbol=>({rule:id,symbol:symbol.id})),
    checks:tests.map(test=>({id:unique('test'),rule:id,required:true,
      test:{runner:test.runner,path:test.path,name:test.name,...(test.suite.length?{suite:test.suite}:{})}}))
  };
  if(!marker)paragraphs[end]=paragraphs[end].replace(/[ \t]*\r?$/,tail=>' <!--p:'+id+'-->'+tail);
  const edited=paragraphs.join('\n');
  const filename=id+'.json',links='.poise/links',sidecar=links+'/'+filename;
  const contents=JSON.stringify(data,null,2)+'\n';
  const linkDir=folder(root,links);
  ensure(!fs.lstatSync(join(root,sidecar),{throwIfNoEntry:false}),'Refusing to overwrite '+sidecar);
  // Validate the entire prospective graph without writing or executing the project.
  inspectSources([{
    read:p=>p===sidecar?contents:p===path?edited:source.read(p),
    list:p=>p==='.poise'?[...new Set([...source.list(p),'links'])]:p===links?
      [...(fs.existsSync(linkDir)?source.list(p):[]),filename]:source.list(p)
  }]);
  result.sidecar=sidecar;
  result.markerAdded=!marker;
  if(result.dryRun)return result;
  folder(root,links,true);
  const file=join(root,path),tmp=file+'.poise-'+randomUUID();
  const stat=fs.statSync(file);
  ensure(stat.isFile()&&stat.nlink===1,'Choose a regular file without hard links.');
  if(!marker)fs.writeFileSync(tmp,edited,{flag:'wx',mode:stat.mode});
  try{
    ensure(source.read(path)===original,'Document changed during linking. Try again.');
    fs.writeFileSync(join(root,sidecar),contents,{flag:'wx'});
    if(!marker){
      try{fs.renameSync(tmp,file);}
      catch(error){fs.unlinkSync(join(root,sidecar));throw error;}
    }
  }finally{if(!marker)fs.rmSync(tmp,{force:true});}
  return result;
}
