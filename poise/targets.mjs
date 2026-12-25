// Only literal, locally discoverable targets. Source files are never imported here.
import {localHelpers} from './local-helpers.mjs';
import {ts} from './deps.mjs';
import {sha} from './passages.mjs';

export const codePath = path => /\.(?:[cm]?[jt]s|tsx)$/.test(path) && !/\.d\.[cm]?ts$/.test(path);
export const keyFor = t => JSON.stringify([t.kind,t.path,t.runner,t.suite??[],t.name]);
const groupKey = t => JSON.stringify([t.kind,t.runner,t.fingerprint]);
const literal = n => n && ts.isStringLiteralLike(n);
const callback = n => n && (ts.isFunctionExpression(n)||ts.isArrowFunction(n));

// Exclude the exported name / test title. Include AST node boundaries, operator
// kinds, identifiers and values. This is a repair hint, never a proof of behaviour.
function fingerprint(file, roots, omit, edits) {
  const tokens=[];
  function walk(node,args) {
    if(args?.has(node))return walk(args.get(node));
    if(node === omit) return;
    if(edits?.has(node)){
      const replacement=edits.get(node);
      if(typeof replacement==='string')tokens.push(replacement);
      else if(replacement?.expr)walk(replacement.expr,replacement.args);
      else if(replacement)walk(replacement,args);
      return;
    }
    tokens.push(node.kind);
    // TypeScript stores these operators on the node rather than as children.
    if(ts.isPrefixUnaryExpression(node)||ts.isPostfixUnaryExpression(node))tokens.push(node.operator);
    let leaf=true;
    ts.forEachChild(node,child=>{ leaf=false; walk(child,args); });
    if (leaf) tokens.push(node.getText(file));
    tokens.push(-1);
  }
  for(const node of roots) walk(node);
  return sha(JSON.stringify(tokens));
}

export function parseTargets(path,text,normalize) {
  const file=ts.createSourceFile(path,text,ts.ScriptTarget.Latest,true);
  if(file.parseDiagnostics.length) throw Error('syntax error '+path);
  const items=[], bindings=new Map();
  for(const s of file.statements) {
    if (!ts.isImportDeclaration(s) || !s.importClause || s.importClause.isTypeOnly) continue;
    const mod=s.moduleSpecifier.text;
    const runner=mod==='node:test'?'node':mod==='vitest'?'vitest':mod==='@playwright/test'?'playwright':null;
    if(!runner) continue;
    const {name,namedBindings}=s.importClause;
    if(name && runner==='node') bindings.set(name.text,{runner,method:'test'});
    if(namedBindings && ts.isNamedImports(namedBindings))
      for(const b of namedBindings.elements) if(!b.isTypeOnly)
        bindings.set(b.name.text,{runner,method:(b.propertyName??b.name).text});
  }
  // Visit supported calls in execution order. Never scan arbitrary callbacks.
  function assertions(body,helpers,test) {
    const found=[];
    function walk(node){
      if(ts.isFunctionLike(node))return;
      const helper=helpers.get(node);
      if(helper){
        const {expr,args,shared}=helper;
        const pos=file.getLineAndCharacterOfPosition(expr.expression.name.getStart(file));
        const site=file.getLineAndCharacterOfPosition(node.getStart(file));
        found.push({line:pos.line+1,column:pos.character+1,
          fingerprint:fingerprint(file,[expr],undefined,args),source:node.getText(file),
          helper:{line:site.line+1,column:site.character+1,shared,test,expression:expr.getText(file)}});
        return;
      }
      if(ts.isCallExpression(node)&&ts.isPropertyAccessExpression(node.expression)){
        const {expression:subject,name}=node.expression;
        if(ts.isCallExpression(subject)&&ts.isIdentifier(subject.expression)){
          const binding=bindings.get(subject.expression.text);
          if(binding?.runner==='playwright' && binding.method==='expect'){
            const pos=file.getLineAndCharacterOfPosition(name.getStart(file));
            found.push({line:pos.line+1,column:pos.character+1,
              fingerprint:fingerprint(file,[node]),source:node.getText(file)});
          }
        }
      }
      ts.forEachChild(node,walk);
    }
    walk(body);
    return found;
  }
  function record(s,props,hash) {
    const start=s.getStart(file);
    items.push({...props,path,line:file.getLineAndCharacterOfPosition(start).line+1,
      fingerprint:hash,source:s.getText(file)});
  }
  function visit(statements,suite=[]) {
    for(const s of statements) {
      if(!suite.length && ((ts.isFunctionDeclaration(s) && s.body) || ts.isClassDeclaration(s)) && s.name &&
         !s.modifiers?.some(m=>m.kind===ts.SyntaxKind.DeclareKeyword) &&
         s.modifiers?.some(m=>m.kind===ts.SyntaxKind.ExportKeyword)) {
        record(s,{kind:'symbol',name:s.name.text},fingerprint(file,[s],s.name));
      }
      if (!ts.isExpressionStatement(s)) continue;
      const call=ts.isVoidExpression(s.expression)?s.expression.expression:s.expression;
      if(!ts.isCallExpression(call) || !ts.isIdentifier(call.expression)) continue;
      const binding=bindings.get(call.expression.text);
      if(!binding) continue;
      const {runner,method}=binding;
      if(runner==='playwright' && (method!=='test' || suite.length))continue;
      const title=call.arguments[0], fn=call.arguments.at(-1);
      if(!literal(title) || !callback(fn)) continue;
      if(method==='describe' && ts.isBlock(fn.body)) {
        visit(fn.body.statements,[...suite,title.text]);
      } else if(method==='test'||method==='it') {
        const helpers=runner==='playwright'?localHelpers(fn,bindings,call.expression.text):null;
        const edits=normalize?.(fn);
        // Only reconciliation expands helper bodies. Full baseline review
        // still fingerprints the original, unmodified test.
        if(edits && helpers)for(const [site,helper] of helpers){
          edits.set(helper.statement,null);
          edits.set(site,helper);
        }
        record(s,{kind:'test',name:title.text,runner,suite,
          ...(helpers?{assertions:assertions(fn.body,helpers,call.expression.text)}:{})},
          fingerprint(file,call.arguments.slice(1),undefined,edits));
      }
    }
  }
  visit(file.statements);
  return items;
}

