import {ts} from './deps.mjs';
// Compare the entire selected test modulo simple local const renames and
// restricted Playwright locator extractions. Never infer a rename
// from spelling, proximity, or the result of a test.
export function substitutions(fn){
  const identifiers=new Map(), declarations=[], edits=new Map();
  function visit(n){
    if(ts.isIdentifier(n)){
      if(!identifiers.has(n.text))identifiers.set(n.text,[]);
      identifiers.get(n.text).push(n);
    }
    if(ts.isVariableStatement(n) && ts.isBlock(n.parent) &&
       (n.declarationList.flags & ts.NodeFlags.Const) && n.declarationList.declarations.length===1){
      const d=n.declarationList.declarations[0];
      if(ts.isIdentifier(d.name) && d.initializer && !d.type)declarations.push(d);
    }
    ts.forEachChild(n,visit);
  }
  visit(fn);
  if(identifiers.has('eval'))return edits;
  let index=0;
  for(const d of declarations){
    const statement=d.parent.parent, block=statement.parent;
    const uses=identifiers.get(d.name.text).filter(n=>n!==d.name);
    // Reject shadowing, capture, shorthand properties and non-value uses.
    if(!uses.length || !uses.every(n=>{
      const p=n.parent;
      return n.pos>=statement.end && n.end<=block.end &&
        ((ts.isPropertyAccessExpression(p)&&p.expression===n) ||
         (ts.isCallExpression(p)&&p.arguments.includes(n)) ||
         (ts.isBinaryExpression(p)&&p.right===n));
    }))continue;
    const init=d.initializer, next=block.statements[block.statements.indexOf(statement)+1];
    if(ts.isCallExpression(init) && ts.isPropertyAccessExpression(init.expression) &&
       ts.isIdentifier(init.expression.expression) && init.expression.expression.text==='page' &&
       /^(locator|getByRole|getByText|getByTestId)$/.test(init.expression.name.text) &&
       (uses.length===1 ? expectStatement(uses[0])===next :
        sharedLocator(fn,init,uses,block,next,identifiers.get('page')))){
      edits.set(statement,null);
      for(const use of uses)edits.set(use,init);
    }else{
      const token='local:'+index++;
      for(const node of [d.name,...uses])edits.set(node,token);
    }
  }
  return edits;
}

// A shared locator can replace repeated expressions only for a literal
// selector on the unshadowed page fixture, with no escaping references.
function sharedLocator(fn,init,uses,block,next,pageNames){
  if(init.expression.name.text!=='locator' || init.arguments.length!==1 ||
     !ts.isStringLiteral(init.arguments[0]) || !ts.isObjectBindingPattern(fn.parameters[0]?.name??fn))return false;
  const fixture=fn.parameters[0].name.elements.find(e=>!e.propertyName && !e.initializer &&
    ts.isIdentifier(e.name) && e.name.text==='page');
  if(!fixture || !pageNames.every(n=>n===fixture.name ||
     (ts.isPropertyAccessExpression(n.parent)&&n.parent.expression===n) ||
     (ts.isCallExpression(n.parent)&&n.parent.arguments.includes(n))))return false;
  return uses.every((use,i)=>{
    let subject=use;
    const access=use.parent;
    if(ts.isPropertyAccessExpression(access) && access.name.text==='first' &&
       ts.isCallExpression(access.parent) && !access.parent.arguments.length)subject=access.parent;
    const statement=expectStatement(subject);
    return statement?.parent===block && (i>0 || statement===next);
  });
}

function expectStatement(arg){
  const call=arg.parent;
  if(!ts.isCallExpression(call) || !ts.isIdentifier(call.expression) || call.expression.text!=='expect' ||
     call.arguments[0]!==arg || !ts.isPropertyAccessExpression(call.parent))return;
  const matcher=call.parent.parent;
  if(ts.isCallExpression(matcher) && ts.isAwaitExpression(matcher.parent) &&
     ts.isExpressionStatement(matcher.parent.parent))return matcher.parent.parent;
}
