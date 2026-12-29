import fs from 'node:fs';
import resultSchema from './schema/adapter-result.schema.json' with {type:'json'};
import {join} from 'node:path';
import {randomUUID} from 'node:crypto';
import {directory} from './sources.mjs';
import {inspectSources,readDeclarations} from './inspect.mjs';
import {folder} from './project.mjs';

const configPath='.poise/config.json';
const builtins=['node','vitest','playwright'];
const presets=['cypress','xcuitest'];
const adapterHelp=`poise adapter guide [android|e2e|cypress|xcuitest] [--json]
poise adapter list
poise adapter add cypress
poise adapter add xcuitest --scheme NAME --destination "platform=iOS Simulator,name=DEVICE"
poise adapter create NAME
poise adapter add NAME --from FILE.mjs
Optional flags: --input FILE, --coverage-root DIR, --option KEY=VALUE (repeatable), --dry-run, --json`;
const journeyHelp='poise journey add ID --runner NAME --test "FILE#TEST" [--suite NAME] [--name TITLE] [--rule ID] [--observation NAME] [--dry-run]';
const format=value=>JSON.stringify(value,null,2)+'\n';
function ensure(condition,message){if(!condition)throw Error(message);}
function identifier(name){
  ensure(/^[a-z][a-z0-9_-]*$/.test(name??'')&&!['constructor','prototype'].includes(name),'Use a lowercase ID starting with a letter.');
}
function options(args,allowed,usage){
  const flags=Object.create(null);
  for(let i=0;i<args.length;i++){
    const flag=args[i];
    ensure(allowed.includes(flag)||flag==='--dry-run',usage);
    const value=flag==='--dry-run'?true:args[++i];
    ensure(value===true||value?.trim()&&!value.startsWith('--'),usage);
    if(['--input','--suite','--option','--rule','--coverage-root'].includes(flag))(flags[flag]??=[]).push(value);
    else {ensure(!Object.hasOwn(flags,flag),usage);flags[flag]=value;}
  }
  return flags;
}

// Validate the proposed project in memory before touching the working tree.
function save(root,path,text,config,dryRun){
  const source=directory(root), dir=path.split('/').slice(0,-1).join('/'), name=path.split('/').at(-1);
  folder(root,dir);
  ensure(!fs.lstatSync(join(root,path),{throwIfNoEntry:false}),'Already exists: '+path);
  const original=source.read(configPath);
  const overlay={
    ...source,
    read:p=>p===path?text:p===configPath&&config?format(config):source.read(p),
    list:p=>{
      const list=fs.existsSync(join(root,p))?source.list(p):[];
      if(p===dir)return [...list,name];
      if(p==='.poise')return [...new Set([...list,dir.split('/')[1]])];
      return list;
    }
  };
  inspectSources([overlay]);
  if(dryRun)return;
  folder(root,dir,true);
  fs.writeFileSync(join(root,path),text,{flag:'wx'});
  if(!config)return;
  const temp=join(root,'.poise',randomUUID());
  try{
    fs.writeFileSync(temp,format(config),{flag:'wx'});
    ensure(source.read(configPath)===original,'Config changed. Try again.');
    fs.renameSync(temp,join(root,configPath));
  }catch(e){
    fs.rmSync(temp,{force:true});
    fs.unlinkSync(join(root,path));
    throw e;
  }
}

