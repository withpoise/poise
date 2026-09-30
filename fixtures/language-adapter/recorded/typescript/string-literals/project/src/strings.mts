const single = '// @implements req.demo.111111111111';
const double = "// @implements req.demo.222222222222 \" still text";
const escaped = '\' // @implements req.demo.333333333333';
const template = `first line
// @implements req.demo.444444444444
${ { nested: "} // @implements req.demo.555555555555" }.nested } after
${`inner ${1} // @implements req.demo.666666666666`} \` // @implements req.demo.999999999999`;
// @implements req.demo.888888888888
export function after(): void {}
