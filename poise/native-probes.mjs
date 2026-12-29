// The Go engine resolves the selected statements. Only the trusted build
// adapter decides how to compile this in-memory copy and collect runner output.
import {createHash,randomUUID} from 'node:crypto';
import fs from 'node:fs';
import {tmpdir} from 'node:os';
import {basename,join,relative,resolve,sep} from 'node:path';
import {captureFailureValues,junitValues,xctValues} from './assertion-values.mjs';

// Optional for self-contained app projects. Never patch the developer's checkout.
export function withBuildCopy(root,file,original,modified,build){
  if(!root)throw Error('Set options.sourceRoot to a self-contained native project directory');
  const project=fs.realpathSync(root);
  const inside=(parent,child)=>child.startsWith(parent+sep);
  const input=resolve(file);
  if(!inside(process.cwd(),project)||!inside(project,input)||fs.realpathSync(input)!==input)
    throw Error('Expected the test inside a project subdirectory without symlinks');
  const copy=fs.mkdtempSync(join(tmpdir(),'poise-native-'));
  try{
    const exclude=new Set(['.git','.poise','.gradle','.build','DerivedData','build','node_modules']);
    fs.cpSync(project,copy,{recursive:true,filter:path=>{
      if(exclude.has(basename(path)))return false;
      if(fs.lstatSync(path).isSymbolicLink())throw Error('Build copy requires a project without symlinks');
      return true;
    }});
    const target=join(copy,relative(project,input));
    if(fs.readFileSync(target,'utf8')!==original)throw Error('Test source changed while staging build');
    fs.writeFileSync(target,modified);
    return build(copy);
  }finally{fs.rmSync(copy,{recursive:true,force:true});}
}

export function nativeProbe(test,source,bindings){
  const swift=test.path.endsWith('.swift');
  if(!swift&&!test.path.endsWith('.kt'))throw Error('Unsupported assertion source');
  const nonce='POISE_'+randomUUID().replaceAll('-','')+'_';
  const lines=source.replaceAll('\r\n','\n').split('\n');
  const sites=[];
  for(const binding of bindings){
    const {fingerprint,review,locations}=binding;
    if(review)throw Error('Review required for '+binding.id+': '+review);
    for(const {line,endLine} of locations??[binding]){
      if(!Number.isInteger(line)||!Number.isInteger(endLine)||line<1||endLine<line||endLine>lines.length)
        throw Error('Unresolved native assertion');
      const code=lines.slice(line-1,endLine).join('\n').trim();
      if('sha256:'+createHash('sha256').update(code).digest('hex')!==fingerprint)
        throw Error('Assertion input changed before execution');
      sites.push({line,endLine,fingerprint,code});
    }
  }
  sites.sort((a,b)=>a.line-b.line);
  const hits=sites.map(()=>[]);
  for(let i=sites.length-1;i>=0;i--){
    const {line,endLine,code}=sites[i];
    if(endLine>=sites[i+1]?.line)throw Error('Overlapping native assertions');
    const key=nonce+i+'_';
    const report=status=>'androidx.test.platform.app.InstrumentationRegistry.getInstrumentation().sendStatus(2, android.os.Bundle().apply { putString("poise", "'+key+status+'") })';
    // Keep probes in the same branch as the assertion. A method pass cannot
    // manufacture events for unreachable statements or an older test APK.
    const wrapped=swift?
      'do {\nlet '+key+'before = self.testRun?.failureCount\nprint("'+key+'begin_\\(#line)")\n'+code+'\nif let before = '+key+'before, let after = self.testRun?.failureCount { print(after == before ? "'+key+'passed" : "'+key+'failed") }\n}':
      'kotlin.run {\ntry {\n'+code+'\n} catch (failure: AssertionError) { '+report('failed')+'; throw failure }\n'+report('passed')+'\n}';
    lines.splice(line-1,endLine-line+1,wrapped);
  }
  const marker=new RegExp('^'+(swift?'':'INSTRUMENTATION_STATUS: poise=')+nonce+'(\\d+)_(passed|failed)$');
  const start=new RegExp('^'+nonce+'(\\d+)_begin_(\\d+)$');
  function collect(log){
    const raw=log.replaceAll('\r','').split('\n'), rest=[];
    let active,androidFailure;
    const capture=captureFailureValues();
    for(let i=0;i<raw.length;i++){
      const begin=swift&&start.exec(raw[i]);
      if(begin&&sites[begin[1]]){
        active={index:Number(begin[1]),line:Number(begin[2])+1};
        continue;
      }
      // XCTest may stop immediately on failure. Only attribute its own error
      // at this instrumented call, even when no after-event is emitted.
      if(active&&!active.failure&&raw[i].includes(basename(test.path)+':'+active.line+':')&&
          /\berror: .*XCTAssert\w* failed:/.test(raw[i])){
        const pair=capture&&xctValues(raw[i]);
        const line=sites[active.index].line;
        active.failure={status:'failed',...(pair?{comparison:{...pair,line}}:{})};
        hits[active.index].push(active.failure);
      }
      if(androidFailure&&raw[i].startsWith('INSTRUMENTATION_STATUS: stack=')){
        const pair=capture&&junitValues(raw[i]);
        if(pair)androidFailure.hit.comparison={...pair,line:androidFailure.line};
        androidFailure=null;
      }
      const m=marker.exec(raw[i]);
      if(!m){rest.push(raw[i]);continue;}
      if(!hits[m[1]]||(!swift&&raw[++i]!=='INSTRUMENTATION_STATUS_CODE: 2'))
        throw Error('Malformed native assertion event');
      const index=Number(m[1]),hit={status:m[2]};
      if(active?.failure){
        if(active.index!==index||hit.status!=='failed')throw Error('Conflicting XCTest assertion events');
      }else hits[index].push(hit);
      active=null;
      if(!swift&&hit.status==='failed')androidFailure={hit,line:sites[index].line};
    }
    return rest.join('\n');
  }
  function observations(){
    const rows=[];
    for(let i=0;i<sites.length;i++){
      const name=sites[i].fingerprint;
      const group=sites.filter(site=>site.fingerprint===name);
      // A repeated site cannot stand in for a different source occurrence.
      if(group.length>1&&hits[i].length>1)throw Error('Repeated grouped assertion site');
      for(const hit of hits[i])rows.push({name,...hit});
    }
    return rows;
  }
  return {source:lines.join('\n'),collect,observations};
}
