// Only literal, locally discoverable targets. Source files are never imported here.
import {localHelpers} from './local-helpers.mjs';
import {ts} from './deps.mjs';
import {createHash} from 'node:crypto';
const sha = text => 'sha256:' + createHash('sha256').update(text).digest('hex');

export const codePath = path => /\.(?:[cm]?[jt]s|tsx)$/.test(path) && !/\.d\.[cm]?ts$/.test(path);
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
        if(ts.isCallExpression(subject)){
          const callee=subject.expression;
          const target=ts.isPropertyAccessExpression(callee)&&callee.name.text==='poll'?callee.expression:callee;
          const binding=ts.isIdentifier(target)&&bindings.get(target.text);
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