export function adapterCommand(args){
  if(!args.length||args[0]==='--help')return {message:adapterHelp};
  if(args[0]==='guide'){
    const examples=['android','e2e',...presets], name=args[1];
    ensure(args.length===1||args.length===2&&examples.includes(name),adapterHelp);
    const read=path=>fs.readFileSync(new URL(path,import.meta.url),'utf8');
    const guide=read('./ADAPTERS.md');
    const source=name?read('./'+(presets.includes(name)?'adapters':'recipes')+'/'+name+'.mjs'):null;
    const message=source?guide+'\n## '+name+' example module\n\n```js\n'+source+'```\n':guide;
    return {version:1,examples,optionalCapabilities:{
      coverage:{request:{roots:['src']},result:{files:['src/item.ts']}}
    },requestExample:{
      version:1,test:{runner:'local',path:'tests/cart.txt',name:'place order'},
      options:{},artifacts:'/project/.poise/.local/runs/run-EXAMPLE'
    },resultSchema,...(source?{example:{name,source}}:{}),message};
  }
  const root=fs.realpathSync('.'), source=directory(root);
  ensure(fs.existsSync(configPath),'Run poise init first.');
  const {config,files}=readDeclarations(source);
  const [action,name,...rest]=args;
  if(action==='list'&&args.length===1){
    const installed=Object.keys(config.adapters??{}).filter(k=>!builtins.includes(k));
    return {builtins,presets,installed,message:'Built in: '+builtins.join(', ')+
      '\nTemplates: '+presets.join(', ')+'\nLocal: '+(installed.join(', ')||'none')};
  }
  ensure(['add','create'].includes(action)&&name,adapterHelp);
  identifier(name);
  ensure(!builtins.includes(name)&&!Object.hasOwn(config.adapters??{},name),'Already registered: '+name);
  const flags=options(rest,['--from','--scheme','--destination','--option','--input','--coverage-root'],adapterHelp);
  const from=flags['--from'], create=action==='create';
  ensure(create?!from:from||presets.includes(name),adapterHelp);
  ensure(!from||from.endsWith('.mjs'),'Use a local .mjs file.');
  const settings=Object.create(null);
  for(const entry of flags['--option']??[]){
    const i=entry.indexOf('='), key=entry.slice(0,i);
    ensure(i>0&&i<entry.length-1&&!Object.hasOwn(settings,key),adapterHelp);
    settings[key]=entry.slice(i+1);
  }
  for(const key of ['scheme','destination'])if(flags['--'+key])settings[key]=flags['--'+key];
  const inputs=flags['--input']??[];
  if(!create&&!from&&name==='xcuitest')ensure(settings.scheme&&settings.destination,adapterHelp);
  if(!create&&!from&&name==='cypress'){
    for(const file of fs.readdirSync(root))if(/^cypress\.config\.[cm]?[jt]s$/.test(file))inputs.push(file);
  }
  const path='.poise/adapters/'+name+'.mjs';
  const text=fs.readFileSync(from??new URL('./adapters/'+(create?'custom':name)+'.mjs',import.meta.url),'utf8');
  const adapter={version:1,module:path,...(inputs.length?{inputs:[...new Set(inputs)]}:{}),
    ...(flags['--coverage-root']?{coverage:{roots:flags['--coverage-root']}}:{}),
    ...(Object.keys(settings).length?{options:settings}:{})};
  (config.adapters??={})[name]=adapter;
  const dryRun=!!flags['--dry-run'];
  ensure(source.read(configPath).replaceAll('\r\n','\n')===files.get(configPath),'Config changed. Try again.');
  save(root,path,text,config,dryRun);
  return {name,adapter,dryRun,message:(dryRun?'Would add ':'Added ')+path+
    (create?'\nImplement the default function before running a check.':'')+
    '\nLink a test with poise journey add ID --runner '+name+' --test "FILE#TEST".'};
}

export function journeyCommand(args){
  if(!args.length||args[0]==='--help')return {message:journeyHelp};
  ensure(fs.existsSync(configPath),'Run poise init first.');
  const [action,id,...rest]=args;
  ensure(action==='add'&&id,journeyHelp);
  identifier(id);
  const flags=options(rest,['--runner','--test','--name','--suite','--rule','--observation'],journeyHelp);
  const runner=flags['--runner'], selector=flags['--test']??'', split=selector.indexOf('#');
  ensure(runner&&split>0&&selector.slice(split+1).trim(),journeyHelp);
  const test={runner,path:selector.slice(0,split),name:selector.slice(split+1)};
  if(flags['--suite'])test.suite=flags['--suite'];
  const name=flags['--name']??test.name;
  const step={id:id+'_step',action:name,rules:flags['--rule']??[]};
  const observation=flags['--observation'];
  if(observation){
    ensure(step.rules.length,'An observation needs --rule ID.');
    step.outcomes=[{id:id+'_outcome',name:observation,rules:step.rules,observation,occurrences:1}];
  }
  const journey={id,name,test,steps:[step]},path='.poise/journeys/'+id+'.json',dryRun=!!flags['--dry-run'];
  save(fs.realpathSync('.'),path,format(journey),null,dryRun);
  return {journey,path,dryRun,message:(dryRun?'Would add ':'Added ')+path+'\nRun poise check --save in a trusted project.'};
}
