// Playwright loads this Babel plugin from a private per-run directory.
// Its path keeps the transform cache separate for different call-site maps.
// The map contains only source coordinates and the imported test identifier.
const {file,sites}=require('./sites.json');

module.exports=({types:t})=>({
  visitor:{
    AwaitExpression(path){
      const arg=path.node.argument;
      if(!t.isCallExpression(arg)||!arg.loc)return;
      const key=arg.loc.start.line+':'+(arg.loc.start.column+1);
      const test=this.file.opts.filename===file && sites[key];
      if(!test)return;
      path.node.argument=t.callExpression(t.memberExpression(t.identifier(test),t.identifier('step')),[
        t.stringLiteral('poise:'+key),t.arrowFunctionExpression([],arg,true)
      ]);
      path.skip();
    }
  }
});
