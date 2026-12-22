export default async function* report(events) {
  for await (const {type,data} of events)
    if (type==='test:pass'||type==='test:fail')
      yield JSON.stringify({name:data.name,passed:type==='test:pass' && !data.skip && !data.todo,
        error:data.details?.error?.cause?.message??data.details?.error?.message})+'\n';
}
