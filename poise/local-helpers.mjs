import {ts} from './deps.mjs';

// A helper is eligible only when all references are known. Substitute literal
// arguments into its one expectation, keeping a separate runtime call site.
function directCall(ref,block,arity){
  const n=ref.parent;
  if(!ts.isCallExpression(n) || n.expression!==ref || n.questionDotToken ||
     n.arguments.length!==arity || !n.arguments.every(a=>ts.isStringLiteral(a) ||
      ts.isNumericLiteral(a) || a.kind===ts.SyntaxKind.TrueKeyword || a.kind===ts.SyntaxKind.FalseKeyword) ||
     !ts.isAwaitExpression(n.parent) || !ts.isExpressionStatement(n.parent.parent) ||
     n.parent.parent.parent!==block)return;
  return n;
}

function declaration(statement){
  if(ts.isFunctionDeclaration(statement) && statement.name)return {name:statement.name,fn:statement};
  if(!ts.isVariableStatement(statement) || !(statement.declarationList.flags & ts.NodeFlags.Const) ||
     statement.declarationList.declarations.length!==1)return;
  const d=statement.declarationList.declarations[0];
  if(ts.isIdentifier(d.name) && d.initializer && ts.isArrowFunction(d.initializer))
    return {name:d.name,fn:d.initializer};
}

function assertion(fn,expectNames){
  if(!fn.body || fn.asteriskToken || !fn.modifiers?.some(m=>m.kind===ts.SyntaxKind.AsyncKeyword))return;
  let expr=fn.body;
  if(ts.isBlock(expr)){
    if(expr.statements.length!==1 || !ts.isExpressionStatement(expr.statements[0]))return;
    expr=expr.statements[0].expression;
    if(!ts.isAwaitExpression(expr))return;
  }
  const matcher=ts.isAwaitExpression(expr)?expr.expression:expr;
  if(!ts.isCallExpression(matcher) || !ts.isPropertyAccessExpression(matcher.expression))return;
  const subject=matcher.expression.expression;
  if(ts.isCallExpression(subject) && ts.isIdentifier(subject.expression) &&
     expectNames.has(subject.expression.text))return matcher;
}

function parameters(fn,expr,expectNames){
  const params=new Map();
  for(const p of fn.parameters){
    if(!ts.isIdentifier(p.name) || p.initializer || p.dotDotDotToken || p.questionToken ||
       params.has(p.name.text) || expectNames.has(p.name.text))return;
    params.set(p.name.text,[]);
  }
  let safe=true,expectations=0;
  function walk(n){
    if(ts.isFunctionLike(n) || n.kind===ts.SyntaxKind.ThisKeyword || ts.isAwaitExpression(n))safe=false;
    if(ts.isIdentifier(n)){
      if(n.text==='arguments' || n.text==='eval')safe=false;
      if(expectNames.has(n.text))expectations++;
      const refs=params.get(n.text);
      if(refs){
        if(!ts.isCallExpression(n.parent) || !n.parent.arguments.includes(n))safe=false;
        refs.push(n);
      }
    }
    ts.forEachChild(n,walk);
  }
  walk(expr);
  if(safe && expectations===1 && [...params.values()].every(nodes=>nodes.length))return [...params.values()];
}

export function localHelpers(test,bindings,testName){
  const calls=new Map(), names=new Map(), candidates=[];
  const expectNames=new Set([...bindings].filter(([,b])=>b.runner==='playwright' && b.method==='expect').map(([name])=>name));
  function visit(n){
    if(ts.isIdentifier(n)){
      if(!names.has(n.text))names.set(n.text,[]);
      names.get(n.text).push(n);
    }
    if(ts.isBlock(n))for(const statement of n.statements){
      const decl=declaration(statement);
      if(decl)candidates.push({...decl,statement,block:n});
    }
    ts.forEachChild(n,visit);
  }
  visit(test);
  // A local binding can hide either imported function. In particular never
  // synthesize a step on an object that merely has the same spelling.
  const shadowed=name=>names.get(name)?.some(n=>{
    const p=n.parent;
    return !(ts.isCallExpression(p) && p.expression===n) &&
      !(ts.isPropertyAccessExpression(p) && p.expression===n);
  });
  if([...expectNames].some(shadowed))return calls;
  for(const {statement,block,fn,name} of candidates){
    const expr=assertion(fn,expectNames);
    if(!expr || bindings.has(name.text))continue;
    const params=parameters(fn,expr,expectNames);
    if(!params)continue;
    const uses=names.get(name.text).filter(n=>n!==name).map(n=>directCall(n,block,params.length));
    if(!uses.length || (uses.length>1 && shadowed(testName)) || uses.some(n=>!n || (ts.isArrowFunction(fn)&&n.pos<statement.end)))continue;
    for(const call of uses){
      const args=new Map();
      params.forEach((refs,i)=>refs.forEach(ref=>args.set(ref,call.arguments[i])));
      calls.set(call,{statement,expr,args,shared:uses.length>1});
    }
  }
  return calls;
}
