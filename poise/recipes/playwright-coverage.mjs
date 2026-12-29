// Register once alongside the project's test import. Bindings survive navigation.
// Collect filenames only and attach a fresh set to each attempt.
export function collectCoverage(test){
  const attempts=new WeakMap();
  test.beforeEach(async ({context})=>{
    const files=new Set();
    attempts.set(context,files);
    await context.exposeBinding('__poiseReportFile',(_,path)=>{
      if(typeof path==='string')files.add(path);
    });
    await context.addInitScript(()=>{
      const seen=new Set(),pending=[];
      globalThis.__poiseFile=path=>{
        if(seen.has(path))return;
        seen.add(path);
        pending.push(globalThis.__poiseReportFile(path));
      };
      globalThis.__poiseFlush=()=>Promise.all(pending);
    });
  });
  test.afterEach(async ({context},info)=>{
    for(const page of context.pages())await page.evaluate(()=>globalThis.__poiseFlush?.());
    const files=attempts.get(context);
    if(files?.size)await info.attach('poise-coverage',{contentType:'application/json',
      body:Buffer.from(JSON.stringify({files:[...files].sort()}))});
  });
}