export function locator(row) {
  if(row.kind==='symbols') return {kind:'symbol',path:row.path,name:row.export};
  if(row.test) return {kind:'test',suite:[],...row.test};
}
export function indexTargets(items) {
  const exact=new Map(), shape=new Map();
  for (const item of items) {
    for (const [table,key] of [[exact,keyFor(item)],[shape,groupKey(item)]]) {
      if(!table.has(key)) table.set(key,[]);
      table.get(key).push(item);
    }
  }
  return {find:t=>exact.get(keyFor(t))??[], similar:t=>shape.get(groupKey(t))??[]};
}

function location({kind,path,line,name,runner,suite}) {return {kind,path,line,name,runner,suite};}
export function compareTarget(previous,current,old,proposed=old) {
  const same=current.find(old);
  const moved=current.similar(old).filter(t=>keyFor(t)!==keyFor(old) &&
    !previous.find(t).some(p=>p.fingerprint===old.fingerprint));
  const result={kind:old.kind,before:location(old),matches:same.map(location),suggestions:moved.map(location)};
  const review=reason=>({...result,status:'review',reason});
  if(keyFor(proposed)!==keyFor(old)) {
    const found=current.find(proposed);
    return {...review('locator-changed'),proposed:found.map(location)};
  }
  if(same.length>1) return review('multiple-targets');
  if(!same.length) return review(moved.length===1?'possible-move':moved.length?'ambiguous-move':'target-missing');
  if(moved.length) return review('competing-copy');
  if(same[0].fingerprint!==old.fingerprint) return review('body-changed');
  return {...result,status:'stable'};
}

function contract(bundle,row) {
  const canonical=ref=>{
    if(!ref.includes('/')) return ref;
    const [alias,id]=ref.split('/');
    return [bundle.config.imports?.[alias]??null,alias,id];
  };
  if(row.kind==='checks') return [canonical(row.rule),row.required];
  if(row.kind==='journeys') return row.steps.map(s=>[s.id,s.check,s.action,
    s.rules?.map(canonical),s.outcomes?.map(o=>[o.id,o.name,o.rules.map(canonical),o.fingerprint,o.occurrences])]);
  return bundle.groups.flatMap(g=>g.implements??[]).filter(e=>e.symbol===row.id)
    .map(e=>JSON.stringify(canonical(e.rule))).sort();
}

export function compareBindings(baseSource,currentSource,base,current) {
  const ids = [...new Set([...base.entities,...current.entities]
    .filter(([,v])=>locator(v)).map(([id])=>id))].sort();
  if (!ids.length) return [];
  const parsed=new Map();
  function index(source,bundle) {
    const files=new Set(source.codePaths().filter(codePath));
    const items=[];
    for (const path of [...files].sort()) {
      const text=bundle.read(path), key=JSON.stringify([path,sha(text)]);
      if (!parsed.has(key)) parsed.set(key,parseTargets(path,text));
      items.push(...parsed.get(key));
    }
    return indexTargets(items);
  }
  const was=index(baseSource,base), now=index(currentSource,current);
  return ids.map(id=>{
    const key=base.config.repo+'/'+id;
    const a=base.entities.get(id), b=current.entities.get(id);
    const old=a&&locator(a), next=b&&locator(b);
    if (!old) return {key,kind:next.kind,status:'review',reason:'binding-added',matches:now.find(next).map(location)};
    const matches=was.find(old);
    if(matches.length!==1) throw Error('unresolved base target '+key);
    if (!next) return {key,kind:old.kind,status:'review',reason:'binding-removed',before:location(matches[0])};
    const result=compareTarget(was,now,matches[0],next);
    if (a.kind!==b.kind || JSON.stringify(contract(base,a))!==JSON.stringify(contract(current,b))) {
      result.status='review'; result.reason='obligation-changed';
    }
    return {key,...result};
  });
}
